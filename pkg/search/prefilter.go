package search

import (
	"bytes"
	"regexp"
	"regexp/syntax"
	"unicode/utf8"
)

// Literal prefilter for regex search.
//
// Go's regexp has no literal-prefix skip for most patterns (alternations,
// case-insensitive literals), so every line runs through the backtracker:
// a (?i) alternation over 200k lines took ~25x longer than a plain substring
// search. requiredLiterals derives a set of strings such that every match of
// the pattern contains at least one of them. Lines that contain none are
// rejected with a fast substring test; only the rest reach re.Match.
//
// The prefilter must never reject a matching line:
//   - Case-sensitive literals are compared as exact bytes (a regex literal
//     matches only its own UTF-8 encoding).
//   - Case-insensitive literals are used only when ASCII. Go folds with the
//     Unicode simple-fold orbit, where some ASCII letters also match non-ASCII
//     runes (k ~ U+212A KELVIN SIGN, s ~ U+017F LONG S). For such literals a
//     line with any non-ASCII byte is passed to the regex unconditionally.
//   - Non-ASCII case-insensitive literals disable the prefilter (their fold
//     orbits do not match a simple lower-case compare).

const (
	maxPrefilterLits   = 16
	minPrefilterLitLen = 2
)

type literalPrefilter struct {
	lits [][]byte // lower-cased when fold
	fold bool
	// nonASCIIFold: a folded literal contains k or s, whose fold orbits
	// include non-ASCII runes; lines with non-ASCII bytes skip the prefilter.
	nonASCIIFold bool
	// exact: the pattern is only an alternation of these literals (with one
	// case mode), so a literal hit is the match and the regex is not run.
	exact bool
}

// newLiteralPrefilter returns nil when the pattern has no usable literals.
func newLiteralPrefilter(pattern string) *literalPrefilter {
	re, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return nil
	}

	lits, fold, ok := requiredLiterals(re.Simplify())
	if !ok || len(lits) == 0 || len(lits) > maxPrefilterLits {
		return nil
	}

	p := &literalPrefilter{fold: fold, exact: pureLiterals(re.Simplify(), fold)}
	for _, l := range lits {
		if len(l) < minPrefilterLitLen {
			return nil
		}
		if fold {
			if !isASCII(l) {
				return nil
			}
			lower := []byte(l)
			for i, c := range lower {
				if 'A' <= c && c <= 'Z' {
					lower[i] = c + 'a' - 'A'
				}
				if lower[i] == 'k' || lower[i] == 's' {
					p.nonASCIIFold = true
				}
			}
			p.lits = append(p.lits, lower)
		} else {
			p.lits = append(p.lits, []byte(l))
		}
	}

	return p
}

// pureLiterals reports whether re is literals joined by alternation (and
// captures), all in the given case mode.
func pureLiterals(re *syntax.Regexp, fold bool) bool {
	switch re.Op { //nolint:exhaustive // anything else is not a plain literal set
	case syntax.OpLiteral:
		return len(re.Rune) > 0 && (re.Flags&syntax.FoldCase != 0) == fold
	case syntax.OpCapture:
		return pureLiterals(re.Sub[0], fold)
	case syntax.OpAlternate:
		for _, sub := range re.Sub {
			if !pureLiterals(sub, fold) {
				return false
			}
		}
		return true
	}

	return false
}

// literalHit reports whether line contains one of the literals.
func (p *literalPrefilter) literalHit(line []byte) bool {
	for _, l := range p.lits {
		if p.fold {
			if indexFoldASCII(line, l) >= 0 {
				return true
			}
		} else if bytes.Contains(line, l) {
			return true
		}
	}

	return false
}

// mayMatch reports whether line can match; false is definitive.
func (p *literalPrefilter) mayMatch(line []byte) bool {
	if p.literalHit(line) {
		return true
	}

	return p.nonASCIIFold && !isASCIIBytes(line)
}

