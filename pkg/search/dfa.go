package search

import (
	"encoding/binary"
	"regexp/syntax"
	"slices"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"
)

// lazyDFA answers "does the pattern match anywhere in this line?" with one
// table lookup per character. It runs the same compiled program
// (regexp/syntax) as package regexp, which instead tracks every program thread
// on every character.
//
// DFA states are built on first use and shared by all search workers: a
// published state never changes, except that its nil transitions get filled in.
// Their memory is bounded by dfaBudget. When it is spent, match reports ok=false
// for a line that needs a new state, and the caller runs the regex on that line.
type lazyDFA struct {
	prog *syntax.Prog
	// anchored: a match can only begin at the start of the line.
	anchored bool

	// Characters that no instruction tells apart share a class. low maps
	// U+0000..U+07FF directly; the rest is searched in bounds, whose interval i
	// starts at bounds[i] and has class classOf[i].
	low     [0x800]uint8
	bounds  []rune
	classOf []uint8
	reps    []rune // one character of each class

	start *dfaState
	full  atomic.Bool // the budget is spent, no more states

	mu      sync.Mutex // guards the fields below
	states  map[string]*dfaState
	spent   int
	visited []uint32 // visited[pc] == gen: pc is already in the set being built
	gen     uint32
	stack   []uint32
}

// dfaState is a set of program threads waiting for the next character.
type dfaState struct {
	next []atomic.Pointer[dfaState] // by class, nil until built

	insts []uint32 // rune instructions and unresolved assertions, sorted
	// prev stands for the character before this position (see prevKind). It is
	// kept only when an assertion is waiting for it.
	prev       rune
	asserts    bool
	matchAtEnd bool
}

// dfaMatch and dfaDead end the scan: the line matches, or no longer can.
var (
	dfaMatch = &dfaState{}
	dfaDead  = &dfaState{}
)

const (
	dfaBudget   = 4 << 20 // bytes of states per pattern
	dfaMaxInsts = 4000
	dfaMaxWork  = 1 << 22 // intervals x instructions examined for the classes
)

// newLazyDFA returns nil when the pattern is not worth a DFA.
func newLazyDFA(pattern string) *lazyDFA {
	re, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return nil
	}

	prog, err := syntax.Compile(re.Simplify())
	if err != nil || len(prog.Inst) > dfaMaxInsts {
		return nil
	}

	d := &lazyDFA{
		prog:     prog,
		anchored: prog.StartCond()&syntax.EmptyBeginText != 0,
		states:   make(map[string]*dfaState),
		visited:  make([]uint32, len(prog.Inst)),
	}
	if !d.buildClasses() {
		return nil
	}

	d.gen++
	set, matched := d.follow(nil, uint32(prog.Start), 0, false) //nolint:gosec // at most dfaMaxInsts
	d.start = d.intern(set, matched, -1)

	return d
}

// match reports whether line matches. ok is false when the answer needs a
// state that is over the budget.
func (d *lazyDFA) match(line []byte) (matched, ok bool) {
	s := d.start

	for i := 0; ; {
		if s == dfaMatch {
			return true, true
		}
		if s == dfaDead {
			return false, true
		}
		if i >= len(line) {
			return s.matchAtEnd, true
		}

		var class uint8
		if c := line[i]; c < utf8.RuneSelf {
			class = d.low[c]
			i++
		} else {
			// An invalid byte decodes to U+FFFD of width 1, as in regexp.
			r, size := utf8.DecodeRune(line[i:])
			class = d.class(r)
			i += size
		}

		n := s.next[class].Load()
		if n == nil {
			if n = d.build(s, class); n == nil {
				return false, false
			}
		}
		s = n
	}
}

func (d *lazyDFA) class(r rune) uint8 {
	if int(r) < len(d.low) {
		return d.low[r]
	}

	i, found := slices.BinarySearch(d.bounds, r)
	if !found {
		i--
	}

	return d.classOf[i]
}

