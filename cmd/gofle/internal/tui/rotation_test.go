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
