package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"GoFLE/pkg/indexer"
	"GoFLE/pkg/search"
)

const (
	// maxNearbyWindow and maxContextLines mirror the caps in pkg/search.
	maxNearbyWindow = 200
	maxContextLines = 50
	// searchProgressEvery limits search_progress events, one chunk is only 3000 lines.
	searchProgressEvery = 100 * time.Millisecond
)

// searchResult is the outcome of one search over the lines of at in the indexer
// generation gen. The poller extends it as the file grows.
type searchResult struct {
	// opts holds the flags as the user set them; scan demotes the regex flag per pattern.
	opts search.SearchOptions
	gen  uint64
	at   indexer.Extent
	// primary has the hits before the secondary AND-pattern and the filters.
	// It is valid only when hasPrimary is set.
	primary    []int64
	hasPrimary bool
	// hits is what matched, rows is what the result pane shows (hits and context).
	hits, rows []int64
}

// active reports whether opts select anything; otherwise the search is cleared.
func searchActive(o search.SearchOptions) bool {
	return o.Query != "" || o.SecondaryQuery != "" ||
		len(o.ExcludePatterns) > 0 || len(o.Levels) > 0 || o.NearbyQuery != "" ||
		o.TimeFrom != "" || o.TimeTo != "" || o.LineStart > 0 || o.LineEnd > 0
}

// samePrimary reports whether both searches have the same hits before the
// secondary pattern and the filters.
func samePrimary(a, b search.SearchOptions) bool {
	return a.Query == b.Query && a.IsRegex == b.IsRegex &&
		a.CaseSensitive == b.CaseSensitive && a.InvertMatch == b.InvertMatch &&
		a.LineStart == b.LineStart && a.LineEnd == b.LineEnd
}

func isOrMode(o search.SearchOptions) bool {
	return strings.EqualFold(o.SecondaryMode, "or")
}

// checkRegexLengths bounds every user regex (see maxRegexLen).
func checkRegexLengths(o search.SearchOptions) error {
	check := func(name, q string, regex bool) error {
		if regex && looksLikeRegex(q) && len(q) > maxRegexLen {
			return fmt.Errorf("%s too long (max %d characters)", name, maxRegexLen)
		}

		return nil
	}

	err := cmp.Or(
		check("regular expression", o.Query, o.IsRegex),
		check("secondary regular expression", o.SecondaryQuery, o.IsRegex),
		check("nearby regular expression", o.NearbyQuery, o.IsRegex),
	)
	for _, p := range o.ExcludePatterns {
		err = cmp.Or(err, check("exclude regular expression", p, o.ExcludeIsRegex))
	}

	return err
}

// scanPrimary finds the lines of [start, end) that match before the filters.
// refinable is true when an AND-pattern still has to be applied to them.
func (t *TabState) scanPrimary(ctx context.Context, o search.SearchOptions, start, end int64, onProgress func(int64)) (lines []int64, refinable bool, err error) {
	start = max(start, o.LineStart)
	if o.LineEnd > 0 {
		end = min(end, o.LineEnd)
	}

	p := o
	p.SecondaryQuery = ""
	p.IsRegex = o.IsRegex && looksLikeRegex(o.Query)

	switch {
	case o.Query == "" && o.SecondaryQuery != "":
		p.Query = o.SecondaryQuery
		p.IsRegex = o.IsRegex && looksLikeRegex(o.SecondaryQuery)
		p.InvertMatch = false
	case o.Query == "":
		p.MatchAll = true
		p.InvertMatch = false
	case o.SecondaryQuery != "" && isOrMode(o):
		// One flag covers both patterns; a literal means the same as a regex here.
		p.SecondaryQuery = o.SecondaryQuery
		p.IsRegex = o.IsRegex && (looksLikeRegex(o.Query) || looksLikeRegex(o.SecondaryQuery))
	default:
		refinable = true
	}

	lines, err = t.Searcher.SearchRangeWithProgress(ctx, p, start, end, onProgress)

	return lines, refinable, err
}

// refine applies the secondary AND-pattern and the advanced filters.
func (t *TabState) refine(ctx context.Context, o search.SearchOptions, primary []int64, refinable bool) ([]int64, error) {
	hits := primary

	if refinable && o.SecondaryQuery != "" {
		f := o
		f.IsRegex = o.IsRegex && looksLikeRegex(o.SecondaryQuery)

		var err error
		if hits, err = t.Searcher.FilterLines(ctx, f, primary); err != nil {
			return nil, err
		}
	}

	// ApplyAdvancedFilters uses IsRegex for the nearby pattern only.
	f := o
	f.IsRegex = o.IsRegex && looksLikeRegex(o.NearbyQuery)

	return t.Searcher.ApplyAdvancedFilters(ctx, f, hits)
}

