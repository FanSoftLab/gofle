package main

import (
	"GoFLE/pkg/indexer"
	"GoFLE/pkg/search"
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// maxConcurrentSearches bounds how many user-initiated searches can run at once
// across all tabs, so multiple large-file searches don't overwhelm CPU.
const maxConcurrentSearches = 2

// searchSem is a channel-based semaphore limiting concurrent SearchLines calls.
// Acquiring it blocks (or waits on the app context) when too many searches are
// already in flight; releasing it frees a slot for the next search.
var searchSem = make(chan struct{}, maxConcurrentSearches)

// OpenFile opens a local log file and registers a tab. Opening an already-open
// path focuses the existing tab instead of duplicating it. Returns file
// statistics for the frontend.
func (a *App) OpenFile(filePath string) (*FileStatsResponse, error) {
	return a.openFileWithID(filePath, "")
}

// OpenFiles opens multiple local log files, skipping any that fail to open so a
// single bad path does not abort the batch. Returns stats for the files that
// opened successfully; every failure is emitted to the UI as a file_error event
// (with the offending path) so skipped entries are never silent.
func (a *App) OpenFiles(paths []string) ([]*FileStatsResponse, error) {
	responses := make([]*FileStatsResponse, 0, len(paths))
	for _, p := range paths {
		res, err := a.OpenFile(p)
		if err != nil {
			if a.ctx != nil {
				a.emitEvent("file_error", map[string]any{
					"path":  p,
					"error": err.Error(),
				})
			}

			continue
		}

		responses = append(responses, res)
	}

	return responses, nil
}

// openFileWithID indexes a local file and registers a tab. tabID may be empty
// (generate a fresh id) or an explicit id coming from a restored session.
func (a *App) openFileWithID(filePath, tabID string) (*FileStatsResponse, error) {
	// 1 tab = 1 file: reuse the existing tab instead of opening a duplicate.
	if existing := a.findOpenTab(filePath); existing != nil {
		return a.reuseOpenTab(existing)
	}

	// Concurrent opens of one path share the result, like sshInflight does.
	v, err, _ := a.fileInflight.Do(filePath, func() (any, error) {
		if existing := a.findOpenTab(filePath); existing != nil {
			return a.reuseOpenTab(existing)
		}

		return a.openFileOnce(filePath, tabID)
	})
	if err != nil {
		return nil, err
	}

	stats, ok := v.(*FileStatsResponse)
	if !ok || stats == nil {
		return nil, fmt.Errorf("unexpected inflight result for %s", filePath)
	}

	return stats, nil
}

// openFileOnce indexes the file and registers its tab. It runs at most once at
// a time per path.
func (a *App) openFileOnce(filePath, tabID string) (*FileStatsResponse, error) {
	indexPath, truncated, gzCleanup, err := indexer.EnsureDecompressed(filePath)
	if err != nil {
		return nil, err
	}

	idx, err := indexer.NewFileIndexer(indexPath)
	if err != nil {
		if gzCleanup != nil {
			gzCleanup()
		}

		return nil, err
	}

	tabID = newTabID("tab", tabID)
	fileName := filepath.Base(filePath)

	tab := &TabState{
		ID:           tabID,
		FilePath:     filePath,
		FileName:     fileName,
		Indexer:      idx,
		Searcher:     search.NewSearchEngine(idx),
		MatchedLines: make([]int64, 0),
		AutoScroll:   true,
		gzCleanup:    gzCleanup,
	}

	a.mu.Lock()
	a.tabs[tabID] = tab
	a.activeTab = tabID
	a.mu.Unlock()

	// AddRecentFile already persists recent.json; settings are unchanged, so a
	// full Save() (rewriting both settings.json and recent.json) is redundant.
	// The open succeeded, so a failed recent-list persist is logged, not
	// returned — it must not turn into a phantom open error in the UI.
	if err := a.cfg.AddRecentFile(filePath, idx.FileSize(), false, nil); err != nil {
		slog.Warn("failed to persist recent entry", "path", filePath, "err", err)
	}

	if truncated {
		slog.Warn("compressed log cut at the size limit", "path", filePath, "limit", int64(indexer.MaxDecompressedSize))
		a.emitEvent("file_truncated", map[string]any{
			"path":     filePath,
			"limit_gb": indexer.MaxDecompressedSize >> 30,
		})
	}

	return &FileStatsResponse{
		TabID:        tabID,
		FilePath:     filePath,
		FileName:     fileName,
		FileSize:     idx.FileSize(),
		TotalLines:   idx.TotalLines(),
		MatchedLines: 0,
	}, nil
}

// findOpenTab returns the already-open tab for a given path (local file path or
// the ssh:// display path), or nil. One path maps to at most one tab.
func (a *App) findOpenTab(filePath string) *TabState {
	a.mu.RLock()
	defer a.mu.RUnlock()

	for _, tab := range a.tabs {
		if tab.FilePath == filePath {
			return tab
		}
	}

	return nil
}

func (a *App) reuseOpenTab(tab *TabState) (*FileStatsResponse, error) {
	a.mu.Lock()
	tab.mu.Lock()
	a.activeTab = tab.ID
	tab.mu.Unlock()
	a.mu.Unlock()

	return a.tabStats(tab), nil
}

// tabStats builds the frontend response from a live tab without opening
// anything new (used for dedup reuse and id stability).
func (a *App) tabStats(tab *TabState) *FileStatsResponse {
	tab.mu.RLock()
	defer tab.mu.RUnlock()

	return &FileStatsResponse{
		TabID:        tab.ID,
		FilePath:     tab.FilePath,
		FileName:     tab.FileName,
		FileSize:     tab.Indexer.FileSize(),
		TotalLines:   tab.Indexer.TotalLines(),
		MatchedLines: int64(len(tab.MatchedLines)),
		IsSSH:        tab.IsSSH,
		IsFTP:        tab.IsFTP,
		SSH:          redactSummary(tab.SSHConfigSummary),
	}
}

// CloseTab closes a tab, releasing its indexer, SSH streamer, and temp file.
// Returns false if the tab did not exist.
func (a *App) CloseTab(tabID string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	tab, exists := a.tabs[tabID]
	if !exists {
		return false, nil
	}

	tab.mu.Lock()

	if tab.searchCancel != nil {
		tab.searchCancel()
	}

	if err := tab.Indexer.Close(); err != nil {
		slog.Warn("CloseTab: failed to close indexer", "tab_id", tabID, "err", err)
	}

	if tab.gzCleanup != nil {
		tab.gzCleanup()
		tab.gzCleanup = nil
	}

	if tab.SSHStreamer != nil {
		// Close asynchronously: a stuck SSH tail can make Streamer.Close block up
		// to its close timeout, which must not freeze the UI while closing a tab.
		s := tab.SSHStreamer
		tab.SSHStreamer = nil

		closeRemoteStreamerAsync(s)
	}

	if tab.FTPStreamer != nil {
		// Same rationale as SSH: a stuck FTP tail can make Streamer.Close block.
		s := tab.FTPStreamer
		tab.FTPStreamer = nil

		closeRemoteStreamerAsync(s)
	}

	matches := len(tab.MatchedLines)

	tab.mu.Unlock()

	delete(a.tabs, tabID)
	search.ReleaseMemory(matches)

	if a.activeTab == tabID {
		a.activeTab = ""
	}

	return true, nil
}

// SetActiveTab makes the given tab the active one. Returns false if the tab does
// not exist.
func (a *App) SetActiveTab(tabID string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if _, exists := a.tabs[tabID]; !exists {
		return false, nil
	}

	a.activeTab = tabID

	return true, nil
}

// RenameTab changes the display name of a tab. Returns false if the tab does not
// exist. The underlying file path is unchanged.
func (a *App) RenameTab(tabID, newName string) (bool, error) {
	a.mu.RLock()
	tab, exists := a.tabs[tabID]
	a.mu.RUnlock()

	if !exists {
		return false, nil
	}

	tab.mu.Lock()
	tab.FileName = newName
	tab.mu.Unlock()

	return true, nil
}

// GetLogLines returns a page of visible log lines [start, start+count) for the
// virtualized scroller. Unknown tabs yield an empty slice (not an error).
func (a *App) GetLogLines(tabID string, start, count int64) ([]LogLineResponse, error) {
	a.mu.RLock()
	tab, exists := a.tabs[tabID]
	a.mu.RUnlock()

	if !exists {
		return []LogLineResponse{}, nil
	}

	tab.mu.RLock()
	lines, err := tab.Indexer.GetLines(start, count)
	tab.mu.RUnlock()

	if err != nil {
		return nil, err
	}

	resp := make([]LogLineResponse, len(lines))
	for i, l := range lines {
		resp[i] = LogLineResponse{
			IsMatch: true,
			Index:   l.Index,
			Content: l.Content,
		}
	}

	return resp, nil
}

// looksLikeRegex reports whether q contains characters that only make sense in
// a regular expression. When the Regex toggle is on but the query is a plain
// literal, we demote to substring search (~20× faster on large files).
func looksLikeRegex(q string) bool {
	for i := range len(q) {
		switch q[i] {
		case '.', '*', '+', '?', '|', '(', ')', '[', ']', '{', '}', '^', '$', '\\':
			return true
		}
	}
	return false
}

func stringSliceFromFilter(v any) []string {
	switch x := v.(type) {
	case []string:
		out := make([]string, 0, len(x))
		for _, s := range x {
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func intFromFilter(v any, fallback int) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case int64:
		return int(x)
	default:
		return fallback
	}
}

func int64FromFilter(v any, fallback int64) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int:
		return int64(x)
	case int64:
		return x
	default:
		return fallback
	}
}

