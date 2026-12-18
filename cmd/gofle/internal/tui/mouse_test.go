package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"GoFLE/pkg/config"
	"GoFLE/pkg/search"

	tea "github.com/charmbracelet/bubbletea"
)

// mouseModel returns a sized viewer over n generated lines with mouse on.
func mouseModel(t *testing.T, n, w, h int) model {
	t.Helper()
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line-%03d payload", i)
		if i%10 == 0 {
			lines[i] = fmt.Sprintf("line-%03d ERROR payload", i)
		}
	}
	m := newTestModel(t, lines)
	m.mouseOn = true
	nm, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})

	return nm.(model)
}

// withSearch runs a search for q and applies the result like the viewer.
func withSearch(t *testing.T, m model, q string) model {
	t.Helper()
	res, err := m.se.Search(search.SearchOptions{Query: q})
	if err != nil {
		t.Fatal(err)
	}
	m.query = q
	m.applyMatchResult(res)
	m.recomputeHeight()

	return m
}

func send(m model, msg tea.Msg) model {
	nm, _ := m.Update(msg)
	return nm.(model)
}

func press(x, y int) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}
}

func motion(x, y int) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion}
}

func release(x, y int) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonNone, Action: tea.MouseActionRelease}
}

func wheel(x, y, dir int) tea.MouseMsg {
	b := tea.MouseButtonWheelDown
	if dir < 0 {
		b = tea.MouseButtonWheelUp
	}

	return tea.MouseMsg{X: x, Y: y, Button: b, Action: tea.MouseActionPress}
}

// fakeClock makes double-click timing deterministic.
func fakeClock(t *testing.T) *time.Time {
	t.Helper()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	prev := nowFunc
	nowFunc = func() time.Time { return now }
	t.Cleanup(func() { nowFunc = prev })

	return &now
}

// Every frame row must stay inside the terminal and leave the last column
// free (a full row soft-wraps in many terminals); the frame has exactly H rows.
func TestFrameFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{40, 10}, {59, 17}, {80, 24}, {120, 40}} {
		for _, split := range []bool{false, true} {
			for _, wrap := range []bool{false, true} {
				m := mouseModel(t, 200, size[0], size[1])
				m = withSearch(t, m, "ERROR")
				m.splitView = split
				m.wordWrap = wrap
				m.recomputeHeight()
				rows := strings.Split(m.View(), "\n")
				if len(rows) != size[1] {
					t.Errorf("%v split=%v wrap=%v: %d rows, want %d", size, split, wrap, len(rows), size[1])
				}
				for i, r := range rows {
					if w := displayWidthNoANSI(r); w > size[0]-1 {
						t.Errorf("%v split=%v wrap=%v: row %d is %d cells, max %d: %q",
							size, split, wrap, i, w, size[0]-1, stripANSI(r))
					}
				}
			}
		}
	}
}

// Wrapped rows used to be clipped 2 cells short of the wrap budget, so two
// characters of every full wrapped row never reached the screen.
func TestWrapShowsEveryCharacter(t *testing.T) {
	var line strings.Builder
	for i := range 90 {
		line.WriteString(strconv.Itoa(i % 10))
	}
	want := line.String()

	for _, split := range []bool{false, true} {
		m := newTestModel(t, []string{want, "other"})
		nm, _ := m.Update(tea.WindowSizeMsg{Width: 70, Height: 20})
		m = nm.(model)
		m.wordWrap = true
		if split {
			m = withSearch(t, m, "other")
			m.splitView = true
			m.recomputeHeight()
			m.top, m.topWrap = 0, 0
		}
		var got strings.Builder
		for _, r := range m.logRows(m.logPaneWidth()) {
			r = stripANSI(r)
			if i := strings.Index(r, "│ "); i >= 0 {
				r = strings.TrimRight(r[i+len("│ "):], " ")
				if r == "other" {
					break
				}
				got.WriteString(r)
			}
		}
		if got.String() != want {
			t.Errorf("split=%v: shown %q, want %q", split, got.String(), want)
		}
	}
}