// search runs o over the whole file. prev may supply the primary hits.
func (t *TabState) search(ctx context.Context, o search.SearchOptions, prev searchResult, onProgress func(int64)) (searchResult, error) {
	// Generation first: a rebuild in between makes the result stale, not wrong.
	r := searchResult{opts: o, gen: t.Indexer.Generation(), at: t.Indexer.Extent()}

	refinable := o.Query != "" && (o.SecondaryQuery == "" || !isOrMode(o))
	if refinable && prev.hasPrimary && prev.gen == r.gen && samePrimary(prev.opts, o) {
		r.primary, r.at = prev.primary, prev.at
	} else {
		var err error
		if r.primary, refinable, err = t.scanPrimary(ctx, o, 0, r.at.Lines, onProgress); err != nil {
			return r, err
		}
	}

	hits, err := t.refine(ctx, o, r.primary, refinable)
	if err != nil {
		return r, err
	}

	r.hits = hits
	r.rows = search.ExpandMatchesWithContext(hits, o.ContextBefore, o.ContextAfter, r.at.Lines)
	r.hasPrimary = refinable

	return r.clip(), nil
}

// extend returns r continued to the current end of the file.
func (t *TabState) extend(ctx context.Context, r searchResult) (searchResult, error) {
	at := t.Indexer.Extent()
	o := r.opts

	// New lines can complete a nearby match for lines just above them.
	from := r.at.Complete
	if o.NearbyQuery != "" {
		from = max(from-maxNearbyWindow, 0)
	}

	primary, refinable, err := t.scanPrimary(ctx, o, from, at.Lines, nil)
	if err != nil {
		return r, err
	}

	hits, err := t.refine(ctx, o, primary, refinable)
	if err != nil {
		return r, err
	}

	if r.hasPrimary {
		r.primary = append(cutFrom(r.primary, from), primary...)
	} else {
		r.primary = nil
	}

	r.hits = append(cutFrom(r.hits, from), hits...)

	// Redo the rows that a hit from the new lines, or one that is gone from the
	// last line, can reach.
	redo := from - maxContextLines
	tail := r.hits[lowerBound(r.hits, redo-maxContextLines):]
	rows := search.ExpandMatchesWithContext(tail, o.ContextBefore, o.ContextAfter, at.Lines)
	r.rows = append(cutFrom(r.rows, redo), rows[lowerBound(rows, redo):]...)

	r.at = at

	return r, nil
}

// clip stops the slices, which may share one array, from growing in place.
func (r searchResult) clip() searchResult {
	r.primary, r.hits, r.rows = slices.Clip(r.primary), slices.Clip(r.hits), slices.Clip(r.rows)

	return r
}

func lowerBound(sorted []int64, v int64) int {
	i, _ := slices.BinarySearch(sorted, v)

	return i
}

// cutFrom drops the elements >= v. Readers may hold the old slice, so a
// shortened one is clipped to keep append from overwriting their data.
func cutFrom(sorted []int64, v int64) []int64 {
	if i := lowerBound(sorted, v); i < len(sorted) {
		return slices.Clip(sorted[:i])
	}

	return sorted
}

// setResult publishes r. The caller holds t.mu.
func (t *TabState) setResult(r searchResult) {
	t.result = r
	t.MatchedLines = r.rows
	t.Hits = nil

	if r.opts.ContextBefore > 0 || r.opts.ContextAfter > 0 {
		t.Hits = r.hits
	}
}

// baseCtx is the app context, or Background when the app runs headless.
func (a *App) baseCtx() context.Context {
	if a.ctx != nil {
		return a.ctx
	}

	return context.Background()
}

// SearchLines runs a plain search, without advanced filters, over a tab and
// returns the match count. An empty query clears the matches; unknown tabs yield 0.
func (a *App) SearchLines(tabID, query string, isRegex, caseSensitive, invertMatch bool, secondaryQuery string) (int64, error) {
	a.mu.RLock()
	tab, exists := a.tabs[tabID]
	a.mu.RUnlock()

	if !exists {
		return 0, nil
	}

	return a.runSearch(tab, search.SearchOptions{
		Query:          query,
		SecondaryQuery: secondaryQuery,
		IsRegex:        isRegex,
		CaseSensitive:  caseSensitive,
		InvertMatch:    invertMatch,
	})
}