// requiredLiterals returns literals one of which every match contains.
// fold reports that some literal is case-insensitive (then all are compared
// case-insensitively, which only widens the candidate set).
func requiredLiterals(re *syntax.Regexp) (lits []string, fold, ok bool) {
	switch re.Op { //nolint:exhaustive // every other op has no required literal
	case syntax.OpLiteral:
		if len(re.Rune) == 0 {
			return nil, false, false
		}
		return []string{string(re.Rune)}, re.Flags&syntax.FoldCase != 0, true

	case syntax.OpCapture, syntax.OpPlus:
		return requiredLiterals(re.Sub[0])

	case syntax.OpRepeat:
		if re.Min < 1 {
			return nil, false, false
		}
		return requiredLiterals(re.Sub[0])

	case syntax.OpConcat:
		// Any one required sub-part will do: take the one with the longest
		// shortest literal (fewer false candidates).
		best, bestScore := []string(nil), -1
		bestFold := false
		for _, sub := range re.Sub {
			l, f, ok := requiredLiterals(sub)
			if !ok {
				continue
			}
			score := minLen(l)*4 - len(l)
			if score > bestScore {
				best, bestScore, bestFold = l, score, f
			}
		}
		return best, bestFold, best != nil

	case syntax.OpAlternate:
		var all []string
		anyFold := false
		for _, sub := range re.Sub {
			l, f, ok := requiredLiterals(sub)
			if !ok {
				return nil, false, false
			}
			all = append(all, l...)
			anyFold = anyFold || f
			if len(all) > maxPrefilterLits {
				return nil, false, false
			}
		}
		return all, anyFold, true
	}

	return nil, false, false
}

func minLen(lits []string) int {
	m := -1
	for _, l := range lits {
		if n := utf8.RuneCountInString(l); m < 0 || n < m {
			m = n
		}
	}

	return m
}

func isASCIIBytes(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}

	return true
}

// regexMatcher returns a function equal to re.Match but faster: the literal
// prefilter rejects lines first, then the DFA (dfa.go) decides, and the regex
// itself runs only on lines the DFA gives up on.
func regexMatcher(re *regexp.Regexp, pattern string) func([]byte) bool {
	p := newLiteralPrefilter(pattern)

	if p != nil && p.exact {
		// A literal hit is the match. A line with non-ASCII bytes may still
		// match through a non-ASCII fold (KELVIN SIGN for k): ask the regex.
		return func(line []byte) bool {
			if p.literalHit(line) {
				return true
			}
			return p.nonASCIIFold && !isASCIIBytes(line) && re.Match(line)
		}
	}

	match := re.Match
	if d := newLazyDFA(pattern); d != nil {
		match = func(line []byte) bool {
			if matched, ok := d.match(line); ok {
				return matched
			}
			return re.Match(line)
		}
	}

	if p == nil {
		return match
	}

	return func(line []byte) bool {
		return p.mayMatch(line) && match(line)
	}
}

// indexFoldASCII returns the first index of sub in s, ignoring ASCII case.
// sub must be lower-case ASCII. Candidates come from bytes.IndexByte (SIMD)
// on both cases of the first byte; each case's next position is kept until
// passed, so a byte that is absent is searched for only once.
func indexFoldASCII(s, sub []byte) int {
	m := len(sub)
	if m == 0 {
		return 0
	}
	last := len(s) - m // last start position
	if last < 0 {
		return -1
	}

	lo := sub[0]
	up := lo
	if 'a' <= lo && lo <= 'z' {
		up = lo - ('a' - 'A')
	}

	nextLo, nextUp := -2, -2 // -2: not searched yet; -1: none left
	for i := 0; i <= last; {
		if nextLo != -1 && nextLo < i {
			nextLo = indexByteFrom(s[:last+1], lo, i)
		}
		pos := nextLo
		if up != lo {
			if nextUp != -1 && nextUp < i {
				nextUp = indexByteFrom(s[:last+1], up, i)
			}
			if nextUp >= 0 && (pos < 0 || nextUp < pos) {
				pos = nextUp
			}
		}
		if pos < 0 {
			return -1
		}
		if equalFoldASCIITail(s[pos+1:pos+m], sub[1:]) {
			return pos
		}
		i = pos + 1
	}

	return -1
}

func indexByteFrom(s []byte, c byte, from int) int {
	j := bytes.IndexByte(s[from:], c)
	if j < 0 {
		return -1
	}

	return from + j
}

// equalFoldASCIITail compares s to lower-case ASCII sub, folding s.
func equalFoldASCIITail(s, sub []byte) bool {
	for j, want := range sub {
		c := s[j]
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != want {
			return false
		}
	}

	return true
}