// logItemAtRow must agree with the rendered rows: the gutter number of a row
// (or of the row that starts its line) is the line it maps to.
func TestLogItemAtRowMatchesRender(t *testing.T) {
	lines := make([]string, 60)
	for i := range lines {
		lines[i] = fmt.Sprintf("%02d ", i) + strings.Repeat("x", (i%4)*30)
	}
	for _, wrap := range []bool{false, true} {
		for _, topWrap := range []int{0, 1} {
			m := newTestModel(t, lines)
			nm, _ := m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
			m = nm.(model)
			m.wordWrap = wrap
			m.top = 3
			m.topWrap = topWrap
			m.clampViewport()
			rows := m.logRows(m.logPaneWidth())
			cur := int64(-1)
			for y, r := range rows {
				plain := stripANSI(r)
				if num := strings.TrimSpace(strings.SplitN(plain, "│", 2)[0]); num != "" {
					n, _ := strconv.ParseInt(num, 10, 64)
					cur = n - 1
				} else if cur < 0 {
					cur = m.top // continuation rows of the top line
				}
				got, ok := m.logItemAtRow(y)
				if !ok || got != cur {
					t.Fatalf("wrap=%v topWrap=%d row %d: logItemAtRow=%d,%v want %d (%q)",
						wrap, topWrap, y, got, ok, cur, plain)
				}
			}
		}
	}
}

func TestMouseWheelScrollsLogAndPausesFollow(t *testing.T) {
	m := mouseModel(t, 200, 80, 24)
	l := m.buildLayout()
	m = send(m, wheel(5, l.bodyY+2, 1))
	if m.top != wheelStep {
		t.Fatalf("wheel down: top=%d, want %d", m.top, wheelStep)
	}

	m.tailOn = true
	m = send(m, wheel(5, l.bodyY+2, -1))
	if m.top != 0 {
		t.Fatalf("wheel up: top=%d, want 0", m.top)
	}
	if m.tailOn {
		t.Fatal("wheel up must pause follow")
	}
}

func TestMouseWheelResultsKeepsCursor(t *testing.T) {
	m := mouseModel(t, 400, 100, 24)
	m = withSearch(t, m, "ERROR")
	m.splitView = true
	m.recomputeHeight()
	l := m.buildLayout()
	cursor := m.matchCursor
	m = send(m, wheel(l.resX+2, l.bodyY+1, 1))
	if m.resTop != wheelStep {
		t.Fatalf("resTop=%d, want %d", m.resTop, wheelStep)
	}
	if m.matchCursor != cursor {
		t.Fatalf("wheel moved the match cursor: %d -> %d", cursor, m.matchCursor)
	}
}

// A click on a result selects it and scrolls the log pane to its line.
func TestMouseClickResultSyncsLog(t *testing.T) {
	m := mouseModel(t, 400, 100, 24)
	m = withSearch(t, m, "ERROR")
	m.splitView = true
	m.recomputeHeight()
	m.tailOn = true
	l := m.buildLayout()

	m = send(m, press(l.resX+3, l.bodyY+5))
	m = send(m, release(l.resX+3, l.bodyY+5))
	if m.matchCursor != 5 || m.splitFocus != 1 {
		t.Fatalf("matchCursor=%d focus=%d, want 5 and results focus", m.matchCursor, m.splitFocus)
	}
	if m.tailOn {
		t.Fatal("click on a result must pause follow")
	}
	target := m.matches[5]
	if target < m.top || target > m.logLastVisible() {
		t.Fatalf("line %d not visible in log pane (top %d..%d)", target, m.top, m.logLastVisible())
	}
}

func TestMouseDoubleClickResultFocusesLog(t *testing.T) {
	clock := fakeClock(t)
	m := mouseModel(t, 400, 100, 24)
	m = withSearch(t, m, "ERROR")
	m.splitView = true
	m.recomputeHeight()
	l := m.buildLayout()

	m = send(m, press(l.resX+3, l.bodyY+2))
	*clock = clock.Add(100 * time.Millisecond)
	m = send(m, press(l.resX+3, l.bodyY+2))
	if m.splitFocus != 0 || m.top != m.matches[2] {
		t.Fatalf("double-click: focus=%d top=%d, want log focus and top=%d", m.splitFocus, m.top, m.matches[2])
	}
}

func TestMouseDragSelectsLines(t *testing.T) {
	m := mouseModel(t, 200, 80, 24)
	l := m.buildLayout()
	m.top = 10
	m = send(m, press(8, l.bodyY+2))
	if m.selActive {
		t.Fatal("a press alone must not start a selection")
	}
	m = send(m, motion(8, l.bodyY+6))
	m = send(m, release(8, l.bodyY+6))
	lo, hi, ok := m.selectionBounds()
	if !ok || lo != 12 || hi != 16 {
		t.Fatalf("selection = %d..%d (%v), want 12..16", lo, hi, ok)
	}

	// Scrolling with keys keeps a mouse selection where it is.
	m = send(m, tea.KeyMsg{Type: tea.KeyDown})
	if lo2, hi2, _ := m.selectionBounds(); lo2 != lo || hi2 != hi {
		t.Fatalf("selection moved on scroll: %d..%d", lo2, hi2)
	}

	// A click without a drag clears it.
	m = send(m, press(8, l.bodyY+1))
	m = send(m, release(8, l.bodyY+1))
	if m.selActive {
		t.Fatal("click must clear the selection")
	}
}