// GetFilteredLines returns a page of matched lines [start, start+count) from the
// current search results. Unknown tabs or out-of-range requests yield an empty
// slice (not an error).
//
// Snapshot of indices + Hits is taken under tab.mu then released before the
// (I/O-bound) line reads so a long GetFilteredLines never starves the poller
// or a concurrent SearchLines that needs the write lock.
//
// Dense contiguous runs of match indices are read via GetLines (single span
// ReadAt) instead of per-line GetLine, which is the dominant cost when the
// filter pane shows tightly clustered hits.
func (a *App) GetFilteredLines(tabID string, start, count int64) ([]LogLineResponse, error) {
	a.mu.RLock()
	tab, exists := a.tabs[tabID]
	a.mu.RUnlock()

	if !exists {
		return []LogLineResponse{}, nil
	}

	tab.mu.RLock()
	totalMatches := int64(len(tab.MatchedLines))
	if start < 0 || start >= totalMatches || count <= 0 {
		tab.mu.RUnlock()
		return []LogLineResponse{}, nil
	}
	end := min(start+count, totalMatches)
	indices := make([]int64, end-start)
	copy(indices, tab.MatchedLines[start:end])
	hits := tab.Hits
	idx := tab.Indexer
	tab.mu.RUnlock()

	resp := make([]LogLineResponse, 0, len(indices))
	n := len(indices)
	i := 0
	for i < n {
		// Grow a contiguous run [i, j) as far as consecutive line indices allow.
		j := i + 1
		for j < n && indices[j] == indices[j-1]+1 {
			j++
		}
		runLen := j - i
		if runLen >= 4 {
			// Dense enough: one bulk GetLines for the whole span.
			runStart := indices[i]
			items, err := idx.GetLines(runStart, int64(runLen))
			if err != nil {
				for k := i; k < j; k++ {
					lineIdx := indices[k]
					resp = append(resp, LogLineResponse{
						Index:   lineIdx,
						Content: fmt.Sprintf("<error reading line %d>", lineIdx),
						IsMatch: isHit(hits, lineIdx),
					})
				}
			} else {
				// GetLines returns items in ascending index order for the span
				// [runStart, runStart+runLen): a sequential cursor matches
				// them without a per-run map (H2). Only a tail truncation
				// (file shorter than the span) leaves later indices unserved,
				// and those fall back to the error placeholder exactly like a
				// map miss did.
				t := 0

				for k := i; k < j; k++ {
					lineIdx := indices[k]

					var content string
					if t < len(items) && items[t].Index == lineIdx {
						content = items[t].Content
						t++
					} else {
						content = fmt.Sprintf("<error reading line %d>", lineIdx)
					}

					resp = append(resp, LogLineResponse{
						Index:   lineIdx,
						Content: content,
						IsMatch: isHit(hits, lineIdx),
					})
				}
			}
		} else {
			for k := i; k < j; k++ {
				lineIdx := indices[k]
				content, err := idx.GetLine(lineIdx)
				if err != nil {
					content = fmt.Sprintf("<error reading line %d>", lineIdx)
				}
				resp = append(resp, LogLineResponse{
					Index:   lineIdx,
					Content: content,
					IsMatch: isHit(hits, lineIdx),
				})
			}
		}
		i = j
	}

	return resp, nil
}

