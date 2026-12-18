package tui

import (
	"GoFLE/cmd/gofle/internal/shared"
	"strconv"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Mouse support for the viewer.
//
// Main view: the wheel scrolls the pane under the pointer; a click on a log
// row focuses the log, a drag selects lines (with auto-scroll at the pane
// edges) and a double-click selects one line; a click on a result moves the
// match cursor and scrolls the log to it, a double-click also focuses the
// log; the scrollbars jump and drag; header titles focus their pane; tabs
// switch on left click and close on middle click.
//
// Overlays: the wheel moves the list cursor, a click picks an item or form
// field, a double-click opens the item (same as Enter).
//
// Key M turns mouse capture off and on (persisted as cli_mouse): while it is
// on, most terminals need Shift held for their own text selection.

const (
	wheelStep     = 3
	doubleClickIn = 400 * time.Millisecond
)

// nowFunc is the clock for double-click detection (tests replace it).
var nowFunc = time.Now

type dragKind int

const (
	dragNone dragKind = iota
	dragSelect
	dragLogBar
	dragResBar
)

// mouseDrag is the state of the press that is in progress.
type mouseDrag struct {
	kind   dragKind
	anchor int64 // dragSelect: item under the press
	moved  bool
}

// clickRecord is the last left press, for double-click detection.
type clickRecord struct {
	target string
	at     time.Time
}

// isDouble records a left press on target and reports whether it completes
// a double-click.
func (m *model) isDouble(target string) bool {
	now := nowFunc()
	double := m.lastClick.target == target && now.Sub(m.lastClick.at) <= doubleClickIn
	if double {
		m.lastClick = clickRecord{}
	} else {
		m.lastClick = clickRecord{target: target, at: now}
	}

	return double
}

// mouseCmd returns the command that applies the current capture state.
func (m model) mouseCmd() tea.Cmd {
	if m.mouseOn {
		return tea.EnableMouseCellMotion
	}

	return tea.DisableMouse
}

// toggleMouse flips mouse capture and saves the choice.
func (m *model) toggleMouse() tea.Cmd {
	m.mouseOn = !m.mouseOn
	m.drag = mouseDrag{}
	if m.mouseOn {
		m.status = "mouse on (Shift+drag selects terminal text)"
	} else {
		m.status = "mouse off (terminal selection works without Shift)"
	}
	if m.cfg != nil {
		m.cfg.CLIMouse = m.mouseOn
		if err := m.cfg.Save(); err != nil {
			m.status = "mouse setting not saved: " + err.Error()
		}
	}

	return m.mouseCmd()
}

func isWheel(msg tea.MouseMsg) (dir int, ok bool) {
	switch msg.Button { //nolint:exhaustive // only vertical wheel buttons scroll
	case tea.MouseButtonWheelUp:
		return -1, true
	case tea.MouseButtonWheelDown:
		return 1, true
	}

	return 0, false
}

func isLeftPress(msg tea.MouseMsg) bool {
	return msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft
}

// handleMouse routes a mouse event to the overlay or the main view.
func (m *model) handleMouse(msg tea.MouseMsg) tea.Cmd {
	if !m.mouseOn {
		return nil
	}
	if msg.Action == tea.MouseActionRelease {
		m.endDrag()
		return nil
	}
	if _, ok := m.overlayView(); ok {
		return m.overlayMouse(msg)
	}
	if m.searchMode || m.secondaryMode || m.gotoMode || m.exportMode || m.exportConfirm {
		// A prompt owns the keyboard; only let the wheel move the log.
		if dir, ok := isWheel(msg); ok {
			m.wheelLog(dir)
		}
		return nil
	}

	return m.mainMouse(msg)
}

// endDrag finishes the press in progress.
func (m *model) endDrag() {
	m.drag = mouseDrag{}
}

// ---- main view --------------------------------------------------------------

type paneArea int

const (
	areaNone paneArea = iota
	areaLog
	areaLogBar
	areaRes
	areaResBar
)

// areaAt classifies a body column.
func (l layout) areaAt(x int) paneArea {
	switch {
	case x >= 0 && x < l.logW:
		return areaLog
	case l.logSB >= 0 && x == l.logSB:
		return areaLogBar
	case l.split && x >= l.resX && x < l.resX+l.resW:
		return areaRes
	case l.split && x == l.resSB:
		return areaResBar
	}

	return areaNone
}

func (m *model) mainMouse(msg tea.MouseMsg) tea.Cmd {
	l := m.buildLayout()
	by := msg.Y - l.bodyY

	// A drag keeps its target even when the pointer leaves it.
	if msg.Action == tea.MouseActionMotion {
		if msg.Button == tea.MouseButtonLeft {
			m.dragTo(l, by)
		}
		return nil
	}

	if dir, ok := isWheel(msg); ok {
		if l.areaAt(msg.X) == areaRes || l.areaAt(msg.X) == areaResBar {
			m.wheelResults(dir)
		} else {
			m.wheelLog(dir)
		}
		return nil
	}

	if msg.Action != tea.MouseActionPress {
		return nil
	}

	// Tabs (tab bar, or the status line on compact terminals) and pane
	// headers use the zones of the frame on screen; body rows have none.
	if _, ok := zoneAt(msg.X, msg.Y); ok {
		return m.chromeClick(msg)
	}
	if by >= l.bodyH {
		return nil
	}
	if msg.Button != tea.MouseButtonLeft {
		return nil
	}

	switch l.areaAt(msg.X) {
	case areaLog:
		m.pressLog(by)
	case areaLogBar:
		m.drag = mouseDrag{kind: dragLogBar}
		m.jumpLogBar(by)
	case areaRes:
		m.pressResult(by)
	case areaResBar:
		m.drag = mouseDrag{kind: dragResBar}
		m.splitFocus = 1
		m.jumpResBar(by)
	case areaNone:
	}

	return nil
}

// chromeClick handles presses on the tab bar and the pane headers.
func (m *model) chromeClick(msg tea.MouseMsg) tea.Cmd {
	zone, ok := zoneAt(msg.X, msg.Y)
	if !ok {
		return nil
	}
	if i, ok := zoneIndex(zone, "tab"); ok && i >= 0 && i < len(m.sessions) {
		switch msg.Button { //nolint:exhaustive // left switches, middle closes
		case tea.MouseButtonLeft:
			if i != m.activeSession {
				m.switchToSession(i)
			}
		case tea.MouseButtonMiddle:
			if i != m.activeSession {
				m.switchToSession(i)
			}
			return m.closeActiveSession()
		}
		return nil
	}
	if i, ok := zoneIndex(zone, "hdr"); ok && msg.Button == tea.MouseButtonLeft && m.effectiveSplit() {
		m.splitFocus = i
	}

	return nil
}

// wheelLog scrolls the log pane like the arrow keys; scrolling up pauses
// follow, which would otherwise pull the view back to the end.
func (m *model) wheelLog(dir int) {
	if dir < 0 {
		m.pauseFollow()
	}
	for range wheelStep {
		if dir < 0 {
			m.scrollUp()
		} else {
			m.scrollDown()
		}
	}
	m.clampViewport()
	if m.splitView {
		m.syncMatchToView()
	}
}

// wheelResults scrolls the results list without moving the match cursor.
func (m *model) wheelResults(dir int) {
	if len(m.matches) == 0 {
		return
	}
	m.resTop = min(max(m.resTop+dir*wheelStep, 0), m.resTopMax())
}

// resTopMax is the largest resTop that still fills the results pane.
func (m model) resTopMax() int {
	n := len(m.matches)
	if n == 0 {
		return 0
	}
	if !m.wordWrap {
		return max(0, n-m.height)
	}
	avail := max(m.resultsPaneWidth()-shared.MaxLineNumWidth(m.idx.TotalLines())-3, 1)
	rows := 0
	for i := n - 1; i >= 0; i-- {
		rows += m.resRowCount(i, avail)
		if rows >= m.height {
			return i
		}
	}

	return 0
}

// pressLog handles a left press on a log row.
func (m *model) pressLog(by int) {
	m.splitFocus = 0
	item, ok := m.logItemAtRow(by)
	if !ok {
		m.selActive = false
		m.lastClick = clickRecord{}
		return
	}
	if m.logMatchOnly() {
		m.matchCursor = int(item)
	}

	if m.isDouble("log:" + strconv.FormatInt(item, 10)) {
		m.selActive = true
		m.selByMouse = true
		m.selAnchor = item
		m.selHead = item
		m.drag = mouseDrag{}
		return
	}

	m.selActive = false
	m.drag = mouseDrag{kind: dragSelect, anchor: item}
}

// pressResult handles a left press on a results row (split view).
func (m *model) pressResult(by int) {
	m.splitFocus = 1
	i, ok := m.resIndexAtRow(by)
	if !ok {
		return
	}
	m.pauseFollow()
	m.matchCursor = i
	if m.isDouble("res:" + strconv.Itoa(i)) {
		// Same as Enter: the match goes to the top of the log, log focused.
		m.splitFocus = 0
		if !m.onlyMatches {
			m.top = m.matches[i]
			m.topWrap = 0
			m.clampViewport()
		}
		return
	}
	m.keepMatchVisible()
	m.ensureResVisible()
}

// dragTo continues the press in progress at body row by.
func (m *model) dragTo(l layout, by int) {
	switch m.drag.kind {
	case dragSelect:
		// Past the pane edge the log scrolls, one row per motion event.
		row := by
		if by < 0 {
			m.scrollUp()
			m.clampViewport()
			row = 0
		} else if by >= l.bodyH {
			m.scrollDown()
			m.clampViewport()
			row = l.bodyH - 1
		}
		item, ok := m.logItemAtRow(row)
		if !ok {
			item = m.logLastVisible()
		}
		if !m.drag.moved && item == m.drag.anchor {
			return
		}
		if !m.drag.moved {
			// A drag is not the first half of a double-click.
			m.lastClick = clickRecord{}
		}
		m.drag.moved = true
		m.selActive = true
		m.selByMouse = true
		m.selAnchor = m.drag.anchor
		m.selHead = item
	case dragLogBar:
		m.jumpLogBar(by)
	case dragResBar:
		m.jumpResBar(by)
	case dragNone:
	}
}

// barFraction maps a body row to a 0..1 position on a scrollbar.
func barFraction(by, h int) float64 {
	if h <= 1 {
		return 0
	}

	return float64(min(max(by, 0), h-1)) / float64(h-1)
}

// jumpLogBar scrolls the log so the scrollbar thumb is at body row by.
func (m *model) jumpLogBar(by int) {
	m.splitFocus = 0
	m.pauseFollow()
	total, visible, _ := m.logExtent(m.logLastVisible())
	maxPos := max(total-visible, 0)
	m.top = int64(barFraction(by, m.height)*float64(maxPos) + 0.5)
	m.topWrap = 0
	m.clampViewport()
	if m.splitView {
		m.syncMatchToView()
	}
}

// jumpResBar scrolls the results list to the scrollbar position by.
func (m *model) jumpResBar(by int) {
	if len(m.matches) == 0 {
		return
	}
	m.resTop = int(barFraction(by, m.height)*float64(m.resTopMax()) + 0.5)
}

// ---- overlays ---------------------------------------------------------------

// overlayMouse handles the wheel and clicks while an overlay owns the screen.
func (m *model) overlayMouse(msg tea.MouseMsg) tea.Cmd {
	if msg.Action == tea.MouseActionMotion {
		return nil
	}
	if dir, ok := isWheel(msg); ok {
		if m.overlayHasList() {
			key := tea.KeyMsg{Type: tea.KeyDown}
			if dir < 0 {
				key = tea.KeyMsg{Type: tea.KeyUp}
			}
			return m.sendKey(key)
		}
		return nil
	}
	if !isLeftPress(msg) {
		return nil
	}
	zone, ok := zoneAt(msg.X, msg.Y)
	if !ok {
		return nil
	}
	enter := tea.KeyMsg{Type: tea.KeyEnter}

	pick := func(prefix string, set func(int) bool) tea.Cmd {
		i, ok := zoneIndex(zone, prefix)
		if !ok || !set(i) {
			return nil
		}
		if m.isDouble(zone) {
			return m.sendKey(enter)
		}
		return nil
	}

	switch {
	case m.recentMode:
		return pick("rc", func(i int) bool {
			if i < 0 || i >= len(m.recentList) {
				return false
			}
			m.recentCursor = i
			m.ensureRecentVisible()
			return true
		})
	case m.topMode:
		return pick("tu", func(i int) bool {
			if i < 0 || i >= len(m.topEntries) {
				return false
			}
			m.topCursor = i
			return true
		})
	case m.presetMode && !m.presetSaveMode:
		return pick("pr", func(i int) bool {
			if i < 0 || i >= len(m.presetList) {
				return false
			}
			m.presetCursor = i
			return true
		})
	case m.remoteBrowseMode && m.remoteHostPrompt == nil && !m.remoteLoading && !m.remoteOpening:
		return pick("rb", func(i int) bool {
			if i < 0 || i >= len(m.remoteEntries) {
				return false
			}
			m.remoteCursor = i
			m.ensureRemoteVisible()
			return true
		})
	case m.settingsMode:
		if i, ok := zoneIndex(zone, "sf"); ok && i >= 0 && i < len(m.settingsForm) {
			m.settingsForm[m.settingsFocus].Blur()
			m.settingsFocus = i
			return m.settingsForm[i].Focus()
		}
	case m.advMode:
		if i, ok := zoneIndex(zone, "af"); ok && i >= 0 && i < len(m.advForm) {
			m.advForm[m.advFocus].Blur()
			m.advFocus = i
			return m.advForm[i].Focus()
		}
	case m.remoteMode && m.remoteHostPrompt == nil:
		if i, ok := zoneIndex(zone, "rf"); ok && i >= 0 && i < len(m.remoteForm) && m.remoteFieldFocusable(i) {
			m.remoteForm[m.remoteFormFocus].Blur()
			m.remoteFormFocus = i
			return m.remoteForm[i].Focus()
		}
	}

	return nil
}

// overlayHasList reports whether the open overlay is a list the wheel moves.
func (m model) overlayHasList() bool {
	return m.recentMode || m.topMode || (m.presetMode && !m.presetSaveMode) ||
		(m.remoteBrowseMode && m.remoteHostPrompt == nil)
}

// sendKey feeds a synthetic key to the key router, so a mouse action does
// exactly what its key does.
func (m *model) sendKey(k tea.KeyMsg) tea.Cmd {
	next, cmd := m.handleKey(k)
	if mm, ok := next.(model); ok {
		*m = mm
	}

	return cmd
}
