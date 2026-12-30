package search

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// dfaPatterns cover every instruction and assertion the program can hold.
var dfaPatterns = []string{
	`latency=[89]\d{2}ms`, `\b[0-9a-f]{12}\b.*\d{4}ms`, `^a`, `a$`, `^$`, `^a*$`, `x*`, `$^`,
	`\bfoo\b`, `\Bo`, `o\B`, `(?m)^b`, `(?m)a$`, `\Aa`, `a\z`, `(?s)a.b`, `a.b`, `[^a]b`,
	`(a|ab)(c|bcd)$`, `(a+)+$`, `a{2,4}b`, `(?i)k`, `(?i)ſ`, `(?i)привіт`, `привіт|світ`,
	`\p{L}+\d`, `\P{L}{3}`, `[а-яіїє]+ы?`, `\x{FFFD}`, `[^\x00-\x7F]`, `\w+@\w+`, `(^|\s)b(\s|$)`,
	`\b`, `\B`, `a\b.`, `(?:^b|a\b)k?`, `[^\n]$`, `(|a)b`, `\s\S\s`, `(?i:B)a`,
}

func randomLine(r *rand.Rand, buf []byte) []byte {
	parts := []string{
		"a", "b", "ab", "k", "K", "\u212A", "s", "ſ", "foo", "o", " ", "\n", "_", "9", "812ms",
		"latency=", "0123456789ab", "привіт", "Привіт", "світ", "ы", "\xff", "\xd0", "\xe2\x84", "\uFFFD", "@", "😀", ".",
	}

	for range r.IntN(9) {
		buf = append(buf, parts[r.IntN(len(parts))]...)
	}

	return buf
}

func TestLazyDFAMatchesRegexp(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	for _, p := range dfaPatterns {
		for _, cs := range []bool{true, false} {
			pattern := regexPattern(p, cs)
			re := regexp.MustCompile(pattern)
			d := newLazyDFA(pattern)
			if d == nil {
				t.Fatalf("%q: no DFA", pattern)
			}
			for range 4000 {
				line := randomLine(r, nil)
				got, ok := d.match(line)
				if want := re.Match(line); !ok || got != want {
					t.Fatalf("%q on %q: DFA %v (ok %v), regexp %v", pattern, line, got, ok, want)
				}
			}
		}
	}
}

// Every worker shares one DFA; run with -race.
func TestLazyDFAConcurrent(t *testing.T) {
	const pattern = `(?i)\b[a-k]+\d?\b.*(o|привіт)$`
	re := regexp.MustCompile(pattern)
	d := newLazyDFA(pattern)

	var wg sync.WaitGroup
	for w := range 8 {
		wg.Go(func() {
			r := rand.New(rand.NewPCG(uint64(w), 1))
			for range 3000 {
				line := randomLine(r, nil)
				if got, ok := d.match(line); !ok || got != re.Match(line) {
					t.Errorf("%q: DFA %v (ok %v)", line, got, ok)
					return
				}
			}
		})
	}
	wg.Wait()
}

// This pattern needs about 2^18 states: the memory stays bounded and the lines
// over the budget get their answer from the regex.
func TestLazyDFABudget(t *testing.T) {
	const pattern = `[ab]*a[ab]{18}c`
	re := regexp.MustCompile(pattern)
	d := newLazyDFA(pattern)
	match := regexMatcher(re, pattern)
	r := rand.New(rand.NewPCG(9, 9))

	fellBack := false
	for range 3000 {
		var sb strings.Builder
		for range 100 {
			sb.WriteByte("ab"[r.IntN(2)])
		}
		if r.IntN(2) == 0 {
			sb.WriteByte('c')
		}
		line := []byte(sb.String())
		want := re.Match(line)
		if got, ok := d.match(line); !ok {
			fellBack = true
		} else if got != want {
			t.Fatalf("%q: DFA %v, regexp %v", line, got, want)
		}
		if match(line) != want {
			t.Fatalf("%q: regexMatcher differs from regexp", line)
		}
	}
	if !fellBack {
		t.Error("the budget was never reached")
	}
	if got := len(d.states) * 8 * len(d.reps); got > dfaBudget {
		t.Errorf("%d bytes of transitions, budget %d", got, dfaBudget)
	}
}

func FuzzLazyDFA(f *testing.F) {
	for _, p := range dfaPatterns {
		f.Add(p, "foo ab привіт 812ms\xff")
	}
	f.Fuzz(func(t *testing.T, pattern, line string) {
		re, err := regexp.Compile(pattern)
		if err != nil || len(pattern) > 256 {
			return
		}
		d := newLazyDFA(pattern)
		if d == nil {
			return
		}
		if got, ok := d.match([]byte(line)); ok && got != re.MatchString(line) {
			t.Fatalf("%q on %q: DFA %v", pattern, line, got)
		}
	})
}

// BenchmarkRegexCommonLiteral searches for a pattern whose literal is on every
// line, so the prefilter rejects nothing.
func BenchmarkRegexCommonLiteral(b *testing.B) {
	idx := benchFile(b, 200_000, 100)
	defer idx.Close()
	se := NewSearchEngine(idx)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := se.Search(SearchOptions{Query: `latency=[89]\d{2}ms`, IsRegex: true}); err != nil {
			b.Fatal(err)
		}
	}
}
