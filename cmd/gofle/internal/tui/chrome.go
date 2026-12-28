package tui

import (
	"GoFLE/cmd/gofle/internal/shared"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Frame chrome around the panes: tab bar, pane headers, scrollbars and the
// key hint line. Geometry comes from buildLayout (layout.go); the row to item
// mapping here is shared by the header text, the scrollbars and mouse.go.

// Palette roles (Catppuccin Mocha). Contrast on base #1e1e2e / surface0
// #313244, checked against WCAG AA (text 4.5:1, UI parts 3:1):
//
//	chromeText   #cdd6f4  11.3 / 8.7
//	chromeMeta   #a6adc8   7.4 / 5.6
//	hintLabel    #9399b2   5.8
//	thumbFocus   #89b4fa   7.8   (also the active pane / tab fill)
//	thumbIdle    #7f849c   4.4
//	track        #45475a   decoration only; the thumb carries the position
const (
	colBase     = "#1e1e2e"
	colSurface0 = "#313244"
	colSurface1 = "#45475a"
	colText     = "#cdd6f4"
	colSubtext0 = "#a6adc8"
	colOverlay2 = "#9399b2"
	colOverlay1 = "#7f849c"
	colBlue     = "#89b4fa"
)

var (
	headerBarStyle    = lipgloss.NewStyle().Background(lipgloss.Color(colSurface0))
	headerTitleStyle  = lipgloss.NewStyle().Background(lipgloss.Color(colSurface0)).Foreground(lipgloss.Color(colText)).Bold(true)
	headerActiveStyle = lipgloss.NewStyle().Background(lipgloss.Color(colBlue)).Foreground(lipgloss.Color(colBase)).Bold(true)
	headerMetaStyle   = lipgloss.NewStyle().Background(lipgloss.Color(colSurface0)).Foreground(lipgloss.Color(colSubtext0))

	tabIdleStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color(colSubtext0))
	tabActiveStyle = lipgloss.NewStyle().Background(lipgloss.Color(colBlue)).Foreground(lipgloss.Color(colBase)).Bold(true)
	tabMoreStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color(colOverlay2))

	sbTrackStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color(colSurface1))
	sbThumbStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color(colBlue))
	sbThumbIdleStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(colOverlay1))

	hintKeyStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color(colText))
	hintLabelStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(colOverlay2))
)

const (
	sbTrack = "│"
	sbThumb = "┃"
)

// ---- row mapping ----------------------------------------------------------

// logMatchOnly reports whether the log pane lists matches instead of lines
// (results-only mode outside split view). Mirrors logRows.
func (m model) logMatchOnly() bool {
	return m.onlyMatches && len(m.matches) > 0 && !m.splitView
}

// logItemAtRow maps a body row of the log pane to what it shows: a line index,
// or a match index when logMatchOnly. ok is false below the last item. The walk
// mirrors fullLogRows / matchOnlyRows row for row (wrapRows uses the same
// width budget as the renderer).
func (m model) logItemAtRow(y int) (int64, bool) {
	if y < 0 || m.idx == nil {
		return 0, false
	}

	rows := 0
	if m.logMatchOnly() {
		for i := max(int(m.top), 0); i < len(m.matches); i++ {
			wr := m.wrapRows(m.matches[i])
			if y < rows+wr {
				return int64(i), true
			}
			rows += wr
		}

		return 0, false
	}

	total := m.idx.TotalLines()
	for ln := max(m.top, 0); ln < total; ln++ {
		wr := m.wrapRows(ln)
		if ln == m.top && m.wordWrap {
			wr -= min(max(m.topWrap, 0), wr-1)
		}
		if y < rows+wr {
			return ln, true
		}
		rows += wr
		if rows >= m.height {
			break
		}
	}

	return 0, false
}