// SearchLinesAdvanced is SearchLines with advanced filters as a JSON object:
// exclude_patterns, exclude_is_regex, nearby_query, nearby_mode, nearby_window,
// levels, line_start, line_end, time_from, time_to, time_require_stamp,
// context_before, context_after, secondary_mode. A JSON string avoids Wails map
// binding issues.
func (a *App) SearchLinesAdvanced(tabID, query string, isRegex, caseSensitive, invertMatch bool, secondaryQuery string, filterJSON string) (int64, error) {
	a.mu.RLock()
	tab, exists := a.tabs[tabID]
	a.mu.RUnlock()

	if !exists {
		return 0, fmt.Errorf("tab %s not found", tabID)
	}

	var filter map[string]any
	if strings.TrimSpace(filterJSON) != "" {
		if err := json.Unmarshal([]byte(filterJSON), &filter); err != nil {
			return 0, fmt.Errorf("invalid search filter JSON: %w", err)
		}
	}

	opts := search.SearchOptions{
		Query:           query,
		SecondaryQuery:  secondaryQuery,
		IsRegex:         isRegex,
		CaseSensitive:   caseSensitive,
		InvertMatch:     invertMatch,
		Levels:          stringSliceFromFilter(filter["levels"]),
		ExcludePatterns: stringSliceFromFilter(filter["exclude_patterns"]),
		NearbyWindow:    intFromFilter(filter["nearby_window"], 10),
		LineStart:       int64FromFilter(filter["line_start"], 0),
		LineEnd:         int64FromFilter(filter["line_end"], 0),
		ContextBefore:   intFromFilter(filter["context_before"], 0),
		ContextAfter:    intFromFilter(filter["context_after"], 0),
	}
	opts.ExcludeIsRegex, _ = filter["exclude_is_regex"].(bool)
	opts.NearbyQuery, _ = filter["nearby_query"].(string)
	opts.NearbyMode, _ = filter["nearby_mode"].(string)
	opts.TimeFrom, _ = filter["time_from"].(string)
	opts.TimeTo, _ = filter["time_to"].(string)
	opts.TimeRequireStamp, _ = filter["time_require_stamp"].(bool)
	opts.SecondaryMode, _ = filter["secondary_mode"].(string)

	return a.runSearch(tab, opts)
}

// runSearch replaces the tab's current search with opts. A search that is
// cancelled or fails leaves the previous result in place.
func (a *App) runSearch(tab *TabState, opts search.SearchOptions) (int64, error) {
	if err := checkRegexLengths(opts); err != nil {
		return 0, err
	}

	ctx, cancel := context.WithCancel(a.baseCtx())
	defer cancel()

	tab.mu.Lock()

	if tab.searchCancel != nil {
		tab.searchCancel()
	}

	tab.searchCancel = cancel
	tab.searchGen++
	gen := tab.searchGen
	active := searchActive(opts)
	replaced := len(tab.result.rows)

	if !active {
		tab.setResult(searchResult{})
	}

	tab.mu.Unlock()

	emit := func(count int64, done bool) {
		a.emitEvent("search_progress", map[string]any{
			"tabId": tab.ID, "gen": gen, "count": count, "done": done,
		})
	}

	if !active {
		emit(0, true)
		search.ReleaseMemory(replaced)

		return 0, nil
	}

	// After cancelling the old search, so that it frees its slot for this one.
	select {
	case searchSem <- struct{}{}:
		defer func() { <-searchSem }()
	case <-ctx.Done():
		return 0, fmt.Errorf("search cancelled while waiting for a slot: %w", ctx.Err())
	}

	tab.mu.RLock()
	prev := tab.result
	tab.mu.RUnlock()

	var lastEmit time.Time

	r, err := tab.search(ctx, opts, prev, func(partial int64) {
		if now := time.Now(); now.Sub(lastEmit) >= searchProgressEvery {
			lastEmit = now

			emit(partial, false)
		}
	})
	if err != nil {
		return 0, err
	}

	tab.mu.Lock()

	if tab.searchGen != gen {
		tab.mu.Unlock()
		return 0, context.Canceled
	}

	tab.setResult(r)
	tab.pollSkip = 0 // lines may have arrived during the scan

	tab.mu.Unlock()

	count := int64(len(r.rows))
	emit(count, true)
	search.ReleaseMemory(max(replaced, len(r.rows)))

	return count, nil
}

// refreshSearch brings the tab's search up to date with the index after a tail
// or a rotation. changed reports whether the result was replaced.
func (a *App) refreshSearch(t *TabState) (changed bool, err error) {
	t.mu.RLock()
	r, gen := t.result, t.searchGen
	t.mu.RUnlock()

	if !searchActive(r.opts) {
		return false, nil
	}

	switch {
	case r.gen != t.Indexer.Generation():
		r, err = t.search(a.baseCtx(), r.opts, searchResult{}, nil)
	case r.at != t.Indexer.Extent():
		r, err = t.extend(a.baseCtx(), r)
	default:
		return false, nil
	}

	if err != nil {
		if errors.Is(err, context.Canceled) {
			return false, nil
		}

		return false, err
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if t.searchGen != gen {
		return false, nil // the UI started another search, which scans these lines itself
	}

	t.setResult(r)

	return true, nil
}
