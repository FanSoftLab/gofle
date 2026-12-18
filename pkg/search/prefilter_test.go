package search

import (
	"bytes"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The prefilter must give exactly re.Match: it may only skip lines the regex
// would reject.
func TestRegexPrefilterMatchesRegex(t *testing.T) {
	lines := []string{
		"", "a", "Exception: boom", "EXCEPTION", "exceptio", "timeout after 5s",
		"TimeOut", "time out", "connection reset", "ERROR db", "warn: disk",
		"\u212A", "\u212Aelvin", "kelvin", "\u017Fession", "session",
		"Помилка з'єднання", "ПОМИЛКА", "invalid \xff\xfe utf8 Exception",
		"σίσυφος", "ΣΊΣΥΦΟΣ", "ς final", "abcabc", "foo123bar", "foobar",
		"user=alice id=42", "GET /api/v1/items 200", "POST /login 401",
	}
	patterns := []string{
		"Exception|timeout", "(?i)Exception|timeout", "(?i)kelvin", "(?i)session",
		"(?i)помилка", "помилка|ПОМИЛКА", "(?i)σίσυφος", "foo\\d+bar", "(?i)foo.*bar",
		"(abc)+", "(abc){2}", "a?bc", "x*", "^$", "(?i)get|post", "id=\\d+",
		"(?i)(error|warn):? (db|disk)", "[Ee]xception", "time\\s?out", "(?s).",
		"(?i)ERROR db|ZZZ", "\\x{212A}", "(?i)k", "status=(200|401)",
	}
	for _, p := range patterns {
		for _, cs := range []bool{true, false} {
			pattern := regexPattern(p, cs)
			re := regexp.MustCompile(pattern)
			match := regexMatcher(re, pattern)
			for _, l := range lines {
				if got, want := match([]byte(l)), re.Match([]byte(l)); got != want {
					t.Errorf("pattern %q line %q: prefiltered %v, regex %v", pattern, l, got, want)
				}
			}
		}
	}
}

func TestPrefilterBuiltForLiteralPatterns(t *testing.T) {
	for _, p := range []string{"(?i)Exception|timeout", "foo\\d+bar", "(?i)error: (db|disk)"} {
		if newLiteralPrefilter(p) == nil {
			t.Errorf("%q: expected a prefilter", p)
		}
	}
	for _, p := range []string{"a?b", "\\d+", "(?i)помилка", "x|.*"} {
		if newLiteralPrefilter(p) != nil {
			t.Errorf("%q: expected no prefilter", p)
		}
	}
}

func naiveIndexFold(s, sub []byte) int {
	return bytes.Index(bytes.ToLower(s), sub)
}

func TestIndexFoldASCIIRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	alpha := []byte("aAbBeE-_ 1")
	for range 20000 {
		s := make([]byte, r.IntN(40))
		for i := range s {
			s[i] = alpha[r.IntN(len(alpha))]
		}
		sub := make([]byte, r.IntN(4))
		for i := range sub {
			sub[i] = bytes.ToLower([]byte{alpha[r.IntN(len(alpha))]})[0]
		}
		if got, want := indexFoldASCII(s, sub), naiveIndexFold(s, sub); got != want {
			t.Fatalf("indexFoldASCII(%q, %q) = %d, want %d", s, sub, got, want)
		}
	}
}

// containsFoldRune must agree with the rune-by-rune reference on every input,
// including İ, Kelvin sign, final sigma and invalid UTF-8.
func TestContainsFoldRuneMatchesSlow(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	alpha := []rune("вВаАиІіİıKkKσΣςёЁфФщЩ \xff-")
	pick := func(n int) []rune {
		out := make([]rune, n)
		for i := range out {
			out[i] = alpha[r.IntN(len(alpha))]
		}
		return out
	}
	for range 60000 {
		content := []byte(string(pick(r.IntN(16))))
		if r.IntN(4) == 0 {
			// Invalid bytes, sometimes right before a valid rune.
			at := r.IntN(len(content) + 1)
			bad := [][]byte{{0xff}, {0xd0}, {0xe0, 0x80}, {0xd0, 0xd0}}[r.IntN(4)]
			content = append(content[:at:at], append(bad, content[at:]...)...)
		}
		q := []rune(strings.ToLower(string(pick(1 + r.IntN(5)))))
		if got, want := containsFoldRune(content, q), containsFoldRuneSlow(content, q); got != want {
			t.Fatalf("containsFoldRune(%q, %q) = %v, slow %v", content, string(q), got, want)
		}
	}
}

// filterByRuns reads spans that bridge unlisted lines; it must return exactly
// the listed lines a per-line read keeps, for dense, sparse and gappy lists.
func TestFilterByRunsMatchesPerLine(t *testing.T) {
	var sb strings.Builder
	for i := range 3000 {
		if i%3 == 0 {
			sb.WriteString("level=ERROR keep line\n")
		} else {
			sb.WriteString("level=info other\n")
		}
	}
	idx := newIndexer(t, sb.String())
	se := NewSearchEngine(idx)
	keep := func(b []byte) bool { return bytes.Contains(b, []byte("ERROR")) }

	r := rand.New(rand.NewPCG(5, 6))
	for _, step := range []int{1, 2, 7, 16, 17, 40, 500} {
		var lines []int64
		for ln := int64(r.IntN(step)); ln < 3000; ln += int64(1 + r.IntN(step)) {
			lines = append(lines, ln)
		}
		got, err := se.filterByRuns(t.Context(), keep, lines)
		if err != nil {
			t.Fatal(err)
		}
		var want []int64
		for _, ln := range lines {
			b, err := idx.GetLineBytes(ln)
			if err != nil {
				t.Fatal(err)
			}
			if keep(b) {
				want = append(want, ln)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("step %d: %d lines kept, want %d", step, len(got), len(want))
		}
	}
}
