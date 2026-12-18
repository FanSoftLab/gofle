package tui

// layout is the single source of truth for how the terminal frame is divided.
// All width/height decisions for the normal viewer go through here so View(),
// recomputeHeight(), the wrap math and the mouse hit-testing cannot drift
// apart.
//
// Rows, top to bottom:
//
//	[ optional tab bar    ]  // 2+ sessions, roomy terminal
//	[ optional pane header]  // roomy terminal
//	[ body: bodyH rows    ]
//	[ optional prompt     ]
//	[ status bar          ]
//	[ optional message    ]  // err / transient status / empty-results note
//	[ optional hint       ]  // dropped on very short terminals
//
// Columns (the last terminal column is never written: many terminals
// soft-wrap a row that fills it):
//
//	single pane: [ log content ][ sb ]
//	split:       [ log content ][ sb ][ gap ][ results content ][ sb ]
//
// The log scrollbar column doubles as the divider in split view.
type layout struct {
	termW int
	termH int

	tabsRows   int // 0 or 1
	headerRows int // 0 or 1
	bodyY      int // first body row
	bodyH      int

	split bool
	// Pane columns: the log pane starts at column 0, the results pane at
	// resX; content is w cells wide (gutter included) and the scrollbar is at
	// the SB column (-1 when there is no room for it).
	logW, logSB       int
	resX, resW, resSB int

	// Footer composition flags (computed once per frame).
	showPrompt bool
	promptRows int // 0–2
	showStatus bool
	showMsg    bool // err or transient status or empty-results note
	msgRows    int
	showHint   bool

	compact bool // short or narrow terminal: drop hint, headers, tab bar
}

// buildLayout derives a layout from the current model and terminal size.
func (m model) buildLayout() layout {
	l := layout{
		termW:      max(m.width, 1),
		termH:      max(m.fullHeight, 1),
		showStatus: true,
		logSB:      -1,
		resSB:      -1,
	}

	// Compact when the terminal cannot comfortably host body + full footer.
	l.compact = l.termH < 18 || l.termW < 60

	switch {
	case m.searchMode, m.secondaryMode:
		l.showPrompt = true
		l.promptRows = 2 // primary + AND line
	case m.gotoMode, m.exportMode, m.exportConfirm:
		l.showPrompt = true
		l.promptRows = 1
	}

	if m.err != nil {
		l.showMsg = true
		l.msgRows++
	}
	if m.status != "" {
		l.showMsg = true
		l.msgRows++
	}
	if m.onlyMatches && len(m.matches) == 0 {
		l.showMsg = true
		l.msgRows++
	}

	// Hint: always on roomy terminals; never on very short ones so body wins.
	l.showHint = !l.compact && l.termH >= 12

	if !l.compact {
		l.headerRows = 1
		if len(m.sessions) >= 2 {
			l.tabsRows = 1
		}
	}

	footer := l.promptRows + l.msgRows
	if l.showStatus {
		footer++
	}
	if l.showHint {
		footer++
	}
	l.bodyY = l.tabsRows + l.headerRows
	l.bodyH = max(l.termH-footer-l.bodyY, 1)

	usable := max(l.termW-1, 1)
	l.split = m.effectiveSplit()
	if !l.split {
		if usable >= 8 {
			l.logW = usable - 1
			l.logSB = l.logW
		} else {
			l.logW = usable
		}
		return l
	}

	// [log][sb][gap][results][sb]
	inner := max(usable-3, 2)
	l.logW = max(inner/2, 1)
	l.resW = max(inner-l.logW, 1)
	l.logSB = l.logW
	l.resX = l.logW + 2
	l.resSB = l.resX + l.resW

	return l
}

// recomputeHeight applies buildLayout's body height to the model. Footer
// rows come and go (a status message, a prompt), so the body height changes
// often: a view that showed the end of the file keeps showing it, otherwise
// the last line would slip under the new footer row.
func (m *model) recomputeHeight() {
	if m.fullHeight <= 0 {
		return
	}
	h := m.buildLayout().bodyH
	if h == m.height {
		return
	}
	if m.idx == nil || m.onlyMatches || m.height <= 0 {
		m.height = h
		return
	}
	atEnd := m.tailOn
	if !atEnd {
		if m.wordWrap {
			atEnd = m.remainingVisualRows() <= m.height
		} else {
			atEnd = m.top >= m.viewableEnd()
		}
	}
	m.height = h
	if atEnd {
		m.scrollToEnd()
	} else {
		m.clampViewport()
	}
}