// logLastVisible returns the last item (line, or match in logMatchOnly) with
// at least one row on screen.
func (m model) logLastVisible() int64 {
	last := m.top
	rows := 0
	n := m.idx.TotalLines()
	if m.logMatchOnly() {
		n = int64(len(m.matches))
	}

	for it := max(m.top, 0); it < n && rows < m.height; it++ {
		ln := it
		if m.logMatchOnly() {
			ln = m.matches[it]
		}
		wr := m.wrapRows(ln)
		if it == m.top && m.wordWrap && !m.logMatchOnly() {
			wr -= min(max(m.topWrap, 0), wr-1)
		}
		rows += wr
		last = it
	}

	return last
}

// resRowCount is how many rows result i takes in the results pane.
func (m model) resRowCount(i int, avail int) int {
	if !m.wordWrap {
		return 1
	}
	content, err := m.idx.GetLine(m.matches[i])
	if err != nil {
		return 1
	}

	return max(1, len(wrapSegmentsOpts(content, avail, nil, true, 0)))
}

// resIndexAtRow maps a body row of the results pane (split view) to a match
// index. Mirrors resultRows.
func (m model) resIndexAtRow(y int) (int, bool) {
	if y < 0 || len(m.matches) == 0 {
		return 0, false
	}
	avail := max(m.resultsPaneWidth()-shared.MaxLineNumWidth(m.idx.TotalLines())-3, 1)
	rows := 0
	for i := max(m.resTop, 0); i < len(m.matches) && rows < m.height; i++ {
		wr := m.resRowCount(i, avail)
		if y < rows+wr {
			return i, true
		}
		rows += wr
	}

	return 0, false
}

// resLastVisible returns the last match index with a row in the results pane.
func (m model) resLastVisible() int {
	if len(m.matches) == 0 {
		return 0
	}
	if !m.wordWrap {
		return min(m.resTop+m.height, len(m.matches)) - 1
	}
	avail := max(m.resultsPaneWidth()-shared.MaxLineNumWidth(m.idx.TotalLines())-3, 1)
	last, rows := m.resTop, 0
	for i := max(m.resTop, 0); i < len(m.matches) && rows < m.height; i++ {
		rows += m.resRowCount(i, avail)
		last = i
	}

	return last
}

// ---- scrollbars -----------------------------------------------------------

// thumbSpan returns the thumb rows [start, end) for a track of h rows showing
// items pos..pos+visible-1 of total. ok is false when everything fits.
func thumbSpan(h int, total, visible, pos int64) (start, end int, ok bool) {
	if h <= 0 || total <= 0 || visible >= total {
		return 0, 0, false
	}
	visible = max(visible, 1)
	size := max(int(int64(h)*visible/total), 1)
	size = min(size, h)
	maxPos := total - visible
	pos = min(max(pos, 0), maxPos)
	start = int(int64(h-size) * pos / maxPos)

	return start, start + size, true
}

// scrollbarColumn renders one scrollbar cell per body row.
func scrollbarColumn(h int, total, visible, pos int64, focused bool) []string {
	track := sbTrackStyle.Render(sbTrack)
	cells := make([]string, h)
	for i := range cells {
		cells[i] = track
	}
	start, end, ok := thumbSpan(h, total, visible, pos)
	if !ok {
		return cells
	}
	thumbStyle := sbThumbIdleStyle
	if focused {
		thumbStyle = sbThumbStyle
	}
	thumb := thumbStyle.Render(sbThumb)
	for i := start; i < end; i++ {
		cells[i] = thumb
	}

	return cells
}

// logExtent returns (total, visible, pos) for the log pane scrollbar.
func (m model) logExtent(last int64) (total, visible, pos int64) {
	total = m.idx.TotalLines()
	if m.logMatchOnly() {
		total = int64(len(m.matches))
	}

	return total, last - m.top + 1, m.top
}

// ---- body -----------------------------------------------------------------

// bodyFrame is the memoized body: the rows plus what the header needs from
// the same render.
type bodyFrame struct {
	body    string
	logLast int64
	resLast int
}