// isHit reports whether a result row is a hit; nil hits means that all rows are.
func isHit(hits []int64, lineIdx int64) bool {
	if hits == nil {
		return true
	}

	_, ok := slices.BinarySearch(hits, lineIdx)

	return ok
}

// SetAutoScroll toggles live-tail auto-scroll for a tab (follow new lines as
// they arrive). Unknown tabs are ignored.
func (a *App) SetAutoScroll(tabID string, enabled bool) {
	a.mu.RLock()
	tab, exists := a.tabs[tabID]
	a.mu.RUnlock()

	if exists {
		tab.mu.Lock()
		tab.AutoScroll = enabled
		tab.mu.Unlock()
	}
}

// newTabID returns the runtime id for a new tab. When explicit is non-empty it
// is used verbatim — this is what lets RestoreTab keep the ids persisted in the
// session file, so the restored group membership and strip order still match.
func newTabID(prefix, explicit string) string {
	if explicit != "" {
		return explicit
	}

	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), tabIDSeq.Add(1))
}

// extractFilePathArgs scans process argv (os.Args) and returns those that refer
// to existing regular files. argv[0] (the binary) is skipped. This lets the OS
// "Open with" / file-association flow pass log paths straight to the app on launch.
func extractFilePathArgs(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	// os.Args[0] is the executable. Wails SecondInstanceData.Args is already
	// os.Args[1:] — use extractFilePathArgsIn for that payload.
	return extractFilePathArgsIn(args[1:], "")
}

