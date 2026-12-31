package tui

import (
	"GoFLE/cmd/gofle/internal/shared"
	"GoFLE/pkg/config"
	"GoFLE/pkg/indexer"
	"GoFLE/pkg/remote"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

// isMatchLine reports whether idx is one of the (sorted) matched line indices,
// using a binary search so the lookup stays cheap even with millions of matches.
func isMatchLine(matches []int64, idx int64) bool {
	i := sort.Search(len(matches), func(i int) bool { return matches[i] >= idx })
	return i < len(matches) && matches[i] == idx
}

// bodyKey captures every field that affects the rendered visible body, so the
// body can be memoized and only recomputed when one of them changes (MED).
type bodyKey struct {
	top         int64
	topWrap     int
	height      int
	width       int
	onlyMatches bool
	splitView   bool
	selActive   bool
	selLo       int64
	selHi       int64
	matchCursor int
	resTop      int
	splitFocus  int
	totalLines  int64
	fileSize    int64 // the last line can grow
	matchCount  int
	firstMatch  int64
	lastMatch   int64
	// wordWrap and hOffset change how every row is produced
	// (wrapSegmentsOpts) but used to be missing here: toggling wrap or
	// scrolling horizontally left all key fields identical, so bodyView()
	// re-served the body rendered under the previous mode (T1).
	wordWrap bool
	hOffset  int
	// The file and its generation (rotation keeps the line count): without
	// them a session switch to a file with the same line count and position
	// re-served the previous file's body.
	idx *indexer.FileIndexer
	gen uint64
	// Highlight inputs (paintSearchTerms): a new query with the same match
	// set changes the painted rows.
	hl string
}

// viewBodyCache memoizes the expensive visible-body render (MED). It is a
// single package-scoped entry because the TUI runs as one tea.Program per
// process and View() is invoked single-threaded; the lock guards it for safety
// against any concurrent callers. The body is a pure function of bodyKey, so
// caching across models with identical keys is correct.
var (
	viewBodyMu  sync.Mutex
	viewBodyKey bodyKey
	viewBody    bodyFrame
	viewBodySet bool
)

// bodyKey computes the memo key for the current viewer state.
func (m model) bodyKey() bodyKey {
	k := bodyKey{
		top:         m.top,
		topWrap:     m.topWrap,
		height:      m.height,
		width:       m.width,
		onlyMatches: m.onlyMatches,
		splitView:   m.splitView,
		matchCursor: m.matchCursor,
		resTop:      m.resTop,
		splitFocus:  m.splitFocus,
		totalLines:  m.idx.TotalLines(),
		fileSize:    m.idx.FileSize(),
		matchCount:  len(m.matches),
		wordWrap:    m.wordWrap,
		hOffset:     m.hOffset,
		idx:         m.idx,
		gen:         m.idx.Generation(),
		hl:          m.highlightKey(),
	}
	if m.selActive {
		k.selActive = true

		lo, hi, _ := m.selectionBounds()
		k.selLo = lo
		k.selHi = hi
	}

	if len(m.matches) > 0 {
		k.firstMatch = m.matches[0]
		k.lastMatch = m.matches[len(m.matches)-1]
	}

	return k
}

// spaceCache backs spaces(n): returning a shared substring avoids allocating a
// fresh padding string for every rendered gutter (MED render-alloc reduction).
var spaceCache = "                                "

// spaces returns a string of n spaces without allocating when n is within the
// cache; the cache doubles on demand.
func spaces(n int) string {
	if n <= 0 {
		return ""
	}

	for len(spaceCache) < n {
		spaceCache += spaceCache
	}

	return spaceCache[:n]
}

// View implements tea.Model: tab bar, pane header, body and footer composed
// from a single layout plan so nothing fights the body for rows. Zone
// markers (zones.go) are removed here and their cells kept for the mouse.
func (m model) View() string {
	frame, rects := scanZones(m.frame())
	setFrameZones(rects)

	return frame
}

// frame renders the screen with zone markers still in place.
func (m model) frame() string {
	if overlay, ok := m.overlayView(); ok {
		return overlay
	}

	l := m.buildLayout()
	f := m.bodyView()

	var b strings.Builder
	if l.tabsRows > 0 {
		b.WriteString(m.tabsRow(l.termW - 1))
		b.WriteByte('\n')
	}
	if l.headerRows > 0 {
		b.WriteString(m.headerRow(l, f))
		b.WriteByte('\n')
	}
	b.WriteString(f.body)
	b.WriteByte('\n')

	if l.showPrompt {
		if prompt := m.promptView(); prompt != "" {
			b.WriteString(prompt + "\n")
		}
	}

	if l.showStatus {
		b.WriteString(clipToWidth(m.renderStatus(), l.termW-1))
	}

	// Optional message rows (same count as layout.msgRows).
	if m.onlyMatches && len(m.matches) == 0 {
		b.WriteString("\n" + infoStyle.Render(tr(m, "no_matches_hint")))
	}
	if m.err != nil {
		b.WriteString("\n" + errorStyle.Render(tr(m, "error_prefix")+safeText(m.err.Error())))
	}
	if m.status != "" {
		b.WriteString("\n" + infoStyle.Render(safeText(m.status)))
	}

	if l.showHint {
		b.WriteString("\n" + m.hintLine(l.termW-1))
	}

	return b.String()
}

// overlayView renders the modal overlay that currently owns the screen, if any.
// ok is false when the normal log view should be rendered instead.
func (m model) overlayView() (view string, ok bool) {
	switch {
	case m.help:
		return m.helpView(), true
	case m.advMode:
		return m.advancedFormView(), true
	case m.settingsMode:
		return m.settingsFormView(), true
	case m.groupMode:
		return m.groupEditorView(), true
	case m.topMode:
		return m.topUniqueView(), true
	case m.presetMode:
		return m.presetView(), true
	case m.recentMode:
		return m.recentView(), true
	case m.remoteMode:
		return m.remoteFormView(), true
	case m.remoteBrowseMode:
		return m.remoteBrowseView(), true
	}

	return "", false
}

// bodyView renders the visible body, which is the expensive part of a frame, and
// reuses the memoized copy when no field affecting it has changed (MED viewport
// memoization). The cache is package-scoped: the TUI runs as a single tea.Program
// per process and View() is invoked single-threaded (UI goroutine / sequentially
// in tests), so a single global entry is correct and avoids relying on model-field
// persistence that a value-receiver View() cannot provide.
func (m model) bodyView() bodyFrame {
	k := m.bodyKey()

	viewBodyMu.Lock()

	if viewBodySet && viewBodyKey == k {
		cached := viewBody

		viewBodyMu.Unlock()

		return cached
	}

	viewBodyMu.Unlock()

	f := m.renderBody()

	viewBodyMu.Lock()

	viewBody = f
	viewBodyKey = k
	viewBodySet = true

	viewBodyMu.Unlock()

	return f
}

// promptView renders the prompt line (search / AND filter / goto / export /
// export confirmation) that sits between the body and the status bar. It is
// empty when no prompt is focused.
func (m model) promptView() string {
	switch {
	case m.searchMode, m.secondaryMode:
		return searchStyle.Render("Search "+m.searchFlagString()+": ") + m.searchInput.View() +
			"\n" + m.andFilterLine()
	case m.gotoMode:
		return gotoStyle.Render("Go to line: ") + m.gotoInput.View()
	case m.exportMode:
		return exportStyle.Render("Export to: ") + m.exportInput.View()
	case m.exportConfirm:
		return confirmStyle.Render("Directory does not exist. Create it? (y/N) -> " + m.exportTarget)
	}

	return ""
}

// renderStatus builds the status line. It lists only what is switched on
// (follow, wrap, search, selection, filters), so an idle viewer shows just
// the file path. Position lives in the pane headers; on compact terminals,
// which have no headers, the status line carries the file name and match
// position instead, plus the tabs when there are several.
func (m model) renderStatus() string {
	val := func(s string) string { return statusValueStyle.Render(s) }
	sep := statusSepStyle.Render("  ")
	l := m.buildLayout()

	var parts []string
	if l.compact {
		if bar := m.tabsBar(); bar != "" {
			parts = append(parts, bar)
		}
		parts = append(parts, statusFileStyle.Render(filepath.Base(m.idx.FilePath())))
	}

	if m.tailOn {
		parts = append(parts, statusOnStyle.Render("follow"))
	}
	if m.searching {
		parts = append(parts, infoStyle.Render("searching…"))
	}
	if m.query != "" || m.secondaryQuery != "" || len(m.matches) > 0 {
		q := m.query
		if m.secondaryQuery != "" {
			q += " & " + m.secondaryQuery
		}
		s := ""
		if q != "" {
			s = statusStyle.Render(truncate(q, 32)) + " "
		}
		if len(m.matches) > 0 {
			s += val(fmt.Sprintf("%d/%d", m.matchCursor+1, len(m.matches)))
		} else if !m.searching {
			s += dimStyle.Render("no matches")
		}
		parts = append(parts, s)
	}
	if m.onlyMatches && !m.effectiveSplit() && len(m.matches) > 0 {
		parts = append(parts, statusStyle.Render(tr(m, "status_results")))
	}
	if m.wordWrap {
		parts = append(parts, statusStyle.Render("wrap"))
	} else if m.hOffset > 0 {
		parts = append(parts, statusStyle.Render("col ")+val(strconv.Itoa(m.hOffset+1)))
	}
	if m.selActive {
		lo, hi, _ := m.selectionBounds()
		parts = append(parts, "sel "+val(fmt.Sprintf("%d–%d (%d)", lo+1, hi+1, hi-lo+1)))
	}
	if sum := m.advancedSummary(); sum != "" {
		parts = append(parts, infoStyle.Render(sum))
	}
	if !m.mouseOn {
		parts = append(parts, dimStyle.Render("mouse off"))
	}

	if len(parts) == 0 {
		return dimStyle.Render(m.idx.FilePath())
	}

	return strings.Join(parts, sep)
}

// recentView renders the recent-files picker overlay.
// renderRecentList renders a windowed slice of recent-entries (shared by the
// in-viewer picker and the standalone `gofle recent` picker). The entry at
// `cursor` is highlighted. top is the first visible index; maxItems is the
// number of entries to show (0 = all remaining).
func renderRecentList(items []config.RecentFileItem, cursor, top, maxItems int) string {
	if len(items) == 0 {
		return dimStyle.Render("  No recent files.")
	}

	if top < 0 {
		top = 0
	}
	if top >= len(items) {
		top = max(0, len(items)-1)
	}
	end := len(items)
	if maxItems > 0 {
		end = min(top+maxItems, len(items))
	}

	var b strings.Builder
	if top > 0 {
		b.WriteString(dimStyle.Render(fmt.Sprintf("  … %d more above", top)) + "\n")
	}

	for i := top; i < end; i++ {
		it := items[i]
		label := it.Path
		if it.IsSSH && it.SSH != nil {
			// No username/credentials in the listing — connection details stay
			// in the encrypted summary and are resolved at open time.
			label = remote.HostPort(it.SSH.Host, it.SSH.Port) + it.SSH.RemoteFilePath
		}
		label = safeText(label)

		kind := "local"
		if it.IsSSH {
			kind = "ssh"
			if it.SSH != nil && it.SSH.Protocol == "ftp" {
				kind = "ftp"
			}
		}

		var line string
		if i == cursor {
			line = "> " + matchStyle.Render(fmt.Sprintf("%d. %s", i+1, label))
		} else {
			line = "  " + fmt.Sprintf("%d. %s", i+1, label)
		}

		zone := "rc:" + strconv.Itoa(i)
		b.WriteString(zoneMark(zone, line) + "\n")
		// Metadata stays muted so the path remains the primary visual focus.
		b.WriteString(zoneMark(zone, dimStyle.Render(fmt.Sprintf("      [%s]  last: %s  ·  size: %s",
			kind, it.LastOpened, shared.HumanSize(it.FileSize)))) + "\n")
	}

	if end < len(items) {
		b.WriteString(dimStyle.Render(fmt.Sprintf("  … %d more below", len(items)-end)) + "\n")
	}

	return b.String()
}

func (m model) recentView() string {
	var b strings.Builder
	b.WriteString(headerStyle.Render("Open recent") + "\n\n")
	slots := m.recentVisibleSlots()
	b.WriteString(renderRecentList(m.recentList, m.recentCursor, m.recentTop, slots))
	b.WriteString("\n" + hintStyle.Render("↑↓/jk move  ·  enter open  ·  t new tab  ·  b browse server  ·  esc cancel"))

	return b.String()
}

// remoteFormLabels label the connect-form fields in the order of m.remoteForm.
var remoteFormLabels = []string{"Protocol", "Host", "Port", "User", "Auth", "Password", "Key path", "Remote path"}

// remoteFormView renders the protocol-agnostic remote connect form. The remote
// file path is optional — submitting with it empty opens the remote directory
// browser. The key-path field is hidden for ftp and for ssh password auth; the
// password field is hidden for ssh key auth.
func (m model) remoteFormView() string {
	var b strings.Builder
	b.WriteString(headerStyle.Render("Connect to remote") + "\n\n")

	for i, f := range m.remoteForm {
		cursor := "  "
		if i == m.remoteFormFocus {
			cursor = "> "
		}

		label := fmt.Sprintf("%-12s %s", remoteFormLabels[i]+":", f.View())
		if !m.remoteFieldFocusable(i) {
			// Non-applicable field (e.g. key path for ftp): show dimmed so the
			// user understands why Tab skips it.
			label = dimStyle.Render(fmt.Sprintf("%-12s (n/a for this protocol/auth)", remoteFormLabels[i]+":"))
		} else if i == m.remoteFormFocus {
			label = matchStyle.Render(label)
		}

		b.WriteString(zoneMark("rf:"+strconv.Itoa(i), cursor+label) + "\n")
	}

	b.WriteString("\n" + hintStyle.Render("Tab next field  ·  Enter on last field opens file  ·  empty path → browse  ·  Esc cancel"))

	if m.remoteBrowseErr != "" {
		b.WriteString("\n" + errorStyle.Render(safeText(m.remoteBrowseErr)))
	}

	b.WriteString(m.trustPromptView())

	return b.String()
}

// remoteBrowseView renders the remote directory listing overlay.
func (m model) remoteBrowseView() string {
	var b strings.Builder
	b.WriteString(headerStyle.Render("Remote directory") + "\n")
	pathLabel := m.remoteCurrentPath
	if pathLabel == "" {
		pathLabel = "~"
	}
	b.WriteString(dimStyle.Render("path: "+pathLabel) + "\n\n")

	switch {
	case m.remoteLoading:
		b.WriteString(infoStyle.Render("  listing…") + "\n")
	case len(m.remoteEntries) == 0 && m.remoteBrowseErr == "":
		b.WriteString(dimStyle.Render("  (empty directory)") + "\n")
	default:
		slots := m.remoteVisibleSlots()
		top := max(m.remoteTop, 0)
		end := min(top+slots, len(m.remoteEntries))
		if top > 0 {
			b.WriteString(dimStyle.Render(fmt.Sprintf("  … %d more above", top)) + "\n")
		}
		for i := top; i < end; i++ {
			e := m.remoteEntries[i]
			icon := "·"
			suffix := ""
			switch e.Kind {
			case entryKindDir:
				icon = "▸"
				suffix = "/"
			case entryKindSymlink:
				icon = "→"
			}

			// Names come from the remote server: never trust them with the terminal.
			line := fmt.Sprintf("%s %s%s", icon, safeText(e.Name), suffix)
			if i == m.remoteCursor {
				line = "> " + matchStyle.Render(line)
			} else {
				line = "  " + line
			}
			b.WriteString(zoneMark("rb:"+strconv.Itoa(i), line) + "\n")
		}
		if end < len(m.remoteEntries) {
			b.WriteString(dimStyle.Render(fmt.Sprintf("  … %d more below", len(m.remoteEntries)-end)) + "\n")
		}
	}

	if m.remoteBrowseErr != "" {
		b.WriteString("\n" + errorStyle.Render(safeText(m.remoteBrowseErr)))
	}

	b.WriteString(m.trustPromptView())

	b.WriteString("\n" + hintStyle.Render("↑↓/jk move  ·  Enter open / enter dir  ·  Backspace/u parent (above home OK)  ·  Esc form"))

	return b.String()
}

// renderLogLines renders the log body into a single string using the given pane
// width. In split view it always shows the full log (matches live in the right
// pane); outside split view it honors the results-only (onlyMatches) filter.
//
// Every row is hard-clipped to `width` cells so a single over-wide line cannot
// soft-wrap in the terminal and push the next row's gutter out of column
// (visible as a jagged "|" gutter strip).
func (m model) renderLogLines(width int) string {
	rows := m.logRows(width)
	for len(rows) < m.height {
		rows = append(rows, "")
	}
	if len(rows) > m.height && m.height > 0 {
		rows = rows[:m.height]
	}
	return joinRows(rows)
}

// clipToWidth truncates s to at most width display cells without padding.
func clipToWidth(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if displayWidthNoANSI(s) <= width {
		return s
	}
	return forceFitWidth(s, width)
}

// logRows is the row-producing core behind renderLogLines: it returns the body
// as one string per terminal row, without the newlines that join them.
//
// The split view consumes these rows directly (M2). Rendering the pane into a
// single string and then splitting it back apart meant every visible row was
// copied into the pane buffer, the whole buffer copied out by Builder.String,
// and then scanned and re-sliced by strings.Split — a full extra copy of both
// panes on every keystroke, purely to undo the join that had just been done.
func (m model) logRows(width int) []string {
	gutterW := shared.MaxLineNumWidth(m.idx.TotalLines())

	lo, hi, selOK := m.selectionBounds()

	// gutter occupies gutterW digits + " | " (3 cells). Content budget is the rest.
	avail := max(width-gutterW-3, 1)
	layout := rowLayout{
		gutterW: gutterW,
		avail:   avail,
		selLo:   lo,
		selHi:   hi,
		selOK:   selOK,
	}

	// Pad/truncate to m.height so logRows matches renderLogLines row-for-row
	// (invariant M2: the split view consumes logRows directly, while renderLogLines
	// joins and pads the same rows). Both must agree on the exact row count.
	var rows []string
	if m.onlyMatches && len(m.matches) > 0 && !m.splitView {
		rows = m.matchOnlyRows(layout)
	} else {
		rows = m.fullLogRows(layout)
	}

	// Clip to the pane width, then pad/truncate to m.height. The caller
	// passes the pane content width from buildLayout, which already keeps
	// the last terminal column free, so the wrap budget (width-gutter-3)
	// fits exactly and no wrapped character is cut off.
	for i, r := range rows {
		if j := strings.IndexByte(r, '\n'); j >= 0 {
			r = r[:j]
		}
		rows[i] = clipToWidth(r, width)
	}
	for len(rows) < m.height {
		rows = append(rows, "")
	}
	if len(rows) > m.height && m.height > 0 {
		rows = rows[:m.height]
	}
	return rows
}

// rowLayout carries the per-render geometry and selection bounds shared by the
// two row producers behind logRows.
type rowLayout struct {
	gutterW int
	avail   int
	selLo   int64
	selHi   int64
	selOK   bool
}

// matchOnlyRows renders the results-only filter view: only matched lines, using
// the match index as the logical row position (m.top is a match index). Each
// match is hard-wrapped to the pane width.
func (m model) matchOnlyRows(layout rowLayout) []string {
	// rows is both the output and the row budget: len(rows) is how many terminal
	// rows have been emitted, which is what m.height bounds. Deriving the count
	// from the accumulated buffer (countNewlines(b.String())) instead copied and
	// rescanned everything written so far once per row, making the render
	// O(rows²).
	rows := make([]string, 0, m.height)

	var segs []string // reused scratch for wrapSegments across every row

	for i := int(m.top); i < len(m.matches) && len(rows) < m.height; i++ {
		if i < 0 {
			continue
		}

		ln := m.matches[i]

		content, e := m.idx.GetLine(ln)
		if e != nil {
			content = fmt.Sprintf("<error reading line %d>", ln)
		}

		for si, seg := range wrapSegmentsOpts(content, layout.avail, segs, m.wordWrap, m.hOffset) {
			if len(rows) >= m.height {
				break
			}
			if si > 0 && seg == "" {
				continue
			}

			var line string
			switch {
			case layout.selOK && int64(i) >= layout.selLo && int64(i) <= layout.selHi:
				line = m.wrapLineStyled(layout.gutterW, ln, seg, si == 0, selectionStyle)
			case i == m.matchCursor:
				line = m.wrapLineStyled(layout.gutterW, ln, seg, si == 0, matchCursorStyle)
			default:
				// Multi-term highlight (primary / AND / nearby / exclude).
				line = m.wrapLineMatch(layout.gutterW, ln, seg, si == 0)
			}
			rows = appendRow(rows, line)
		}
	}

	return rows
}

// fullLogRows renders the full log (normal view and the left pane of split
// view). With wordWrap, one logical line may span multiple screen rows and
// topWrap selects which visual row of m.top is first. Without wrap, hOffset
// scrolls horizontally and each logical line is one screen row.
func (m model) fullLogRows(layout rowLayout) []string {
	rows := make([]string, 0, m.height)
	var segs []string
	for ln := m.top; ln < m.idx.TotalLines() && len(rows) < m.height; ln++ {
		content, e := m.idx.GetLine(ln)
		if e != nil {
			content = fmt.Sprintf("<error reading line %d>", ln)
		}

		segList := wrapSegmentsOpts(content, layout.avail, segs, m.wordWrap, m.hOffset)
		startSeg := 0
		if m.wordWrap && ln == m.top {
			startSeg = m.topWrap
			if startSeg >= len(segList) {
				startSeg = max(0, len(segList)-1)
			}
		}
		for si := startSeg; si < len(segList) && len(rows) < m.height; si++ {
			seg := segList[si]
			first := si == 0
			var line string
			switch {
			case layout.selOK && ln >= layout.selLo && ln <= layout.selHi:
				line = m.wrapLineStyled(layout.gutterW, ln, seg, first, selectionStyle)
			case m.isMatchCursorLine(ln):
				line = m.wrapLineStyled(layout.gutterW, ln, seg, first, matchCursorStyle)
			case isMatchLine(m.matches, ln):
				line = m.wrapLineMatch(layout.gutterW, ln, seg, first)
			default:
				line = m.wrapLine(layout.gutterW, ln, seg, first)
			}
			if i := strings.IndexByte(line, '\n'); i >= 0 {
				line = line[:i]
			}
			rows = append(rows, line)
		}
	}

	// Pad to exact viewport height so the terminal never keeps ghost rows
	// from a previous frame (looks like vertical gaps / shifted lines).
	for len(rows) < m.height {
		rows = append(rows, "")
	}
	return rows
}

// isMatchCursorLine reports whether ln is the line under the match cursor (n/p).
func (m model) isMatchCursorLine(ln int64) bool {
	if m.matchCursor < 0 || m.matchCursor >= len(m.matches) {
		return false
	}
	return m.matches[m.matchCursor] == ln
}

// wrapLineStyled is wrapLine with a lipgloss style applied only to the content
// column so gutter metrics stay stable.
func (m model) wrapLineStyled(gutterW int, ln int64, seg string, first bool, style lipgloss.Style) string {
	seg = style.Render(seg)
	return m.wrapLine(gutterW, ln, seg, first)
}

// wrapLineMatch renders a matched line with multi-term colors (primary/AND/nearby/exclude).
// Cursor and selection still use whole-line styles for clear focus.
func (m model) wrapLineMatch(gutterW int, ln int64, seg string, first bool) string {
	painted := m.paintSearchTerms(seg)
	return m.wrapLine(gutterW, ln, painted, first)
}

// wrapLine formats one log row: fixed-width line number + continuous vertical
// rule (U+2502 │) + content. The box-drawing glyph joins row-to-row into a
// solid column; plain ASCII "|" leaves visible gaps between cells.
//
// The number (gutterStyle) and the rule (gutterRule) stay secondary to log
// text and search highlights. Width is gutterW+3 cells.
func (m model) wrapLine(gutterW int, ln int64, seg string, first bool) string {
	if first {
		num := strconv.FormatInt(ln+1, 10)
		if len(num) > gutterW {
			num = num[len(num)-gutterW:]
		}
		// " N │ ": number, then the continuous rule (3 cells after the number).
		return gutterStyle.Render(spaces(gutterW-len(num))+num) + gutterRule + seg
	}
	return spaces(gutterW) + gutterRule + seg
}

// sanitizeLogDisplay removes characters that do not belong in a log viewport:
// C0 controls (ESC included), DEL, C1 controls, bidi/zero-width format chars,
// and invalid UTF-8 bytes. Callers strip the escape sequences they recognize
// first (stripStringSeqs, stripANSI); an ESC still present starts one they
// did not recognize, and passing it on would let a log line drive the
// terminal (OSC 52 clipboard write, window title, OSC 8 links). Tabs are
// expanded to spaces to prevent terminal cell math bugs.
func sanitizeLogDisplay(s string) string {
	if s == "" {
		return s
	}

	s = strings.ReplaceAll(s, "\t", "    ")

	// Fast path: pure printable ASCII.
	clean := true
	for i := range len(s) {
		c := s[i]

		if c >= 0x20 && c < 0x7f {
			continue
		}
		clean = false
		break
	}
	if clean {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		c := s[i]
		if c < 0x20 || c == 0x7f {
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if size <= 0 {
			break
		}
		if r == utf8.RuneError && size == 1 {
			i++
			continue
		}
		if shouldDropRune(r) {
			i += size
			continue
		}
		b.WriteString(s[i : i+size])
		i += size
	}
	return b.String()
}

// shouldDropRune reports runes that break terminal layout or appear as junk.
func shouldDropRune(r rune) bool {
	switch {
	case r == 0xFFFD: // replacement character
		return true
	case r >= 0x80 && r <= 0x9F: // C1 controls
		return true
	case r == 0x200B || r == 0x200C || r == 0x200D || r == 0x2060 || r == 0xFEFF:
		return true // ZWSP, ZWNJ, ZWJ, WJ, BOM
	case r >= 0x202A && r <= 0x202E: // bidi embeddings
		return true
	case r >= 0x2066 && r <= 0x2069: // bidi isolates
		return true
	case r >= 0xFE00 && r <= 0xFE0F: // variation selectors
		return true
	case r >= 0xE0100 && r <= 0xE01EF:
		return true
	default:
		return false
	}
}

// appendRow appends one rendered row. Embedded newlines are collapsed to a
// single row (soft-wrap is disabled; multi-row expansion caused vertical gaps).
func appendRow(rows []string, line string) []string {
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	return append(rows, line)
}

// joinRows writes rows back into the single newline-terminated body string the
// non-split renderers return.
func joinRows(rows []string) string {
	if len(rows) == 0 {
		return ""
	}
	n := 0
	for _, r := range rows {
		n += len(r) + 1
	}

	var b strings.Builder
	b.Grow(n)

	// Join with newlines between rows only — no trailing \n on the last row.
	// View() appends the status/hint block directly after the body; a trailing
	// newline here was an off-by-one that pushed the footer past the terminal
	// height (overlapping lines, especially visible in split view).
	for i, r := range rows {
		b.WriteString(r)
		if i < len(rows)-1 {
			b.WriteByte('\n')
		}
	}

	return b.String()
}

// renderResultsLines renders the search-result list (matched lines) into a single
// string of at most m.height rows using the given pane width. The current match
// (matchCursor) is highlighted.
func (m model) renderResultsLines(width int) string {
	return joinRows(m.resultRows(width))
}

// resultRows is the row-producing core behind renderResultsLines, consumed
// directly by the split view (see logRows).
func (m model) resultRows(width int) []string {
	gutterW := shared.MaxLineNumWidth(m.idx.TotalLines())

	avail := max(width-gutterW-3, 1)

	if len(m.matches) == 0 {
		return appendRow(make([]string, 0, 1), dimStyle.Render("(no search results — run / first)"))
	}
	// In split view, the results pane follows the log pane: start at resTop
	// (which is synced to the log pane's top line). Otherwise center on the
	// current match so it's always visible.
	start := m.resTop
	if !m.splitView {
		start = max(m.matchCursor-m.height/2, 0)

		if start > len(m.matches)-m.height {
			start = max(0, len(m.matches)-m.height)
		}
	}

	rows := make([]string, 0, m.height)

	var segs []string // reused scratch for wrapSegments across every row

	for i := start; i < len(m.matches) && len(rows) < m.height; i++ {
		ln := m.matches[i]

		content, e := m.idx.GetLine(ln)
		if e != nil {
			content = fmt.Sprintf("<error reading line %d>", ln)
		}

		for si, seg := range wrapSegmentsOpts(content, avail, segs, m.wordWrap, m.hOffset) {
			if len(rows) >= m.height {
				break
			}
			if si > 0 && seg == "" {
				continue
			}

			var line string
			if i == m.matchCursor {
				line = m.wrapLineStyled(gutterW, ln, seg, si == 0, matchCursorStyle)
			} else {
				// Multi-term highlight on other result hits.
				line = m.wrapLineMatch(gutterW, ln, seg, si == 0)
			}
			rows = appendRow(rows, line)
		}
	}

	return rows
}

// renderSplitBody renders the split body (both panes and their scrollbars)
// using widths from buildLayout. The log scrollbar column is the divider.
func (m model) renderSplitBody() string {
	return m.renderBody().body
}

// clipPaneCell truncates s to at most `width` cells and pads with spaces so the
// split divider stays in a fixed column. Styles (match highlight) are preserved.
func clipPaneCell(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = isolateLTR(s)
	// Truncate without stripping styles when possible.
	if displayWidthNoANSI(s) > width {
		s = truncateANSIAware(s, width)
	}
	w := displayWidthNoANSI(s)
	if w < width {
		// Reset before pad so match/selection background does not fill the pad.
		if hasANSIIntroducer(s) {
			s += ansiReset
		}
		s += strings.Repeat(" ", width-w)
	}
	if displayWidthNoANSI(s) > width {
		return strings.Repeat(" ", width)
	}
	return s
}

// isComplexLTRRune reports whether r belongs to complex LTR scripts (CTL)
// that break terminal grid layout due to ambiguous cell widths.
func isComplexLTRRune(r rune) bool {
	switch {
	case r >= 0x0900 && r <= 0x109F: // Devanagari, Bengali, Gurmukhi, Gujarati, Oriya, Tamil, Telugu, Kannada, Malayalam, Sinhala, Thai, Lao, Tibetan, Myanmar
		return true
	case r >= 0x1780 && r <= 0x17FF: // Khmer
		return true
	default:
		return false
	}
}

// isUnsafePaneRune reports whether r can break fixed-pane geometry.
func isUnsafePaneRune(r rune) bool {
	return isRTLRune(r) || isComplexLTRRune(r)
}

// containsUnsafeRunes reports whether s contains any RTL or complex CTL runes.
func containsUnsafeRunes(s string) bool {
	for _, r := range s {
		if isUnsafePaneRune(r) {
			return true
		}
	}
	return false
}

// isolateLTR neutralizes unsafe characters (RTL + CTL) in a fixed pane by
// replacing them with '?' to preserve vertical divider alignment.
func isolateLTR(s string) string {
	if s == "" || !containsUnsafeRunes(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if isUnsafePaneRune(r) {
			b.WriteByte('?')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isRTLRune(r rune) bool {
	switch {
	case r >= 0x0590 && r <= 0x05FF:
		return true
	case r >= 0x0600 && r <= 0x06FF:
		return true
	case r >= 0x0700 && r <= 0x074F:
		return true
	case r >= 0x0750 && r <= 0x077F:
		return true
	case r >= 0x0780 && r <= 0x07BF:
		return true
	case r >= 0x07C0 && r <= 0x07FF:
		return true
	case r >= 0x08A0 && r <= 0x08FF:
		return true
	case r >= 0xFB50 && r <= 0xFDFF:
		return true
	case r >= 0xFE70 && r <= 0xFEFF:
		return true
	default:
		return false
	}
}

// displayWidth returns the number of terminal cells a string occupies.
// It implements a simplified East Asian Width algorithm: most characters are
// width 1, but CJK unified ideographs, fullwidth forms, and related blocks
// are width 2. This matches what most terminals do.
func displayWidth(s string) int {
	// Fast path: pure-ASCII content (the common case for log lines) is exactly
	// one cell per byte, so a single byte scan computes the width with no rune
	// decoding or allocation (MED render-alloc reduction). Only multi-byte
	// content falls through to the full rune-wise width pass.
	for i := range len(s) {
		if s[i] >= 0x80 {
			goto slow
		}
	}

	return len(s)

slow:
	w := 0

	for _, r := range s {
		w += runeWidth(r)
	}

	return w
}

// displayWidthNoANSI returns the display width of s after stripping ANSI.
// Uses displayWidth (which falls back to runeWidth for multi-byte content) so
// CJK/emoji match terminal cell counts, and control characters (bare ESC,
// unmatched OSC, etc.) that stripANSI leaves behind occupy one cell each —
// matching displayWidth's fast-path behavior.
func displayWidthNoANSI(s string) int {
	return displayWidth(stripANSI(s))
}

// ansiRe matches ANSI escape sequences (CSI/OSC): ESC [ … [@-~] or ESC ] … .
// The final-byte class includes 'z' so zone markers (zones.go) are zero
// width everywhere. It is compiled ONCE at package init, not per call: stripANSI runs at least
// once per rendered row (displayWidthNoANSI → padRuneDisplay/truncateToWidth),
// and the former per-call regexp.MustCompile dominated rendering — 63% of all
// allocations in a split-view render (1.9 GB over a BenchmarkViewSplit run).
var ansiRe = regexp.MustCompile(`[\x1b\x9b][[()#;?]*(?:[0-9]{1,4}(?:;[0-9]{0,4})*)?[0-9A-ORZcf-nqryz=><~]`)

// stringSeqRe matches ANSI "string" sequences that ansiRe does not: OSC
// (ESC ]), DCS (ESC P), SOS (ESC X), PM (ESC ^) and APC (ESC _), each up to its
// BEL or ST (ESC \) terminator, or to the end of the line when unterminated.
var stringSeqRe = regexp.MustCompile(`\x1b[\]PX^_][^\x07\x1b]*(?:\x07|\x1b\\|$)`)

// stripStringSeqs removes OSC/DCS/SOS/PM/APC sequences from s.
func stripStringSeqs(s string) string {
	if !strings.Contains(s, "\x1b") {
		return s
	}

	return stringSeqRe.ReplaceAllString(s, "")
}

// stripANSI removes ANSI CSI-style escape sequences from s.
func stripANSI(s string) string {
	if !hasANSIIntroducer(s) {
		// Nothing can match, so skip the regexp entirely and return s as-is:
		// unstyled rows (the common case in the plain log pane) then measure
		// their width without a single allocation.
		return s
	}

	return ansiRe.ReplaceAllString(s, "")
}

// hasANSIIntroducer reports whether s contains a byte sequence that could start
// an ANSI escape sequence, i.e. either alternative of ansiRe's leading class:
// ESC (0x1B), or the C1 CSI rune U+009B — which the regexp engine only ever
// sees as its valid UTF-8 encoding 0xC2 0x9B (a lone 0x9B byte decodes to
// RuneError and does not match the class either).
func hasANSIIntroducer(s string) bool {
	for i := range len(s) {
		if s[i] == 0x1b {
			return true
		}

		if s[i] == 0xc2 && i+1 < len(s) && s[i+1] == 0x9b {
			return true
		}
	}

	return false
}

// runeWidth returns the display width of a single rune (terminal cells).
func runeWidth(r rune) int {
	return runewidth.RuneWidth(r)
}

// wrapSegmentsOpts prepares one visual row per logical log line.
//
// Soft-wrapping was disabled on purpose: multi-segment wraps inserted extra
// terminal rows between line numbers (vertical gaps / "shifted" rows). Long
// lines are hard-truncated to `width` cells instead — one logical line always
// occupies exactly one screen row.
// When doWrap is true the line is hard-wrapped to width cells; otherwise a
// single segment is returned, optionally starting at hOffset (horizontal scroll).
func wrapSegmentsOpts(content string, width int, segs []string, doWrap bool, hOffset int) []string {
	// Drop file-embedded escape sequences first — our own styles are applied
	// later. sanitizeLogDisplay then drops any ESC that is left.
	content = sanitizeLogDisplay(stripANSI(stripStringSeqs(content)))
	// Neutralize RTL / complex scripts so bidi cannot disturb layout.
	content = isolateLTR(content)
	if width <= 0 {
		return append(segs[:0], content)
	}
	if doWrap {
		return hardWrapSegments(content, width, segs)
	}
	// No wrap: apply horizontal offset, then truncate to pane width.
	if hOffset > 0 {
		content = sliceDisplayWidth(content, hOffset, -1)
	}
	if runewidth.StringWidth(content) > width {
		content = runewidth.Truncate(content, width, "")
	}
	return append(segs[:0], content)
}

// hardWrapSegments splits s into chunks of at most width display cells.
func hardWrapSegments(s string, width int, segs []string) []string {
	out := segs[:0]
	if s == "" {
		return append(out, "")
	}
	for s != "" {
		chunk, rest := takeDisplayWidth(s, width)
		out = append(out, chunk)
		s = rest
		if chunk == "" && rest != "" {
			// Avoid infinite loop on pathological zero-width content.
			out = append(out, rest)
			break
		}
	}
	return out
}

// takeDisplayWidth returns the prefix of s that fits in width cells and the rest.
func takeDisplayWidth(s string, width int) (string, string) {
	if width <= 0 || s == "" {
		return "", s
	}
	w := 0
	for i, r := range s {
		rw := runewidth.RuneWidth(r)
		if rw <= 0 {
			rw = 1
		}
		if w+rw > width {
			return s[:i], s[i:]
		}
		w += rw
	}
	return s, ""
}

// sliceDisplayWidth skips skip display cells, then takes at most maxW cells
// (maxW < 0 means to the end).
func sliceDisplayWidth(s string, skip, maxW int) string {
	if skip <= 0 && maxW < 0 {
		return s
	}
	w := 0
	start := 0
	for i, r := range s {
		rw := runewidth.RuneWidth(r)
		if rw <= 0 {
			rw = 1
		}
		if w+rw > skip {
			start = i
			break
		}
		w += rw
		start = i + len(string(r))
	}
	if skip > 0 && w < skip && start >= len(s) {
		return ""
	}
	s = s[start:]
	if maxW < 0 {
		return s
	}
	chunk, _ := takeDisplayWidth(s, maxW)
	return chunk
}

// ansiReset restores default SGR attributes. Appended after any hard truncate
// of a styled string so a cut-off background/foreground cannot bleed into the
// rest of the row (the dark "fill" that appeared in split view).
const ansiReset = "\x1b[0m"

// padRuneDisplay returns a string that occupies exactly `width` terminal cells
// (pad with spaces or hard-truncate). Always force-fits after truncation so
// Unicode/RTL edge cases cannot overflow a split pane.
func padRuneDisplay(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = forceFitWidth(s, width)
	w := displayWidthNoANSI(s)
	if w >= width {
		return s
	}
	// Reset before padding spaces so a lingering background from match/
	// selection highlight does not paint the pad cells.
	if hasANSIIntroducer(s) {
		return s + ansiReset + strings.Repeat(" ", width-w)
	}
	return s + strings.Repeat(" ", width-w)
}

// forceFitWidth truncates s until its display width is <= width.
func forceFitWidth(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if displayWidthNoANSI(s) <= width {
		return s
	}
	// Prefer runewidth on the plain text; re-apply trailing reset if styled.
	plain := stripANSI(s)
	cut := runewidth.Truncate(plain, width, "")
	if hasANSIIntroducer(s) {
		return cut + ansiReset
	}
	return cut
}

// truncateANSIAware walks s, copying ANSI sequences without charging width,
// and stops once `width` display cells of visible content have been emitted.
// Unknown ESC sequences are skipped entirely (not emitted) so a partial CSI
// can never leak a final letter (e.g. 'm','w','t') into the visible text.
// Always ends with ansiReset when any escape was present or skipped.
func truncateANSIAware(s string, width int) string {
	var b strings.Builder
	b.Grow(len(s) + len(ansiReset))
	w := 0
	i := 0
	hadANSI := false
	for i < len(s) {
		if s[i] == 0x1b {
			hadANSI = true
			j := i + 1
			if j < len(s) && s[j] == '[' {
				// CSI: ESC [ ... final @-~
				j++
				for j < len(s) {
					c := s[j]
					j++
					if c >= 0x40 && c <= 0x7e {
						break
					}
				}
				b.WriteString(s[i:j])
				i = j
				continue
			}
			if j < len(s) && s[j] == ']' {
				// OSC: ESC ] ... BEL or ST (ESC \)
				j++
				for j < len(s) {
					if s[j] == 0x07 {
						j++
						break
					}
					if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
						j += 2
						break
					}
					j++
				}
				b.WriteString(s[i:j])
				i = j
				continue
			}
			// Other ESC sequences (charset, etc.): skip whole sequence, emit nothing.
			// ESC ( B  /  ESC ) 0  /  ESC c  …
			if j < len(s) {
				c := s[j]
				j++
				// Two-byte intermediate forms: ESC SP F, ESC ( B, …
				if (c >= '(' && c <= '/') || c == ' ' {
					if j < len(s) {
						j++
					}
				}
			}
			i = j
			continue
		}

		// Decode one UTF-8 rune for visible content.
		r, size := utf8.DecodeRuneInString(s[i:])
		if size <= 0 {
			break
		}
		if r == utf8.RuneError && size == 1 {
			// Invalid byte — skip rather than emit replacement garbage.
			i++
			continue
		}
		rw := runeWidth(r)
		if w+rw > width {
			break
		}
		b.WriteString(s[i : i+size])
		w += rw
		i += size
	}
	if hadANSI {
		b.WriteString(ansiReset)
	}
	return b.String()
}

// searchFlagString renders the active search-option toggles for the prompt.
func (m model) searchFlagString() string {
	var b strings.Builder
	b.WriteString("[")

	if m.searchOpts.IsRegex {
		b.WriteString("R")
	}

	if m.searchOpts.InvertMatch {
		b.WriteString("I")
	}

	if m.searchOpts.CaseSensitive {
		b.WriteString("CS")
	} else {
		b.WriteString("CI")
	}

	b.WriteString("]")

	return b.String()
}

// helpKey formats one help row: colored key column + muted description.
func helpKey(keys, desc string) string {
	return "  " + helpKeyStyle.Render(fmt.Sprintf("%-18s", keys)) + " " + helpDescStyle.Render(desc)
}

// helpSection is a titled block of help rows with a colored section header.
func helpSection(title string, rows ...string) []string {
	out := make([]string, 0, len(rows)+2)
	out = append(out, helpSectionStyle.Render("▸ "+title))
	out = append(out, rows...)
	out = append(out, "")
	return out
}

// helpExample formats a labeled example/note line (distinct color from keys).
func helpExample(label, value string) string {
	return "  " + helpExampleLabelStyle.Render(fmt.Sprintf("%-18s", label)) + " " + helpExampleStyle.Render(value)
}

// helpView renders a scannable full-screen help overlay.
// Wide terminals (≥100 cols) get two columns; narrow terminals get one.
func (m model) helpView() string {
	nav := helpSection("Navigation",
		helpKey("↑ ↓  j k", "scroll (visual row)"),
		helpKey("← →  h l", "horizontal scroll"),
		helpKey("PgUp PgDn", "page"),
		helpKey("Ctrl+U/D", "page (alt)"),
		helpKey("Home  End  G", "top / bottom"),
		helpKey("g", "go to line"),
	)
	search := helpSection("Search",
		helpKey("/", "search"),
		helpKey("\\", "AND-filter results"),
		helpKey("Tab", "swap primary ↔ AND"),
		helpKey("Alt+R I C", "regex · invert · case"),
		helpKey("A", "advanced filters"),
		helpKey("u", "top unique texts"),
		helpKey("P", "presets"),
		helpKey("n  p  F3", "next / prev match"),
		helpKey("[  ]", "first / last match"),
		helpKey("x  Esc", "clear search"),
	)
	view := helpSection("View",
		helpKey("m", "cycle layout"),
		helpKey("s", "split on/off"),
		helpKey("r", "results-only"),
		helpKey("w", "word wrap on/off"),
		helpKey("Tab", "focus other pane"),
		helpKey("f", "follow / tail"),
	)
	selectRows := helpSection("Select & export",
		helpKey("v", "select lines"),
		helpKey("c", "copy selection"),
		helpKey("e", "export to file"),
	)
	tabs := helpSection("Tabs",
		helpKey("o", "recent (replace)"),
		helpKey("T  t", "recent → new tab"),
		helpKey("Ctrl+Tab", "next tab"),
		helpKey("Ctrl+⇧Tab", "previous tab"),
		helpKey("1…9", "jump to tab N"),
		helpKey("Ctrl+W", "close tab"),
		helpKey("G", "tab group"),
		helpKey("Y", "restore session"),
	)
	other := helpSection("Other",
		helpKey("F2  ,", "settings"),
		helpKey("S", "remote connect"),
		helpKey("b", "other remote file"),
		helpKey("?  F1", "this help"),
		helpKey("q  Ctrl+C", "quit"),
	)
	mouse := helpSection("Mouse",
		helpKey("wheel", "scroll pane under pointer"),
		helpKey("click / drag", "focus · select lines"),
		helpKey("double-click", "select line · open result"),
		helpKey("scrollbar", "click or drag to jump"),
		helpKey("tab click", "switch · middle closes"),
		helpKey("M", "mouse on/off (Shift+drag copies)"),
	)

	footer := []string{
		helpSectionStyle.Render("▸ Examples & notes"),
		helpExample("Colors", "primary=gold  AND=green  nearby=cyan  exclude=red"),
		helpExample("Prefixes", "/pat regex ·  !pat invert ·  i:pat ignore-case"),
		helpExample("Local", "gofle /var/log/app.log"),
		helpExample("SSH", "gofle ssh://user@host/var/log/sys.log"),
		"",
		helpCloseStyle.Render("  Close help:  ?  ·  Esc  ·  q"),
	}

	w := m.width
	if w <= 0 {
		w = 80
	}

	var body []string
	if w >= 100 {
		// Two-column layout: left = nav+search+view, right = select+tabs+other
		left := append(append(nav, search...), view...)
		right := append(append(append(selectRows, tabs...), other...), mouse...)
		// Pad shorter side
		for len(left) < len(right) {
			left = append(left, "")
		}
		for len(right) < len(left) {
			right = append(right, "")
		}
		colW := max((w-4)/2, 36)
		for i := range left {
			l := padHelpCol(left[i], colW)
			r := right[i]
			body = append(body, l+r)
		}
	} else {
		body = append(body, nav...)
		body = append(body, search...)
		body = append(body, view...)
		body = append(body, selectRows...)
		body = append(body, tabs...)
		body = append(body, other...)
		body = append(body, mouse...)
	}

	title := helpTitleStyle.Render("  GoFLE  ·  keyboard reference")
	rule := helpRuleStyle.Render("  " + strings.Repeat("─", minInt(w-4, 56)))
	out := []string{title, rule, ""}
	out = append(out, body...)
	out = append(out, footer...)

	// Clip to terminal height so the footer stays visible.
	maxLines := m.fullHeight
	if maxLines <= 0 {
		maxLines = 40
	}
	if len(out) > maxLines {
		out = out[:maxLines-1]
		out = append(out, dimStyle.Render("  … (widen terminal for full list)"))
	}
	return strings.Join(out, "\n")
}

// padHelpCol pads a help cell to colW display cells (ANSI-aware width).
func padHelpCol(s string, colW int) string {
	dw := displayWidthNoANSI(s)
	if dw >= colW {
		return forceFitWidth(s, colW)
	}
	return s + strings.Repeat(" ", colW-dw)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// styles (dark theme, tuned for clarity and hierarchy).
// Palette is Catppuccin Mocha with increased contrast on interactive / status
// elements so the interface stays easy to scan in a busy terminal.
var (
	// matchStyle: search hits — bright fg only (no Background: some terminals
	// paint background cell-height larger and it reads as extra line spacing).
	matchStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#f9e2af"))

	// matchCursorStyle: active match — reverse video, still no bold/underline.
	matchCursorStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#1e1e2e")).
				Background(lipgloss.Color("#f9e2af"))

	// statusStyle: plain text footer — no solid background fill.
	statusStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#cdd6f4"))

	// statusFileStyle: filename stands out slightly inside the bar.
	statusFileStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#cba6f7")).
			Bold(true)

	// statusSepStyle: subtle separators between status fields.
	statusSepStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#585b70"))

	// statusValueStyle highlights numeric values (line counts, match index).
	statusValueStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#f9e2af")).
				Bold(true)

	// selectionStyle: selection range — cyan on dark surface.
	selectionStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#1e1e2e")).
			Background(lipgloss.Color("#89dceb"))

	statusOnStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#a6e3a1")).Bold(true)

	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#f38ba8")).Bold(true)
	infoStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#a6e3a1"))
	searchStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#89b4fa")).Bold(true)
	gotoStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#f9e2af")).Bold(true)
	exportStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#94e2d5")).Bold(true)
	confirmStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#fab387")).Bold(true)

	// hintStyle: secondary navigation help — muted but still legible.
	hintStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#9399b2"))

	// headerStyle / keyStyle: strong hierarchy for help and forms.
	headerStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#cba6f7")).Bold(true)
	keyStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#89b4fa")).Bold(true)

	// dimStyle: inactive / secondary text (empty states, examples).
	dimStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#9399b2"))

	// Help overlay palette — distinct roles so the page is easy to scan.
	helpTitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#cba6f7")).
			Bold(true)
	helpRuleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#585b70"))
	helpSectionStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#f9e2af")).
				Bold(true)
	helpKeyStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#89b4fa")).
			Bold(true)
	helpDescStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#a6adc8"))
	helpExampleLabelStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#94e2d5")).
				Bold(true)
	helpExampleStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#a6e3a1"))
	helpCloseStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#fab387")).
			Bold(true)

	// gutterStyle: line numbers. #9399b2 keeps them readable (5.8:1, WCAG AA)
	// and still well below log text, so they never compete with it.
	gutterStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#9399b2"))

	// gutterRule: the rule between numbers and text (decoration, dim).
	gutterRule = lipgloss.NewStyle().Foreground(lipgloss.Color("#45475a")).Render(" │ ")
)

// safeText cleans untrusted text (file names, remote listings, server and OS
// error messages) before it is rendered, so it cannot carry terminal escape
// sequences into the frame.
func safeText(s string) string {
	return shared.TerminalSafe(s)
}

// trustPromptView renders the pending trust prompt, or "" when there is none.
func (m model) trustPromptView() string {
	if m.remoteHostPrompt == nil {
		return ""
	}

	return "\n\n" + errorStyle.Render(
		fmt.Sprintf("Unknown %s %s (fingerprint %s).\nPress y to trust and continue, n to cancel.",
			trustSubject(m.remoteHostPrompt), safeText(m.remoteHostPrompt.Host), m.remoteHostPrompt.Fingerprint))
}

// trustSubject names what the trust prompt is about.
func trustSubject(p *hostTrustPrompt) string {
	if p.FTP {
		return "FTPS certificate for"
	}

	return "host"
}