func TestMouseDragPastEdgeScrolls(t *testing.T) {
	m := mouseModel(t, 200, 80, 24)
	l := m.buildLayout()
	m.top = 50
	m = send(m, press(8, l.bodyY+1))
	m = send(m, motion(8, l.bodyY-1))
	if m.top != 49 {
		t.Fatalf("drag above the pane: top=%d, want 49", m.top)
	}
	if lo, hi, _ := m.selectionBounds(); lo != 49 || hi != 51 {
		t.Fatalf("selection %d..%d, want 49..51", lo, hi)
	}
}

func TestMouseDoubleClickSelectsLine(t *testing.T) {
	clock := fakeClock(t)
	m := mouseModel(t, 200, 80, 24)
	l := m.buildLayout()
	m = send(m, press(8, l.bodyY+3))
	m = send(m, release(8, l.bodyY+3))
	*clock = clock.Add(150 * time.Millisecond)
	m = send(m, press(8, l.bodyY+3))
	if lo, hi, ok := m.selectionBounds(); !ok || lo != 3 || hi != 3 {
		t.Fatalf("double-click selection %d..%d (%v), want line 3", lo, hi, ok)
	}

	// Too slow: two single clicks.
	m.selActive = false
	m = send(m, press(8, l.bodyY+4))
	*clock = clock.Add(time.Second)
	m = send(m, press(8, l.bodyY+4))
	if m.selActive {
		t.Fatal("slow second click must not select")
	}
}

func TestMouseScrollbarJumps(t *testing.T) {
	m := mouseModel(t, 500, 80, 24)
	l := m.buildLayout()
	m.tailOn = true
	m = send(m, press(l.logSB, l.bodyY+l.bodyH-1))
	if m.top != m.viewableEnd() {
		t.Fatalf("bottom of bar: top=%d, want %d", m.top, m.viewableEnd())
	}
	if m.tailOn {
		t.Fatal("scrollbar jump must pause follow")
	}
	m = send(m, motion(l.logSB, l.bodyY))
	if m.top != 0 {
		t.Fatalf("drag to top of bar: top=%d, want 0", m.top)
	}
	m = send(m, release(l.logSB, l.bodyY))
	if m.drag.kind != dragNone {
		t.Fatal("release must end the drag")
	}
}

func TestScrollbarThumb(t *testing.T) {
	if _, _, ok := thumbSpan(10, 5, 10, 0); ok {
		t.Fatal("no thumb when everything fits")
	}
	if s, e, _ := thumbSpan(10, 100, 10, 0); s != 0 || e != 1 {
		t.Fatalf("top: %d..%d", s, e)
	}
	if s, e, _ := thumbSpan(10, 100, 10, 90); s != 9 || e != 10 {
		t.Fatalf("bottom: %d..%d", s, e)
	}
	if s, e, _ := thumbSpan(10, 20, 10, 5); e-s != 5 || s != 2 {
		t.Fatalf("half: %d..%d", s, e)
	}
}

func TestMouseHeaderFocusesPane(t *testing.T) {
	m := mouseModel(t, 400, 100, 24)
	m = withSearch(t, m, "ERROR")
	m.splitView = true
	m.recomputeHeight()
	l := m.buildLayout()
	_ = m.View()
	m = send(m, press(l.resX+2, l.bodyY-1))
	if m.splitFocus != 1 {
		t.Fatal("results header click must focus results")
	}
	_ = m.View()
	m = send(m, press(2, l.bodyY-1))
	if m.splitFocus != 0 {
		t.Fatal("log header click must focus log")
	}
}

func TestMouseTabClickSwitchesAndMiddleCloses(t *testing.T) {
	m := mouseModel(t, 50, 100, 24)
	second := filepath.Join(t.TempDir(), "second.log")
	if err := os.WriteFile(second, []byte("a\nb\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.openInNewTab(second); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, s := range m.sessions {
			if s != nil && s.cleanup != nil {
				s.cleanup()
			}
		}
	})
	m.recomputeHeight()
	if m.activeSession != 1 {
		t.Fatalf("active=%d after opening a tab", m.activeSession)
	}

	_ = m.View()
	m = send(m, press(2, 0))
	if m.activeSession != 0 {
		t.Fatalf("left click on tab 1: active=%d", m.activeSession)
	}

	_ = m.View()
	x := strings.Index(stripANSI(strings.Split(m.View(), "\n")[0]), "second")
	m = send(m, tea.MouseMsg{X: x, Y: 0, Button: tea.MouseButtonMiddle, Action: tea.MouseActionPress})
	if len(m.sessions) != 1 {
		t.Fatalf("middle click must close the tab, %d left", len(m.sessions))
	}
}