// extractFilePathArgsIn returns existing regular-file paths from args.
// It does NOT skip args[0]: Wails SingleInstanceLock passes
// SecondInstanceData.Args as os.Args[1:] on Linux/Windows/macOS, so the first
// element is already a user argument (typically the file to open).
// Relative paths are resolved against workDir when it is non-empty.
func extractFilePathArgsIn(args []string, workDir string) []string {
	files := make([]string, 0, len(args))

	for _, a := range args {
		if a == "" || strings.HasPrefix(a, "-") {
			continue
		}

		path := a
		if workDir != "" {
			if !filepath.IsAbs(path) {
				path = filepath.Join(workDir, path)
			}
			if abs, err := filepath.Abs(path); err == nil {
				path = abs
			}
		}

		if info, err := os.Stat(path); err == nil && !info.IsDir() { //nolint:gosec // path sanitized above
			files = append(files, path)
		}
	}

	return files
}

// ValidateRegex checks a regular expression for validity and length (capped at
// 256 chars for ReDoS hardening). An empty pattern is valid. The result carries a
// human-readable error message for the UI.
func (a *App) ValidateRegex(pattern string) (RegexValidationResult, error) {
	if pattern == "" {
		return RegexValidationResult{IsValid: true}, nil
	}
	// security: bound regex complexity (ReDoS hardening) — see maxRegexLen.
	if len(pattern) > maxRegexLen {
		return RegexValidationResult{
			IsValid:      false,
			ErrorMessage: fmt.Sprintf("regular expression too long (max %d characters)", maxRegexLen),
		}, nil
	}

	_, compileErr := regexp.Compile(pattern)
	if compileErr != nil {
		return RegexValidationResult{ //nolint:nilerr // compileErr checked
			IsValid:      false,
			ErrorMessage: compileErr.Error(),
		}, nil
	}

	return RegexValidationResult{IsValid: true}, nil
}

// Level-marker needles, hoisted out of the per-line scan closure (M1):
// []byte("ERROR") & co. built inside the callback repeated the conversion for
// every line of the file, adding four throwaway slices per line to a pass that
// walks millions of them.
var (
	levelTokenError = []byte("ERROR")
	levelTokenFatal = []byte("FATAL")
	levelTokenPanic = []byte("PANIC")
	levelTokenWarn  = []byte("WARN")
)

const (
	// levelScanWindow bounds the per-line inspection to the conventional
	// placement of a level tag, so one pathological megabyte-long line costs
	// 160 bytes of matching instead of a megabyte.
	levelScanWindow = 160
	// levelStatsCancelStride is how many lines the counting pass processes
	// between context checks. A per-line ctx.Err() would put an atomic load in
	// the hot loop; a stride keeps the loop clean while still abandoning the
	// pass promptly when the app shuts down.
	levelStatsCancelStride = 4096
	// levelStatsMaxAttempts bounds how often a counting pass restarts because
	// the file rotated underneath it. A rebuild invalidates every line index the
	// pass had counted, so the partial counts must be dropped and the pass
	// restarted rather than retried in place.
	levelStatsMaxAttempts = 8
)