// build returns the state after s reads a character of class, or nil when the
// budget is spent.
func (d *lazyDFA) build(s *dfaState, class uint8) *dfaState {
	if d.full.Load() {
		return nil
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if n := s.next[class].Load(); n != nil { // another worker was faster
		return n
	}

	r := d.reps[class]
	insts, matched := d.resolve(s, r)

	d.gen++
	var set []uint32
	for _, pc := range insts {
		if matched {
			break
		}
		if inst := &d.prog.Inst[pc]; inst.MatchRune(r) {
			set, matched = d.follow(set, inst.Out, 0, false)
		}
	}
	if !matched && !d.anchored {
		// A match may also begin at the next character.
		set, matched = d.follow(set, uint32(d.prog.Start), 0, false) //nolint:gosec // at most dfaMaxInsts
	}

	n := d.intern(set, matched, prevKind(r))
	if n != nil {
		s.next[class].Store(n)
	}

	return n
}

// resolve returns the rune instructions of s once the character after it is
// known (-1 at the end of the line), and whether the pattern has matched.
func (d *lazyDFA) resolve(s *dfaState, next rune) (insts []uint32, matched bool) {
	if !s.asserts {
		return s.insts, false
	}

	flags := syntax.EmptyOpContext(s.prev, next)

	d.gen++
	for _, pc := range s.insts {
		if insts, matched = d.follow(insts, pc, flags, true); matched {
			return nil, true
		}
	}

	return insts, false
}

// follow adds to set the instructions reachable from pc without reading a
// character. Assertions are tested against flags when known is set, and are
// added to the set to be tested later when it is not. The caller starts a set
// with a new d.gen.
func (d *lazyDFA) follow(set []uint32, pc uint32, flags syntax.EmptyOp, known bool) (out []uint32, matched bool) {
	d.stack = append(d.stack[:0], pc)

	for len(d.stack) > 0 {
		pc = d.stack[len(d.stack)-1]
		d.stack = d.stack[:len(d.stack)-1]

		if d.visited[pc] == d.gen {
			continue
		}
		d.visited[pc] = d.gen

		inst := &d.prog.Inst[pc]
		switch inst.Op {
		case syntax.InstMatch:
			return set, true
		case syntax.InstAlt, syntax.InstAltMatch:
			d.stack = append(d.stack, inst.Arg, inst.Out)
		case syntax.InstCapture, syntax.InstNop:
			d.stack = append(d.stack, inst.Out)
		case syntax.InstEmptyWidth:
			if !known {
				set = append(set, pc)
			} else if syntax.EmptyOp(inst.Arg)&^flags == 0 { //nolint:gosec // an EmptyOp by definition
				d.stack = append(d.stack, inst.Out)
			}
		case syntax.InstRune, syntax.InstRune1, syntax.InstRuneAny, syntax.InstRuneAnyNotNL:
			set = append(set, pc)
		case syntax.InstFail:
		}
	}

	return set, false
}

// intern returns the one state for this set, or nil when it would be new and
// the budget is spent.
func (d *lazyDFA) intern(set []uint32, matched bool, prev rune) *dfaState {
	if matched {
		return dfaMatch
	}
	if len(set) == 0 && d.anchored {
		return dfaDead
	}

	slices.Sort(set)

	s := &dfaState{insts: set, asserts: slices.ContainsFunc(set, func(pc uint32) bool {
		return d.prog.Inst[pc].Op == syntax.InstEmptyWidth
	})}
	if s.asserts {
		s.prev = prev
	}

	key := make([]byte, 0, 4*len(set)+4)
	key = binary.LittleEndian.AppendUint32(key, uint32(s.prev)) //nolint:gosec // only a key
	for _, pc := range set {
		key = binary.LittleEndian.AppendUint32(key, pc)
	}

	if old := d.states[string(key)]; old != nil {
		return old
	}

	// The transitions, the set, its copy in the key, and the fixed parts.
	d.spent += 8*len(d.reps) + 8*len(set) + 128
	if d.spent > dfaBudget {
		d.full.Store(true)
		return nil
	}

	_, s.matchAtEnd = d.resolve(s, -1)
	s.next = make([]atomic.Pointer[dfaState], len(d.reps))
	d.states[string(key)] = s

	return s
}

// prevKind maps r to one character that every assertion treats alike.
func prevKind(r rune) rune {
	switch {
	case r == '\n':
		return '\n'
	case syntax.IsWordChar(r):
		return 'a'
	default:
		return ' '
	}
}

// buildClasses splits the characters into classes. It returns false when the
// pattern needs more than 256 of them or too much work to find them.
func (d *lazyDFA) buildClasses() bool {
	bounds := []rune{0}
	split := func(lo, hi rune) { bounds = append(bounds, lo, hi+1) }

	var insts []*syntax.Inst
	asserts := false

	for i := range d.prog.Inst {
		inst := &d.prog.Inst[i]

		switch inst.Op { //nolint:exhaustive // the others do not look at characters
		case syntax.InstEmptyWidth:
			asserts = true
			continue
		case syntax.InstRuneAnyNotNL:
			split('\n', '\n')
		case syntax.InstRune, syntax.InstRune1:
			if len(inst.Rune) == 1 {
				r0 := inst.Rune[0]
				split(r0, r0)
				if syntax.Flags(inst.Arg)&syntax.FoldCase != 0 { //nolint:gosec // Flags by definition
					for r := unicode.SimpleFold(r0); r != r0; r = unicode.SimpleFold(r) {
						split(r, r)
					}
				}
			} else {
				for j := 0; j+1 < len(inst.Rune); j += 2 {
					split(inst.Rune[j], inst.Rune[j+1])
				}
			}
		default:
			continue
		}

		// A counted repeat copies its instruction many times.
		if !slices.ContainsFunc(insts, func(o *syntax.Inst) bool {
			return o.Op == inst.Op && o.Arg == inst.Arg && slices.Equal(o.Rune, inst.Rune)
		}) {
			insts = append(insts, inst)
		}
	}

	if asserts {
		split('\n', '\n')
		split('0', '9')
		split('A', 'Z')
		split('_', '_')
		split('a', 'z')
	}

	slices.Sort(bounds)
	bounds = slices.Compact(bounds)

	if len(bounds)*len(insts) > dfaMaxWork {
		return false
	}

	classes := make(map[string]uint8)
	sig := make([]byte, 0, len(insts)+1)
	d.bounds = bounds
	d.classOf = make([]uint8, len(bounds))

	for i, r := range bounds {
		sig = sig[:0]
		if asserts {
			sig = append(sig, byte(prevKind(r))) //nolint:gosec // ASCII
		}
		for _, inst := range insts {
			b := byte(0)
			if inst.MatchRune(r) {
				b = 1
			}
			sig = append(sig, b)
		}

		c, seen := classes[string(sig)]
		if !seen {
			if len(d.reps) == 256 {
				return false
			}
			c = uint8(len(d.reps)) //nolint:gosec // below 256
			classes[string(sig)] = c
			d.reps = append(d.reps, r)
		}
		d.classOf[i] = c
	}

	i := 0
	for r := range d.low {
		for i+1 < len(bounds) && int(bounds[i+1]) <= r {
			i++
		}
		d.low[r] = d.classOf[i]
	}

	return true
}