func TestMouseOverlayRecentPick(t *testing.T) {
	clock := fakeClock(t)
	m := mouseModel(t, 20, 80, 24)
	m.recentMode = true
	m.recentList = []config.RecentFileItem{{Path: "/tmp/a.log"}, {Path: "/tmp/b.log"}, {Path: "/tmp/c.log"}}

	frame := strings.Split(m.View(), "\n")
	y := -1
	for i, r := range frame {
		if strings.Contains(r, "c.log") {
			y = i
		}
	}
	if y < 0 {
		t.Fatal("c.log not rendered")
	}
	m = send(m, press(4, y))
	if m.recentCursor != 2 {
		t.Fatalf("recentCursor=%d, want 2", m.recentCursor)
	}
	// The metadata row under the path belongs to the same entry.
	_ = m.View()
	m = send(m, press(10, y-1))
	if m.recentCursor != 1 {
		t.Fatalf("metadata row: recentCursor=%d, want 1", m.recentCursor)
	}

	m = send(m, wheel(4, y, -1))
	if m.recentCursor != 0 {
		t.Fatalf("wheel up: recentCursor=%d, want 0", m.recentCursor)
	}
	_ = clock
}

func TestMouseOverlaySettingsFocusesField(t *testing.T) {
	m := mouseModel(t, 20, 80, 40)
	m.cfg = &config.AppConfig{}
	m.openSettingsForm()
	frame := strings.Split(m.View(), "\n")
	y := -1
	for i, r := range frame {
		if strings.Contains(r, "Nearby window") {
			y = i
		}
	}
	m = send(m, press(3, y))
	if m.settingsFocus != setFieldNearbyWin {
		t.Fatalf("settingsFocus=%d, want %d", m.settingsFocus, setFieldNearbyWin)
	}
}

func TestMouseToggleKey(t *testing.T) {
	m := mouseModel(t, 20, 80, 24)
	nm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'M'}})
	m = nm.(model)
	if m.mouseOn || cmd == nil {
		t.Fatalf("M must turn mouse off and return a command (on=%v)", m.mouseOn)
	}
	if !strings.Contains(stripANSI(m.renderStatus()), "mouse off") {
		t.Fatal("status must show mouse off")
	}
	before := m.top
	m = send(m, wheel(5, 3, 1))
	if m.top != before {
		t.Fatal("mouse events must be ignored while mouse is off")
	}
	nm, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'M'}})
	if !nm.(model).mouseOn {
		t.Fatal("second M must turn mouse back on")
	}
}

func TestScanZones(t *testing.T) {
	frame := "ab" + zoneMark("z:1", "\x1b[1m界x\x1b[0m") + "c\n" + zoneMark("z:2", "row2")
	clean, rects := scanZones(frame)
	if strings.Contains(clean, "z") && strings.Contains(clean, "\x1b[5") {
		t.Fatalf("markers left in %q", clean)
	}
	if stripANSI(clean) != "ab界xc\nrow2" {
		t.Fatalf("clean frame %q", stripANSI(clean))
	}
	want := map[string]zoneRect{
		"z:1": {name: "z:1", y: 0, x0: 2, x1: 5},
		"z:2": {name: "z:2", y: 1, x0: 0, x1: 4},
	}
	if len(rects) != 2 {
		t.Fatalf("rects %v", rects)
	}
	for _, r := range rects {
		if want[r.name] != r {
			t.Errorf("zone %s = %+v, want %+v", r.name, r, want[r.name])
		}
	}
	if displayWidthNoANSI(zoneMark("q", "abc")) != 3 {
		t.Fatal("zone markers must have zero width")
	}
}

func TestHintLineFitsAndKeepsEssentials(t *testing.T) {
	m := mouseModel(t, 20, 80, 24)
	for _, w := range []int{30, 60, 200} {
		h := stripANSI(m.hintLine(w))
		if displayWidth(h) > w {
			t.Errorf("w=%d: hint is %d cells", w, displayWidth(h))
		}
		if !strings.Contains(h, "/ search") || !strings.Contains(h, "? help") {
			t.Errorf("w=%d: essentials missing: %q", w, h)
		}
	}
	if !strings.Contains(stripANSI(m.hintLine(200)), "M mouse") {
		t.Error("wide hint must list M mouse")
	}
}