// GetLevelStats counts log-level markers (E: ERROR/FATAL/PANIC, W: WARN) in the
// active tab's file. Detection is a case-sensitive token check over the first
// levelScanWindow bytes of each line — the conventional placement of level tags.
//
// The count is cached per tab and extended incrementally (M4): the UI refreshes
// level stats on every tail update, and re-counting the whole file each time made
// a tailed multi-GB log re-read gigabytes per refresh while the caller awaited it.
// Only lines appended since the previous call are scanned; a rotation (detected
// via the indexer generation) drops the cache and recounts. Concurrent calls for
// one tab are serialized, so a burst of refreshes waits for the in-flight pass and
// then reads its result instead of starting a second full scan. The pass also
// honors the app context, so a shutdown does not leave a full-file scan running.
//
// The indexer counts levels while it builds the index and keeps a cumulative
// snapshot every 1000 lines, so only the lines after the last one are read here.
func (a *App) GetLevelStats(tabID string) (map[string]int64, error) {
	a.mu.RLock()
	tab, exists := a.tabs[tabID]
	a.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
	}

	ctx := a.ctx
	if ctx == nil {
		// Not started through the Wails lifecycle (tests, headless use).
		ctx = context.Background()
	}

	// A dedicated mutex, not tab.mu: the counting pass must not block renames,
	// closes or the tail poller's bookkeeping for its whole duration.
	tab.statsMu.Lock()
	defer tab.statsMu.Unlock()

	for range levelStatsMaxAttempts {
		// Generation first, so that a rebuild in between is caught below.
		gen := tab.Indexer.Generation()
		at := tab.Indexer.Extent()
		total := at.Complete // a line that can still grow is not cached

		counted := tab.levels
		// A generation bump means the table was rebuilt, so every line the cache
		// counted now denotes different content; a total below what we already
		// counted means the same for a shrink we have not been told about yet.
		if counted.gen != gen || counted.scanned > total {
			counted = levelStats{gen: gen}
		}

		for _, lc := range slices.Backward(tab.Indexer.GetLevelCounts()) {
			if lc.LineIndex > total {
				continue // indexed after total was read
			}

			if lc.LineIndex > counted.scanned {
				counted = levelStats{gen: gen, scanned: lc.LineIndex, errors: lc.Errors, warns: lc.Warns}
			}

			break
		}

		if counted.scanned < total {
			errs, warns, scanned, err := countLevelMarkers(ctx, tab.Indexer, counted.scanned, total-counted.scanned)
			if errors.Is(err, indexer.ErrIndexRebuilt) {
				continue
			}

			if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}

			counted.errors += errs
			counted.warns += warns
			counted.scanned = scanned
		}

		if tab.Indexer.Generation() != gen {
			continue
		}

		tab.levels = counted

		if at.Lines > at.Complete {
			errs, warns, _, err := countLevelMarkers(ctx, tab.Indexer, at.Complete, 1)
			if errors.Is(err, indexer.ErrIndexRebuilt) {
				continue
			}

			if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}

			counted.errors += errs
			counted.warns += warns
		}

		return map[string]int64{"E": counted.errors, "W": counted.warns}, nil
	}

	return nil, fmt.Errorf("level stats for tab %s: %w", tabID, indexer.ErrIndexRebuilt)
}

// countLevelMarkers counts level markers over the lines [start, start+count) and
// returns the counts together with the exclusive line index it got through, so a
// cancelled pass can be resumed from where it stopped. On a read failure it
// reports no progress: the caller must not fold half a span into a cached count
// it cannot verify.
func countLevelMarkers(ctx context.Context, idx *indexer.FileIndexer, start, count int64) (errs, warns, scannedTo int64, err error) {
	scannedTo = start
	if ctx.Err() != nil {
		return 0, 0, start, ctx.Err()
	}

	seen := int64(0)
	cancelled := false

	// ScanLines, not ScanLinesRetry: a transparent restart would replay lines
	// that were already added to errs/warns and double-count them. The caller
	// restarts instead, from a zeroed base.
	if serr := idx.ScanLines(start, count, func(i int64, line []byte) bool {
		seen++
		if seen%levelStatsCancelStride == 0 && ctx.Err() != nil {
			cancelled = true
			return false
		}
		window := line
		if len(window) > levelScanWindow {
			window = window[:levelScanWindow]
		}
		switch {
		case bytes.Contains(window, levelTokenError),
			bytes.Contains(window, levelTokenFatal),
			bytes.Contains(window, levelTokenPanic):
			errs++
		case bytes.Contains(window, levelTokenWarn):
			warns++
		}
		scannedTo = i + 1
		return true
	}); serr != nil {
		return 0, 0, start, serr
	}

	if cancelled {
		return errs, warns, scannedTo, ctx.Err()
	}

	return errs, warns, scannedTo, nil
}
