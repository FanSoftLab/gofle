package tui

import (
	"os"
	"slices"
	"testing"
)

// After a rotation the matches must come from the new file, and a query that is
// still being typed must stay in the input.
func TestFollowTickRestartsSearchAfterRotation(t *testing.T) {
	m := newTestModel(t, []string{"x", "foo", "foo"})
	path := m.idx.FilePath()

	m.query = "foo"
	m.searchInput.SetValue("half-typ")
	m.matches, m.primaryMatches = []int64{1, 2}, []int64{1, 2}
	m.top = 2

	if err := os.Rename(path, path+".1"); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte("foo\na\nb\nc\nd\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	nm, _ := m.followTick()

	m, _ = nm.(model)
	if !m.searching || m.top != 0 || len(m.matches) != 0 {
		t.Fatalf("searching=%v top=%d matches=%v, want a fresh search", m.searching, m.top, m.matches)
	}

	if m.searchInput.Value() != "half-typ" {
		t.Fatalf("input = %q, the typed query was lost", m.searchInput.Value())
	}

	// A batch cannot be run here, so run the restarted search directly.
	got, err := m.se.SearchWithContext(m.ctx, m.effectiveSearchOptions())
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(got, []int64{0}) {
		t.Fatalf("matches in the new file = %v, want [0]", got)
	}
}

// The unfinished last line is searched again as it grows, not added twice.
func TestFollowTickSearchesGrowingLine(t *testing.T) {
	m := newTestModel(t, []string{"foo", "x"})
	m.query = "foo"
	m.matches, m.primaryMatches = []int64{0}, []int64{0}

	f, err := os.OpenFile(m.idx.FilePath(), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	for _, step := range []struct {
		add  string
		want []int64
	}{{"fo", []int64{0}}, {"o", []int64{0, 2}}, {" bar", []int64{0, 2}}, {"\nfoo\n", []int64{0, 2, 3}}} {
		if _, err := f.WriteString(step.add); err != nil {
			t.Fatal(err)
		}

		body := m.bodyKey()
		nm, _ := m.followTick()
		m, _ = nm.(model)

		if !slices.Equal(m.matches, step.want) || !slices.Equal(m.primaryMatches, step.want) {
			t.Fatalf("after %q: matches %v, primary %v, want %v", step.add, m.matches, m.primaryMatches, step.want)
		}

		if m.bodyKey() == body {
			t.Fatalf("after %q the old view would be shown", step.add)
		}
	}
}
