package tui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func genLines(n int, f func(i int) string) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = f(i)
	}

	return out
}

func appendToLog(t *testing.T, m model, s string) {
	t.Helper()

	fh, err := os.OpenFile(m.idx.FilePath(), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer fh.Close()

	if _, err := fh.WriteString(s); err != nil {
		t.Fatalf("append: %v", err)
	}
}

func filledRows(body string) int {
	n := 0
	for _, r := range strings.Split(body, "\n") {
		if strings.TrimSpace(r) != "" {
			n++
		}
	}

	return n
}

// Follow mode shows the last screenful, not the last line alone at the top.
func TestFollowTickShowsLastScreenful(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		t.Run(fmt.Sprintf("wrap=%v", wrap), func(t *testing.T) {
			m := newTestModel(t, genLines(100, func(i int) string {
				if wrap && i%3 == 0 {
					return strings.Repeat("w", 250)
				}

				return fmt.Sprintf("line %d", i)
			}))
			m.height = 20
			m.wordWrap = wrap
			m.tailOn = true

			appendToLog(t, m, "new1\nnew2\n")

			nm, _ := m.followTick()
			m = nm.(model)

			body := m.renderLogLines(m.width)
			if got := filledRows(body); got != m.height {
				t.Fatalf("filled rows = %d, want %d (top=%d topWrap=%d)", got, m.height, m.top, m.topWrap)
			}

			if !strings.Contains(body, "new2") {
				t.Fatalf("last line not on screen")
			}
		})
	}
}

// Toggling follow on in wrap mode puts the last visual row on screen.
func TestToggleTailWrapReachesEnd(t *testing.T) {
	m := newTestModel(t, genLines(60, func(i int) string { return fmt.Sprintf("L%d %s", i, strings.Repeat("z", 400)) }))
	m.height = 20
	m.wordWrap = true
	m.toggleTail()

	if got := m.remainingVisualRows(); got > m.height {
		t.Fatalf("remaining visual rows = %d, want <= %d", got, m.height)
	}
}

// A terminal resize re-clamps the viewport: topWrap stays inside the top
// line's wrapped rows, and a taller pane at the end has no empty rows.
func TestResizeClampsViewport(t *testing.T) {
	m := newTestModel(t, genLines(100, func(int) string { return strings.Repeat("x", 300) }))
	m.height = 20
	m.wordWrap = true
	m.top = 50
	m.topWrap = 3

	nm, _ := m.Update(tea.WindowSizeMsg{Width: 400, Height: 30})
	m = nm.(model)

	if wr := m.wrapRows(m.top); m.topWrap >= wr {
		t.Fatalf("topWrap = %d, top line has %d rows", m.topWrap, wr)
	}

	m2 := newTestModel(t, genLines(100, func(i int) string { return fmt.Sprintf("line %d", i) }))
	m2.height = 20
	m2.top = 80 // last screenful for height 20

	nm, _ = m2.Update(tea.WindowSizeMsg{Width: 100, Height: 60})
	m2 = nm.(model)

	if got := filledRows(m2.renderLogLines(m2.width)); got != m2.height {
		t.Fatalf("filled rows after taller resize = %d, want %d", got, m2.height)
	}
}

// Two files with the same line count and position must not share the
// memoized body (session switch).
func TestViewMemoKeyedByFile(t *testing.T) {
	a := newTestModel(t, genLines(50, func(i int) string { return fmt.Sprintf("AAAA %d", i) }))
	b := newTestModel(t, genLines(50, func(i int) string { return fmt.Sprintf("BBBB %d", i) }))

	_ = a.View()

	vb := b.View()
	if strings.Contains(vb, "AAAA") || !strings.Contains(vb, "BBBB") {
		t.Fatalf("session B shows file A's body")
	}
}

// A new highlight query with the same match set re-renders the body.
func TestViewMemoKeyedByHighlight(t *testing.T) {
	m := newTestModel(t, genLines(10, func(i int) string { return fmt.Sprintf("alpha beta %d", i) }))
	m.query = "alpha"
	m.searchOpts.Query = "alpha"
	k1 := m.bodyKey()
	m.query = "beta"
	m.searchOpts.Query = "beta"

	if k1 == m.bodyKey() {
		t.Fatalf("bodyKey ignores the highlight query")
	}
}

// Navigating results (split view) keeps the selected match on screen in the
// log pane, with and without word wrap, and pauses follow so a tail poll does
// not scroll the log back to the end.
func TestResultsNavigationSyncsLogPane(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		t.Run(fmt.Sprintf("wrap=%v", wrap), func(t *testing.T) {
			m := newTestModel(t, genLines(2000, func(i int) string {
				s := fmt.Sprintf("L%04d", i)
				if i%3 == 0 {
					s += " " + strings.Repeat("w", 200)
				}

				return s
			}))
			m.height = 20
			m.width = 160
			m.wordWrap = wrap
			m.splitView = true
			m.splitFocus = 1
			m.tailOn = true

			for i := 0; i < 2000; i += 97 {
				m.matches = append(m.matches, int64(i))
			}

			keys := []tea.KeyMsg{
				{Type: tea.KeyDown},
				{Type: tea.KeyRunes, Runes: []rune{'j'}},
				{Type: tea.KeyPgDown},
				{Type: tea.KeyRunes, Runes: []rune{'k'}},
				{Type: tea.KeyEnter},
			}
			for _, k := range keys {
				nm, _ := m.Update(k)
				m = nm.(model)

				target := fmt.Sprintf("L%04d", m.matches[m.matchCursor])
				if !strings.Contains(strings.Join(m.logRows(m.logPaneWidth()), "\n"), target) {
					t.Fatalf("after %v: match %s not in the log pane (top=%d topWrap=%d)", k, target, m.top, m.topWrap)
				}
			}

			if m.tailOn {
				t.Fatalf("follow still on after a jump to a match")
			}

			top := m.top
			appendToLog(t, m, "x1\nx2\n")

			nm, _ := m.followTick()
			m = nm.(model)

			if m.top != top {
				t.Fatalf("tail poll moved the log from %d to %d after a jump", top, m.top)
			}
		})
	}
}

// Goto line pauses follow too.
func TestGotoPausesFollow(t *testing.T) {
	m := newTestModel(t, genLines(500, func(i int) string { return fmt.Sprintf("line %d", i) }))
	m.height = 20
	m.tailOn = true
	m.gotoInput.SetValue("100")
	m.runGoto()

	if m.tailOn || m.top != 99 {
		t.Fatalf("goto: tailOn=%v top=%d, want false/99", m.tailOn, m.top)
	}
}

// A footer row that appears (status message) shrinks the body by one row. A
// view at the end of the file must still show the last line afterwards.
func TestFooterRowKeepsLastLineVisible(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		m := newTestModel(t, genLines(300, func(i int) string { return fmt.Sprintf("row %d %s", i, strings.Repeat("w", i%150)) }))
		nm, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		m = nm.(model)
		m.wordWrap = wrap
		m.scrollToEnd()
		m.status = "something happened"
		m.recomputeHeight()
		if got := m.logLastVisible(); got != 299 {
			t.Fatalf("wrap=%v: last visible line %d, want 299", wrap, got)
		}
	}
}