// renderBody composes the panes and their scrollbars per buildLayout.
func (m model) renderBody() bodyFrame {
	l := m.buildLayout()
	f := bodyFrame{logLast: m.logLastVisible()}

	logFocused := !l.split || m.splitFocus == 0
	left := m.logRows(l.logW)
	var leftSB []string
	if l.logSB >= 0 {
		total, visible, pos := m.logExtent(f.logLast)
		leftSB = scrollbarColumn(m.height, total, visible, pos, logFocused)
	}

	var right, rightSB []string
	if l.split {
		f.resLast = m.resLastVisible()
		right = m.resultRows(l.resW)
		rightSB = scrollbarColumn(m.height, int64(len(m.matches)), int64(f.resLast-m.resTop+1),
			int64(m.resTop), m.splitFocus == 1)
	}

	var b strings.Builder
	for i := range m.height {
		if i > 0 {
			b.WriteByte('\n')
		}
		ls := ""
		if i < len(left) {
			ls = left[i]
		}
		if leftSB == nil && !l.split {
			// No scrollbar: do not pad, trailing blanks can wrap some terminals.
			b.WriteString(clipToWidth(ls, l.logW))
			continue
		}
		b.WriteString(clipPaneCell(ls, l.logW))
		if leftSB != nil {
			b.WriteString(leftSB[i])
		}
		if !l.split {
			continue
		}
		rs := ""
		if i < len(right) {
			rs = right[i]
		}
		b.WriteByte(' ')
		b.WriteString(clipPaneCell(rs, l.resW))
		b.WriteString(rightSB[i])
	}
	f.body = b.String()

	return f
}

// ---- header and tab bar ---------------------------------------------------

// paneHeader renders one header cell of exactly w cells: title on the left,
// meta on the right, both clipped to fit.
func paneHeader(w int, title, meta string, active bool) string {
	if w <= 0 {
		return ""
	}
	title = " " + title + " "
	titleStyle := headerTitleStyle
	if active {
		titleStyle = headerActiveStyle
	}
	tw := displayWidth(title)
	if tw > w {
		title = truncateDisplay(title, w)
		return titleStyle.Render(title) + headerBarStyle.Render(spaces(w-displayWidth(title)))
	}
	rest := w - tw
	meta += " "
	if displayWidth(meta)+1 > rest {
		meta = ""
	}
	gap := rest - displayWidth(meta)

	return titleStyle.Render(title) + headerBarStyle.Render(spaces(gap)) + headerMetaStyle.Render(meta)
}

// truncateDisplay cuts plain s to at most w cells.
func truncateDisplay(s string, w int) string {
	head, _ := takeDisplayWidth(s, w)
	return head
}

// headerRow renders the pane header line. Clicking a title focuses its pane
// (zones "hdr:0" / "hdr:1").
func (m model) headerRow(l layout, f bodyFrame) string {
	name := safeText(filepath.Base(m.idx.FilePath()))
	total := m.idx.TotalLines()

	logTitle := name

	var logMeta string

	switch {
	case total == 0:
		logMeta = "empty"
	case m.logMatchOnly():
		logTitle = "Results"
		logMeta = fmt.Sprintf("%d–%d of %d", m.top+1, f.logLast+1, len(m.matches))
	default:
		logMeta = fmt.Sprintf("lines %d–%d of %d", m.top+1, f.logLast+1, total)
	}

	logCellW := l.logW
	if l.logSB >= 0 {
		logCellW++
	}
	logActive := l.split && m.splitFocus == 0
	out := zoneMark("hdr:0", paneHeader(logCellW, logTitle, logMeta, logActive))
	if !l.split {
		return out
	}

	resMeta := fmt.Sprintf("%d/%d", m.matchCursor+1, len(m.matches))
	out += " " + zoneMark("hdr:1", paneHeader(l.resW+1, "Results", resMeta, m.splitFocus == 1))

	return out
}

// tabsRow renders the session tabs, keeping the active one in view. Each tab
// is the zone "tab:<i>": left click switches, middle click closes.
func (m model) tabsRow(width int) string {
	if len(m.sessions) < 2 {
		return ""
	}
	cells := make([]string, len(m.sessions))
	widths := make([]int, len(m.sessions))
	for i, s := range m.sessions {
		cells[i] = fmt.Sprintf(" %d %s ", i+1, sessionLabel(s))
		widths[i] = displayWidth(cells[i])
	}

	const moreW = 2 // "‹ " / " ›"
	start := 0
	for {
		used := 0
		if start > 0 {
			used += moreW
		}
		for i := start; i <= m.activeSession && i < len(cells); i++ {
			used += widths[i]
		}
		if used <= width || start >= m.activeSession {
			break
		}
		start++
	}

	var b strings.Builder
	used := 0
	if start > 0 {
		b.WriteString(tabMoreStyle.Render("‹ "))
		used += moreW
	}
	end := start
	for i := start; i < len(cells); i++ {
		reserve := 0
		if i < len(cells)-1 {
			reserve = moreW
		}
		if used+widths[i]+reserve > width && i > start {
			break
		}
		style := tabIdleStyle
		switch {
		case i == m.activeSession:
			style = tabActiveStyle
		case m.sessions[i] != nil && m.sessions[i].groupColor != "":
			style = lipgloss.NewStyle().Foreground(lipgloss.Color(m.sessions[i].groupColor))
		}
		b.WriteString(zoneMark(fmt.Sprintf("tab:%d", i), style.Render(cells[i])))
		used += widths[i]
		end = i + 1
	}
	if end < len(cells) {
		b.WriteString(tabMoreStyle.Render(" ›"))
	}

	return b.String()
}

// ---- hint line ------------------------------------------------------------

type hintItem struct {
	key, label string
	prio       int // lower is kept first when the line is too narrow
}

// hintLine builds the key hints for the current mode, dropping the least
// important ones until the line fits width.
func (m model) hintLine(width int) string {
	var items []hintItem
	add := func(key, label string, prio int) {
		items = append(items, hintItem{key: key, label: label, prio: prio})
	}

	switch {
	case m.searchMode || m.secondaryMode:
		add("Enter", "run", 0)
		add("Esc", "cancel", 1)
		add("Tab", "swap", 4)
		add("\\", "AND filter", 5)
		add("Alt+R", "regex", 2)
		add("Alt+I", "invert", 3)
		add("Alt+C", "case", 3)
	case m.selActive:
		if m.selByMouse {
			add("drag", "extend", 1)
		} else {
			add("↑↓", "extend", 1)
		}
		add("c", "copy", 0)
		add("Esc", "cancel", 0)
	default:
		add("/", "search", 0)
		if len(m.matches) > 0 {
			add("n/p", "match", 1)
		}
		if m.effectiveSplit() {
			add("Tab", "pane", 2)
		}
		add("\\", "AND", 7)
		add("A", "advanced", 6)
		add("g", "goto", 4)
		add("f", "follow", 3)
		add("w", "wrap", 8)
		add("m/s/r", "view", 5)
		add("v", "select", 9)
		add("o", "recent", 6)
		add("u", "top", 10)
		add("P", "presets", 10)
		add("M", "mouse", 8)
		add("?", "help", 0)
		add("q", "quit", 1)
	}

	render := func(it hintItem) string {
		return hintKeyStyle.Render(it.key) + " " + hintLabelStyle.Render(it.label)
	}
	itemW := func(it hintItem) int { return displayWidth(it.key) + 1 + displayWidth(it.label) }

	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return items[order[a]].prio < items[order[b]].prio })

	keep := make([]bool, len(items))
	used := 0
	for _, i := range order {
		w := itemW(items[i])
		if used > 0 {
			w += 2
		}
		if used+w > width {
			continue
		}
		keep[i] = true
		used += w
	}

	parts := make([]string, 0, len(items))
	for i, it := range items {
		if keep[i] {
			parts = append(parts, render(it))
		}
	}

	return strings.Join(parts, "  ")
}
