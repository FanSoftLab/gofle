// Package search provides a parallel search engine over an indexed log file.
//
// SearchEngine fans a line range across a worker pool (up to runtime.NumCPU
// goroutines) and merges the matched-line indices back in order. It supports
// substring and regex matching, case sensitivity, and invert-match, and is
// safe for concurrent use from the tail poller and the UI.
package search

import (
	"GoFLE/pkg/indexer"
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// reCacheEntry pairs a compiled matcher with the time it was cached, so entries
// can be expired by TTL (M1) in addition to the count-based LRU eviction.
type reCacheEntry struct {
	match    func([]byte) bool // regexMatcher, with the DFA states it has built
	cachedAt time.Time
}

// SearchOptions configures one search: the query, whether it is a regex, whether matching is case-sensitive, and whether matches are inverted.
type SearchOptions struct {
	Query string `json:"query"`
	// SecondaryQuery, when non-empty, narrows the result set with AND
	// semantics: a line counts only if it matches BOTH Query (after
	// InvertMatch) and SecondaryQuery. Flags IsRegex/CaseSensitive apply to
	// both patterns.
	SecondaryQuery string `json:"secondary_query,omitempty"`
	// SecondaryMode is "and" (default) or "or" for combining primary and secondary.
	SecondaryMode string `json:"secondary_mode,omitempty"`
	IsRegex       bool   `json:"is_regex"`
	CaseSensitive bool   `json:"case_sensitive"`
	InvertMatch   bool   `json:"invert_match"`

	// --- Advanced filters (optional; empty = disabled) ---

	// ExcludePatterns drop lines that match any pattern (after primary/secondary).
	ExcludePatterns []string `json:"exclude_patterns,omitempty"`
	ExcludeIsRegex  bool     `json:"exclude_is_regex,omitempty"`

	// NearbyQuery requires another pattern within NearbyWindow lines.
	// NearbyMode: "before" | "after" | "either" (default either).
	NearbyQuery  string `json:"nearby_query,omitempty"`
	NearbyMode   string `json:"nearby_mode,omitempty"`
	NearbyWindow int    `json:"nearby_window,omitempty"`

	// Levels keeps only lines whose content looks like one of ERROR/WARN/INFO/DEBUG/OTHER.
	Levels []string `json:"levels,omitempty"`

	// LineStart/LineEnd limit the primary scan to [LineStart, LineEnd).
	// Zero LineEnd means "until EOF". LineStart is 0-based.
	LineStart int64 `json:"line_start,omitempty"`
	LineEnd   int64 `json:"line_end,omitempty"`

	// TimeFrom/TimeTo are inclusive wall-clock bounds (RFC3339 or "2006-01-02 15:04:05").
	// Lines without a parseable timestamp are kept unless TimeRequireStamp is set.
	TimeFrom         string `json:"time_from,omitempty"`
	TimeTo           string `json:"time_to,omitempty"`
	TimeRequireStamp bool   `json:"time_require_stamp,omitempty"`

	// MatchAll returns every line in the search range without content matching
	// (used for empty primary + advanced post-filters).
	MatchAll bool `json:"match_all,omitempty"`

	// ContextBefore / ContextAfter expand each match with neighboring lines in results.
	ContextBefore int `json:"context_before,omitempty"`
	ContextAfter  int `json:"context_after,omitempty"`
}

// Options is an alias for SearchOptions.
type Options = SearchOptions

// SearchEngine runs parallel, chunked searches over a bound FileIndexer. It
// is stateless with respect to search results: every Search/SearchRange call
// returns a freshly allocated, caller-owned slice and retains nothing, so the
// engine never pins a second copy of potentially huge match sets (F1). The
// only shared mutable state is the compiled-regex cache below.
type SearchEngine struct {
	indexer *indexer.FileIndexer

	// mu guards reCache, which after result-retention removal (F1) is the
	// engine's single shared mutable field. It is held only for the small
	// cache lookup/insert critical sections inside getCachedRegex/
	// putCachedRegex — never across the seconds-long worker-pool scan — so
	// concurrent searches on one engine (UI + tail poller) no longer
	// serialize behind a full-search-duration lock (F2).
	mu sync.Mutex

	// reCache is an LRU cache for compiled regexes. The key is the raw query
	// pattern string (with (?i) prefix for case-insensitive). This prevents
	// recompiling the same regex on every search invocation, which is the
	// single most costly CPU operation in the search path. Entries expire by
	// TTL (reCacheTTL) as well as by the count cap, so a long-running session
	// that sweeps many distinct patterns cannot accumulate stale entries
	// indefinitely (M1).
	reCache map[string]reCacheEntry
	// reCacheMaxSize limits the number of cached regexes to prevent memory
	// growth. When the cache is full, the least-recently-inserted entry is evicted.
	reCacheMaxSize int
	// reCacheTTL is how long a compiled regex stays usable before it is evicted
	// on next access. It bounds memory under sustained, varying search traffic.
	reCacheTTL time.Duration
}

// defaultReCacheTTL bounds regex-cache lifetime (M1). A 5-minute window keeps
// interactive re-searches fast while preventing long-lived sessions from
// pinning patterns that are no longer used.
const defaultReCacheTTL = 5 * time.Minute

// NewSearchEngine creates a search engine bound to a FileIndexer. The engine
// retains no search results; callers own the returned match slices.
func NewSearchEngine(idx *indexer.FileIndexer) *SearchEngine {
	return &SearchEngine{
		indexer:        idx,
		reCache:        make(map[string]reCacheEntry),
		reCacheMaxSize: 16,
		reCacheTTL:     defaultReCacheTTL,
	}
}

// Search runs a full search over the entire index.
// It is a convenience wrapper around SearchWithContext with a background context.
//
// Parameters:
//   - opts: SearchOptions containing the query, regex flag, case sensitivity, and invert match.
//
// Returns a slice of matched line indices (0-based), or an error if the query is invalid.
//
// Play: https://go.dev/play/p/SEARCH_SEARCH
//
// Example:
//
//	idx, _ := indexer.NewFileIndexer("app.log")
//	se := search.NewSearchEngine(idx)
//	matches, _ := se.Search(search.SearchOptions{Query: "ERROR"})
//	fmt.Printf("Found %d matches\n", len(matches))
func (se *SearchEngine) Search(opts SearchOptions) ([]int64, error) {
	return se.SearchWithContext(context.Background(), opts)
}

// SearchWithContext runs a full search over the entire index and returns the
// matched line indices as a freshly allocated, caller-owned slice. The engine
// stores nothing, so concurrent searches cannot corrupt each other's results.
// Cancellation is checked between chunks via ctx; a single-chunk range is not interruptible mid-scan.
//
// Parameters:
//   - ctx: Context for cancellation. Checked between chunks.
//   - opts: SearchOptions containing the query, regex flag, case sensitivity, and invert match.
//
// Returns a slice of matched line indices (0-based), or an error if the query is invalid or context is cancelled.
//
// Example:
//
//	idx, _ := indexer.NewFileIndexer("app.log")
//	se := search.NewSearchEngine(idx)
//	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
//	defer cancel()
//	matches, _ := se.SearchWithContext(ctx, search.SearchOptions{Query: "ERROR", CaseSensitive: true})
func (se *SearchEngine) SearchWithContext(ctx context.Context, opts SearchOptions) ([]int64, error) {
	return se.matchRange(ctx, opts, 0, se.indexer.TotalLines(), nil)
}

// SearchWithProgress is SearchWithContext plus an optional progress callback
// invoked with the running match count as each chunk completes (unordered
// arrival; count is cumulative over finished chunks). onProgress may be nil.
func (se *SearchEngine) SearchWithProgress(ctx context.Context, opts SearchOptions, onProgress func(int64)) ([]int64, error) {
	return se.matchRange(ctx, opts, 0, se.indexer.TotalLines(), onProgress)
}

// SearchRange searches only the half-open line range [start, end) and returns
// the matched indices. Like SearchWithContext it is stateless — nothing is
// stored on the engine — which makes it safe to run concurrently with a full
// search while incrementally extending results for a tailed file
// (see app.pollFileUpdates).
// Cancellation is checked between chunks via ctx; a single-chunk range is not interruptible mid-scan.
//
// Parameters:
//   - ctx: Context for cancellation. Checked between chunks.
//   - opts: SearchOptions containing the query, regex flag, case sensitivity, and invert match.
//   - start: The 0-based index of the first line to search (inclusive).
//   - end: The 0-based index of the line after the last line to search (exclusive).
//
// Returns a slice of matched line indices within [start, end), or an error if the query is invalid or context is cancelled.
func (se *SearchEngine) SearchRange(ctx context.Context, opts SearchOptions, start, end int64) ([]int64, error) {
	return se.matchRange(ctx, opts, start, end, nil)
}

// SearchRangeWithProgress is SearchRange with the progress callback of
// SearchWithProgress.
func (se *SearchEngine) SearchRangeWithProgress(ctx context.Context, opts SearchOptions, start, end int64, onProgress func(int64)) ([]int64, error) {
	return se.matchRange(ctx, opts, start, end, onProgress)
}

// regexPattern turns a user query into the pattern that is actually compiled:
// case-insensitive searches get the (?i) prefix. It is also the cache key, so
// the same text searched with and without the case flag maps to two distinct
// entries instead of colliding on one (M6).
func regexPattern(query string, caseSensitive bool) string {
	if caseSensitive {
		return query
	}

	return "(?i)" + query
}

// compileCached returns the regex matcher for an already-prepared pattern
// (see regexPattern), compiling and caching it on a miss. The cache lock is
// taken only inside the get/put helpers, never across compilation or scanning.
func (se *SearchEngine) compileCached(pattern string) (func([]byte) bool, error) {
	if match := se.getCachedRegex(pattern); match != nil {
		return match, nil
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}

	match := regexMatcher(re, pattern)
	se.putCachedRegex(pattern, match)

	return match, nil
}

// getCachedRegex returns the cached matcher for pattern, or nil when
// absent or expired past reCacheTTL. The lock is held only for this map
// access, never across scanning or compilation (F2).
func (se *SearchEngine) getCachedRegex(pattern string) func([]byte) bool {
	now := time.Now()

	se.mu.Lock()
	defer se.mu.Unlock()

	entry, exists := se.reCache[pattern]
	if !exists {
		return nil
	}
	// Aged entries are dropped on access rather than swept: no goroutine has
	// to keep time for the cache.
	if now.Sub(entry.cachedAt) > se.reCacheTTL {
		delete(se.reCache, pattern)
		return nil
	}

	return entry.match
}

// putCachedRegex inserts a new matcher into the cache. It
// lazy-initializes a zero-value engine's map (nil map write would panic) and
// evicts the first (least-recently-inserted) entry when at capacity. Like
// getCachedRegex, the critical section is just the map mutation.
func (se *SearchEngine) putCachedRegex(pattern string, match func([]byte) bool) {
	se.mu.Lock()
	defer se.mu.Unlock()

	if se.reCache == nil {
		se.reCache = make(map[string]reCacheEntry)
	}

	if len(se.reCache) >= se.reCacheMaxSize {
		for key := range se.reCache {
			delete(se.reCache, key)
			break
		}
	}

	se.reCache[pattern] = reCacheEntry{match: match, cachedAt: time.Now()}
}

type chunkResult struct {
	seq int
	// matches are offsets from the first line of the chunk: 2 bytes instead of 8
	// for each match while the full result is put together.
	matches []uint16
	err     error
}

// SearchResult contains the results of a search, optionally including level counts.
type SearchResult struct {
	Matches    []int64
	ErrorCount int64
	WarnCount  int64
}

// SearchWithLevelCounts runs a search and simultaneously counts log level markers
// (ERROR/FATAL/PANIC = E, WARN = W) in the scanned range. This fuses the search
// pass and level stats pass into a single ScanLines call, avoiding a full-file
// re-read when both are needed (e.g., UI showing search results + level badges).
//
// Parameters:
//   - ctx: Context for cancellation. Checked between chunks.
//   - opts: SearchOptions containing the query, regex flag, case sensitivity, and invert match.
//
// Returns a SearchResult containing matched line indices, error count, and warn count, or an error if the query is invalid or context is cancelled.
func (se *SearchEngine) SearchWithLevelCounts(ctx context.Context, opts SearchOptions) (SearchResult, error) {
	if opts.Query == "" {
		return SearchResult{Matches: []int64{}}, nil
	}

	totalLines := se.indexer.TotalLines()
	if totalLines == 0 {
		return SearchResult{Matches: []int64{}}, nil
	}

	// Run the search with level counting enabled
	matches, errCount, warnCount, err := se.matchRangeWithLevels(ctx, opts, 0, totalLines)
	return SearchResult{
		Matches:    matches,
		ErrorCount: errCount,
		WarnCount:  warnCount,
	}, err
}

// matchRangeWithLevels runs a search over [start, end) and simultaneously
// counts log level markers. It returns matches, error count, warn count, and error.
func (se *SearchEngine) matchRangeWithLevels(ctx context.Context, opts SearchOptions, start, end int64) (matches []int64, errCount, warnCount int64, err error) {
	if opts.Query == "" {
		return []int64{}, 0, 0, nil
	}

	totalLines := se.indexer.TotalLines()
	if end > totalLines {
		end = totalLines
	}

	if start < 0 || start >= end {
		return []int64{}, 0, 0, nil
	}

	var reMatch func([]byte) bool

	if opts.IsRegex {
		pattern := regexPattern(opts.Query, opts.CaseSensitive)
		compiled, err := se.compileCached(pattern)
		if err != nil {
			return nil, 0, 0, fmt.Errorf("invalid regular expression: %w", err)
		}

		reMatch = compiled
	}

	queryLower := strings.ToLower(opts.Query)
	queryIsASCII := isASCII(opts.Query)

	queryBytes := []byte(opts.Query)
	queryLowerBytes := []byte(queryLower)
	var queryFold *foldRuneMatcher

	secMatch, err := se.buildSecondaryMatcher(opts)
	if err != nil {
		return nil, 0, 0, err
	}

	if !opts.IsRegex && !opts.CaseSensitive && !queryIsASCII {
		queryFold = newFoldRuneMatcher([]rune(queryLower))
	}

	chunkSize := int64(3000)
	numChunks := (end - start + chunkSize - 1) / chunkSize
	numWorkers := 1
	if end-start > chunkSize {
		numWorkers = max(runtime.NumCPU(), 1)
	}

	type chunkResultWithLevels struct {
		seq       int
		matches   []int64
		errCount  int64
		warnCount int64
		err       error
	}

	jobs := make(chan int64, numChunks)
	results := make(chan chunkResultWithLevels, numChunks)

	for i := start; i < end; i += chunkSize {
		jobs <- i
	}

	close(jobs)

	var wg sync.WaitGroup
	for range numWorkers {
		wg.Go(func() {
			defer func() {
				if r := recover(); r != nil {
					results <- chunkResultWithLevels{err: fmt.Errorf("search worker panicked: %v", r)}
				}
			}()

			for startIdx := range jobs {
				qseq := int((startIdx - start) / chunkSize)

				select {
				case <-ctx.Done():
					results <- chunkResultWithLevels{seq: qseq, err: ctx.Err()}
					return
				default:
				}

				count := min(chunkSize, end-startIdx)

				localMatches := make([]int64, 0, min(int(count), 64))
				localErrCount := int64(0)
				localWarnCount := int64(0)

				err := se.indexer.ScanLinesRetry(startIdx, count, func(idx int64, content []byte) bool {
					if idx == startIdx { // first pass, or a restart after a rebuild
						localMatches = localMatches[:0]
						localErrCount, localWarnCount = 0, 0
					}

					var isMatch bool

					switch {
					case opts.IsRegex:
						isMatch = reMatch(content)
					case opts.CaseSensitive:
						isMatch = bytes.Contains(content, queryBytes)
					case queryIsASCII:
						isMatch = containsFoldASCIIBytes(content, queryLowerBytes)
					default:
						isMatch = queryFold.contains(content)
					}

					if opts.InvertMatch {
						isMatch = !isMatch
					}

					if isMatch && secMatch != nil {
						isMatch = secMatch(content)
					}

					if isMatch {
						localMatches = append(localMatches, idx)
					}

					// Count level markers in the first levelScanWindow bytes
					window := content
					if len(window) > 160 { // levelScanWindow from indexer
						window = window[:160]
					}
					if bytes.Contains(window, []byte("ERROR")) ||
						bytes.Contains(window, []byte("FATAL")) ||
						bytes.Contains(window, []byte("PANIC")) {
						localErrCount++
					} else if bytes.Contains(window, []byte("WARN")) {
						localWarnCount++
					}

					return true
				})
				if err != nil {
					results <- chunkResultWithLevels{seq: qseq, err: err}
					return
				}

				results <- chunkResultWithLevels{
					seq:       qseq,
					matches:   localMatches,
					errCount:  localErrCount,
					warnCount: localWarnCount,
				}
			}
		})
	}

	wg.Wait()
	close(results)

	ordered := make([][]int64, numChunks)
	var totalMatches int
	var totalErrCount, totalWarnCount int64
	var errs []error
	var canceled bool

	for res := range results {
		if res.err != nil {
			if errors.Is(res.err, context.Canceled) || errors.Is(res.err, context.DeadlineExceeded) {
				canceled = true
				continue
			}
			errs = append(errs, res.err)
			continue
		}

		ordered[res.seq] = res.matches
		totalMatches += len(res.matches)
		totalErrCount += res.errCount
		totalWarnCount += res.warnCount
	}

	if canceled {
		return nil, 0, 0, fmt.Errorf("search canceled: %w", context.Canceled)
	}

	if len(errs) > 0 {
		return nil, 0, 0, errors.Join(errs...)
	}

	matches = slices.Concat(ordered...)
	return matches, totalErrCount, totalWarnCount, nil
}

// matchRange runs a goroutine-pooled, chunked scan over [start, end) of the indexer, applies opts, and returns matched indices in ascending order. It honors ctx cancellation between chunks (not mid-chunk), caches compiled regexes, and does not store the result on the engine.
func (se *SearchEngine) matchRange(ctx context.Context, opts SearchOptions, start, end int64, onProgress func(int64)) ([]int64, error) { //nolint:gocyclo,funlen // chunked pooled scan over the index is inherently branchy
	if opts.Query == "" && !opts.MatchAll {
		return []int64{}, nil
	}

	totalLines := se.indexer.TotalLines()
	if end > totalLines {
		end = totalLines
	}

	if start < 0 || start >= end {
		return []int64{}, nil
	}

	// Fast path: materialize every line index in range (no content I/O).
	// Skip when secondary is set — need per-line AND/OR evaluation.
	if opts.MatchAll && opts.SecondaryQuery == "" {
		n := end - start
		out := make([]int64, n)
		for i := range n {
			out[i] = start + i
		}
		if onProgress != nil {
			onProgress(n)
		}
		return out, nil
	}

	var reMatch func([]byte) bool

	if opts.IsRegex {
		// LRU + TTL cache (M1): the lock is held only inside the cache
		// helpers, so compilation and scanning run without it (F2). The
		// literal prefilter (prefilter.go) skips the regex on lines that
		// cannot match.
		pattern := regexPattern(opts.Query, opts.CaseSensitive)
		compiled, err := se.compileCached(pattern)
		if err != nil {
			return nil, fmt.Errorf("invalid regular expression: %w", err)
		}

		reMatch = compiled
	}

	queryLower := strings.ToLower(opts.Query)
	// When the query is pure ASCII we can do a case-insensitive substring test
	// without allocating a lowered copy of every line (the dominant cost of a
	// full-file case-insensitive search). Non-ASCII queries take the rune-wise
	// fold compare so Unicode folding semantics are preserved exactly.
	queryIsASCII := isASCII(opts.Query)

	// Hoist the needle conversions out of the per-line closure (O1): the query
	// never changes during a search, so converting it to a byte slice once —
	// instead of []byte(opts.Query)/[]byte(queryLower) on every line — removes
	// ~one allocation per scanned line (~10M on a full 10M-line search).
	queryBytes := []byte(opts.Query)
	queryLowerBytes := []byte(queryLower)
	// Rune-wise fold path needs the query as pre-lowered runes; decoding them
	// once here keeps the per-line compare fully allocation-free (F3).
	var queryFold *foldRuneMatcher
	// Secondary (AND) matcher, built once per search via the shared builder so
	// its semantics exactly match FilterLines' refine path (M6). Returns nil
	// when there is no secondary query, matching the previous inlined behavior.
	secMatch, err := se.buildSecondaryMatcher(opts)
	if err != nil {
		return nil, err
	}

	if !opts.IsRegex && !opts.CaseSensitive && !queryIsASCII {
		queryFold = newFoldRuneMatcher([]rune(queryLower))
	}

	chunkSize := int64(3000) // below 1<<16, see chunkResult.matches
	numChunks := (end - start + chunkSize - 1) / chunkSize
	// Spawning NumCPU goroutines only pays off for a large range. The 500ms
	// tail poll re-searches a single new chunk, so a full worker pool would
	// leave N-1 goroutines idle and immediately exiting — gate parallelism
	// behind a multi-chunk range.
	numWorkers := 1
	if end-start > chunkSize {
		numWorkers = max(runtime.NumCPU(), 1)
	}

	jobs := make(chan int64, numChunks)
	results := make(chan chunkResult, numChunks)

	for i := start; i < end; i += chunkSize {
		jobs <- i
	}

	close(jobs)

	var wg sync.WaitGroup
	for range numWorkers {
		wg.Go(func() {
			// A panicking worker must not take down the whole process: convert
			// the panic into the chunk's error path. seq is unknown at recover
			// time, so it stays unset — the drain below only reads seq for
			// non-error results.
			defer func() {
				if r := recover(); r != nil {
					results <- chunkResult{err: fmt.Errorf("search worker panicked: %v", r)}
				}
			}()

			// Reused by every chunk of this worker; the result gets an exact copy.
			localMatches := make([]uint16, 0, chunkSize)

			for startIdx := range jobs {
				qseq := int((startIdx - start) / chunkSize)

				select {
				case <-ctx.Done():
					results <- chunkResult{seq: qseq, err: ctx.Err()}
					return
				default:
				}

				count := min(chunkSize, end-startIdx)

				// ScanLines reads the whole searched range in a single ReadAt and
				// hands each line to fn as a []byte, so the match test runs
				// allocation-free on the (common) non-matching lines — previously
				// GetLines allocated a string per line (one per search hit too).
				err := se.indexer.ScanLinesRetry(startIdx, count, func(idx int64, content []byte) bool {
					if idx == startIdx { // first pass, or a restart after a rebuild
						localMatches = localMatches[:0]
					}

					var isMatch bool
					if opts.IsRegex { //nolint:gocritic // distinct boolean flags; a switch is not applicable
						isMatch = reMatch(content)
					} else if opts.CaseSensitive {
						isMatch = bytes.Contains(content, queryBytes)
					} else if queryIsASCII {
						isMatch = containsFoldASCIIBytes(content, queryLowerBytes)
					} else {
						isMatch = queryFold.contains(content)
					}

					if opts.MatchAll {
						isMatch = true
					}
					if opts.InvertMatch {
						isMatch = !isMatch
					}
					// Secondary combines with primary: AND (narrow) or OR (union on same line).
					if secMatch != nil {
						secHit := secMatch(content)
						if strings.EqualFold(opts.SecondaryMode, "or") {
							isMatch = isMatch || secHit
						} else if isMatch {
							isMatch = secHit
						}
					}

					if isMatch {
						localMatches = append(localMatches, uint16(idx-startIdx)) //nolint:gosec // below chunkSize
					}

					return true
				})
				if err != nil {
					results <- chunkResult{seq: qseq, err: err}
					return
				}

				results <- chunkResult{seq: qseq, matches: slices.Clone(localMatches)}
			}
		})
	}

	// Close in the background so the loop below sees chunks as they finish and
	// progress is reported during the scan, not after it.
	go func() {
		wg.Wait()
		close(results)
	}()

	// Chunks are disjoint, internally ascending, and emitted in increasing
	// startIdx order, so indexing each result by its chunk ordinal and
	// concatenating yields a globally sorted, de-duplicated result with no map
	// and no O(range) resort pass.
	ordered := make([][]uint16, numChunks)

	var (
		totalMatches int
		errs         []error
		canceled     bool
	)

	for res := range results {
		if res.err != nil {
			if errors.Is(res.err, context.Canceled) || errors.Is(res.err, context.DeadlineExceeded) {
				canceled = true
				continue
			}
			// Collect every worker failure: returning on the first one used to
			// discard the rest and made identical retries look flaky.
			errs = append(errs, res.err)

			continue
		}

		ordered[res.seq] = res.matches
		totalMatches += len(res.matches)
		if onProgress != nil {
			onProgress(int64(totalMatches))
		}
	}

	// A canceled search must not masquerade as a completed partial result:
	// callers present (matches, nil) as truth, so cancellation is surfaced.
	if canceled {
		return nil, fmt.Errorf("search canceled: %w", context.Canceled)
	}

	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}

	matches := make([]int64, 0, totalMatches)
	for seq, chunk := range ordered {
		first := start + int64(seq)*chunkSize
		for _, m := range chunk {
			matches = append(matches, first+int64(m))
		}
	}

	return matches, nil
}

// buildSecondaryMatcher compiles the SecondaryQuery of opts into a fast
// []byte predicate, mirroring exactly the AND-filter logic used inside
// matchRange. It is shared so FilterLines (refine) and matchRange (full scan)
// apply the identical semantics (M6).
func (se *SearchEngine) buildSecondaryMatcher(opts SearchOptions) (func([]byte) bool, error) {
	if opts.SecondaryQuery == "" {
		return nil, nil
	}

	switch {
	case opts.IsRegex:
		pattern := regexPattern(opts.SecondaryQuery, opts.CaseSensitive)
		compiled, err := se.compileCached(pattern)
		if err != nil {
			return nil, fmt.Errorf("invalid secondary regular expression: %w", err)
		}

		return compiled, nil
	case opts.CaseSensitive:
		q2 := []byte(opts.SecondaryQuery)
		return func(c []byte) bool { return bytes.Contains(c, q2) }, nil
	default:
		lower2 := strings.ToLower(opts.SecondaryQuery)
		b2 := []byte(lower2)
		f2 := newFoldRuneMatcher([]rune(lower2))
		a2 := isASCII(opts.SecondaryQuery)

		return func(c []byte) bool {
			if a2 {
				return containsFoldASCIIBytes(c, b2)
			}

			return f2.contains(c)
		}, nil
	}
}

// FilterLines returns the subset of lines whose content matches opts.SecondaryQuery,
// honoring opts.IsRegex/CaseSensitive. It is used to refine an existing match set
// when only the AND-filter (filter-in-filter) changed, turning an O(totalLines)
// full-file rescan into an O(matches) pass (H2). With an empty SecondaryQuery it
// returns a clone of lines unchanged.
//
// Parameters:
//   - ctx: Context for cancellation (currently unused but kept for API consistency).
//   - opts: SearchOptions containing SecondaryQuery, IsRegex, and CaseSensitive.
//   - lines: A slice of line indices to filter.
//
// Returns a filtered slice of line indices, or an error if SecondaryQuery is invalid.
func (se *SearchEngine) FilterLines(ctx context.Context, opts SearchOptions, lines []int64) ([]int64, error) {
	if opts.SecondaryQuery == "" {
		return slices.Clone(lines), nil
	}

	secMatch, err := se.buildSecondaryMatcher(opts)
	if err != nil {
		return nil, err
	}

	return se.filterByRuns(ctx, secMatch, lines)
}

// spanMaxGap: a read span in filterByRuns may bridge up to this many
// unlisted lines between two listed ones; reading a few extra lines is far
// cheaper than a pread per line. ScanLines bounds its own read buffer, so the
// span length needs no cap.
const spanMaxGap = 16

// filterByRuns returns the lines (ascending) whose content satisfies keep.
//
// (S1) It walks the list in spans and bulk-reads each span with one
// ScanLines pass instead of one pread-per-line GetLineBytes: refining a
// 1M-match result used to issue 1M single-line preads, the same gap the
// export paths closed in round-1 C3 (measured ~15x there). A span may bridge
// small gaps of unlisted lines, which the callback skips. A span whose bulk
// pass fails falls back to per-line reads (filterFallback), so the old
// semantics hold: identical trimming, any unreadable line fails the filter.
func (se *SearchEngine) filterByRuns(ctx context.Context, keep func([]byte) bool, lines []int64) ([]int64, error) {
	out := make([]int64, 0, len(lines))

	i := 0
	for i < len(lines) {
		runEnd := i + 1
		for runEnd < len(lines) &&
			lines[runEnd] > lines[runEnd-1] &&
			lines[runEnd]-lines[runEnd-1] <= spanMaxGap {
			runEnd++
		}

		run := lines[i:runEnd]

		kept, serr := se.filterRun(ctx, keep, run, out)
		if serr == nil {
			out = kept
			i = runEnd

			continue
		}

		// Cancellation aborts outright; anything else (rotation rebuild,
		// transient read failure) falls back to per-line reads.
		if errors.Is(serr, context.Canceled) || errors.Is(serr, context.DeadlineExceeded) {
			return nil, serr
		}

		if ferr := se.filterFallback(ctx, keep, run, &out); ferr != nil {
			return nil, ferr
		}

		i = runEnd
	}

	return out, nil
}

// filterRun bulk-reads the span run[0]..run[len-1] with a single ScanLines
// pass and appends the listed lines that satisfy keep to out. Unlisted lines
// inside the span are skipped. The error is either the scan failure (caller
// falls back to per-line reads) or ctx.Err() when the pass stopped early on
// cancellation.
func (se *SearchEngine) filterRun(ctx context.Context, keep func([]byte) bool, run []int64, out []int64) ([]int64, error) {
	base := len(out)
	seen := 0
	next := 0 // index in run of the next listed line
	span := run[len(run)-1] - run[0] + 1

	serr := se.indexer.ScanLines(run[0], span, func(idx int64, content []byte) bool {
		if next >= len(run) || idx != run[next] {
			return true
		}
		next++
		seen++

		if seen&0xff == 0 {
			select {
			case <-ctx.Done():
				return false
			default:
			}
		}

		if keep(content) {
			out = append(out, idx)
		}

		return true
	})
	if serr != nil {
		return out[:base], serr
	}

	if ctxErr := ctx.Err(); ctxErr != nil && seen < len(run) {
		return out[:base], ctxErr
	}

	return out, nil
}

// filterFallback reads a run line by line after its bulk pass failed
// (e.g. it raced a rotation rebuild between spans) and appends matches to out.
// Any unreadable line fails the whole filter, matching the pre-S1 behavior.
func (se *SearchEngine) filterFallback(ctx context.Context, secMatch func([]byte) bool, run []int64, out *[]int64) error {
	for k, ln := range run {
		if k&0xff == 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
		}

		content, e := se.indexer.GetLineBytes(ln)
		if e != nil {
			return e
		}

		if secMatch(content) {
			*out = append(*out, ln)
		}
	}

	return nil
}

// isASCII reports whether s contains only ASCII bytes.
func isASCII(s string) bool {
	for i := range s {
		if s[i] >= 0x80 {
			return false
		}
	}

	return true
}

// containsFoldASCII reports whether s contains sub as a case-insensitive
// substring, without allocating. Both s and the already-lowercased sub are
// assumed ASCII; uppercase letters in s are folded to lower on the fly. This
// avoids the per-line strings.ToLower copy that dominates a full-file
// case-insensitive search over millions of lines.
func containsFoldASCII(s, sub string) bool {
	n, m := len(s), len(sub)
	if m == 0 {
		return true
	}

	if m > n {
		return false
	}

	for i := range n - m + 1 {
		ok := true

		for j := range m {
			c := s[i+j]
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}

			if c != sub[j] {
				ok = false
				break
			}
		}

		if ok {
			return true
		}
	}

	return false
}

// containsFoldASCIIBytes is the []byte twin of containsFoldASCII, used by the
// zero-copy ScanLines search path so matching never materializes a string for
// the (common) non-matching lines.
func containsFoldASCIIBytes(s, sub []byte) bool {
	return indexFoldASCII(s, sub) >= 0
}

// containsFoldRune is the non-ASCII counterpart of containsFoldASCIIBytes: it
// reports whether content contains queryLower as a case-insensitive substring,
// decoding content rune-by-rune and folding each rune with unicode.ToLower
// before comparison. queryLower must be pre-lowered (strings.ToLower) and
// pre-decoded by the caller once per search, so the per-line compare performs
// no allocation at all — replacing the old fallback's per-line
// bytes.Contains(bytes.ToLower(content), ...) copy (~1 alloc + ~line-length
// bytes per scanned line, i.e. millions of allocations on a full search).
//
// Semantics: equivalent to the replaced fallback for all inputs. Both sides
// apply the same simple unicode.ToLower mapping per rune; a lowered rune never
// merges with or splits into neighboring runes, and UTF-8 is self-synchronizing,
// so any encoded occurrence of queryLower inside ToLower(content) must start at
// a rune boundary — which is exactly where this compare looks. Invalid UTF-8
// bytes decode to utf8.RuneError on both sides (bytes.ToLower re-encodes them
// as U+FFFD), so they compare equal the same way. Honest caveat: this — like
// the code it replaces — implements simple case mapping, NOT full Unicode case
// folding: "ß" does not match "SS", and "İ" (U+0130) folds to plain "i" without
// its combining dot. Realistic log content (Cyrillic, Greek, accented Latin)
// folds identically under both.
func containsFoldRune(content []byte, queryLower []rune) bool {
	return newFoldRuneMatcher(queryLower).contains(content)
}

// foldRuneMatcher is containsFoldRune with the per-query work (anchor choice,
// its case variants) done once per search instead of once per line.
//
// The anchor is the query's rarest rune (runeRarity): a frequent first letter
// (Cyrillic "в", "п") yields a candidate in nearly every word.
//
// Candidate anchors: every rune r with unicode.ToLower(r) == anchor. They are
// the members of the anchor's simple-fold orbit that lower to it, plus U+0130
// (İ lowers to i but is outside i's orbit); at most 3 exist. Each is found
// with bytes.Index (SIMD) instead of decoding every rune.
type foldRuneMatcher struct {
	query []rune
	p     int // anchor position in query
	encs  [4][utf8.UTFMax]byte
	lens  [4]int
	n     int
	slow  bool // the query holds RuneError: decode every rune instead
}

func newFoldRuneMatcher(queryLower []rune) *foldRuneMatcher {
	f := &foldRuneMatcher{query: queryLower}
	if len(queryLower) == 0 {
		return f
	}

	// RuneError has no byte form to search for, and the backward check in
	// contains relies on every query rune being valid.
	best := 0
	for k, r := range queryLower {
		if r == utf8.RuneError {
			f.slow = true
			return f
		}
		if score := runeRarity(r); k == 0 || score < best {
			f.p, best = k, score
		}
	}

	anchor := queryLower[f.p]
	add := func(r rune) {
		if f.n < len(f.encs) {
			f.lens[f.n] = utf8.EncodeRune(f.encs[f.n][:], r)
			f.n++
		}
	}
	for r := anchor; ; {
		if unicode.ToLower(r) == anchor {
			add(r)
		}
		r = unicode.SimpleFold(r)
		if r == anchor {
			break
		}
	}
	if anchor == 'i' {
		add('\u0130')
	}

	return f
}

func (f *foldRuneMatcher) contains(content []byte) bool {
	if len(f.query) == 0 {
		return true
	}
	if f.slow {
		return containsFoldRuneSlow(content, f.query)
	}

	// next[k]: next occurrence of candidate k at or after i (-2 unknown,
	// -1 none left), kept until passed so a missing candidate is searched
	// for once, not once per hit of another candidate.
	next := [4]int{-2, -2, -2, -2}
	for i := 0; i < len(content); {
		pos, size := -1, 0
		for k := range f.n {
			if next[k] != -1 && next[k] < i {
				if j := bytes.Index(content[i:], f.encs[k][:f.lens[k]]); j < 0 {
					next[k] = -1
				} else {
					next[k] = i + j
				}
			}
			if next[k] >= 0 && (pos < 0 || next[k] < pos) {
				pos, size = next[k], f.lens[k]
			}
		}
		if pos < 0 {
			return false
		}
		// The candidate is a valid rune and so a rune boundary: its lead byte
		// is never a continuation byte. Decoding backwards from it gives the
		// same runes as decoding forwards whenever those runes are valid, and
		// an invalid rune never equals a (valid) query rune.
		if foldRuneAt(content[pos+size:], f.query[f.p+1:]) && foldRuneBefore(content[:pos], f.query[:f.p]) {
			return true
		}
		i = pos + size
	}

	return false
}

// foldRuneBefore reports whether content ends with the folded runes of want.
func foldRuneBefore(content []byte, want []rune) bool {
	end := len(content)
	for _, w := range slices.Backward(want) {
		if end == 0 {
			return false
		}

		r, size := utf8.DecodeLastRune(content[:end])
		if unicode.ToLower(r) != w {
			return false
		}

		end -= size
	}

	return true
}

// runeRarity ranks how common a lower-case rune is in log text: lower is
// rarer. Letters follow English and Ukrainian/Russian letter frequency;
// space, digits and log punctuation are the most common; anything else
// (other scripts, symbols) counts as rare.
func runeRarity(r rune) int {
	if r < 0x80 {
		return asciiRarity[r]
	}
	if i := strings.IndexRune(cyrillicByFrequency, r); i >= 0 {
		return 40 + utf8.RuneCountInString(cyrillicByFrequency[:i])
	}

	return 10
}

// cyrillicByFrequency lists Cyrillic letters from rarest to most common.
const cyrillicByFrequency = "ґїєъэщфцюшжхйчгбзьяымдукпслврітнеиао"

var asciiRarity = func() [128]int {
	var t [128]int
	for i := range t {
		t[i] = 20 // other punctuation
	}
	// Letters, rarest first.
	for i, c := range "zqxjkvbpygfwmucldrhsnioate" {
		t[c] = 40 + i
	}
	for c := '0'; c <= '9'; c++ {
		t[c] = 70
	}
	for _, c := range " .,:=-/_\t" {
		t[c] = 90
	}

	return t
}()

// containsFoldRuneSlow decodes and lowers every rune of content.
func containsFoldRuneSlow(content []byte, queryLower []rune) bool {
	first := queryLower[0]

	for i := 0; i < len(content); {
		r, size := utf8.DecodeRune(content[i:])
		if unicode.ToLower(r) == first && foldRuneAt(content[i+size:], queryLower[1:]) {
			return true
		}

		i += size
	}

	return false
}

// foldRuneAt reports whether content starts with the folded runes of want.
func foldRuneAt(content []byte, want []rune) bool {
	i := 0
	for _, w := range want {
		if i >= len(content) {
			return false
		}

		r, size := utf8.DecodeRune(content[i:])
		if unicode.ToLower(r) != w {
			return false
		}

		i += size
	}

	return true
}

// ApplyAdvancedFilters post-processes primary match line indices in a single
// pass where possible. Priority: low memory (no extra full-file structures) and
// few indexer reads (small line cache for nearby windows).
func (se *SearchEngine) ApplyAdvancedFilters(ctx context.Context, opts SearchOptions, lines []int64) ([]int64, error) {
	needExclude := len(opts.ExcludePatterns) > 0
	needLevels := len(opts.Levels) > 0
	needTime := opts.TimeFrom != "" || opts.TimeTo != ""
	needNearby := opts.NearbyQuery != ""
	if !needExclude && !needLevels && !needTime && !needNearby {
		return lines, nil
	}

	var excludeMatchers []func([]byte) bool
	if needExclude {
		for _, p := range opts.ExcludePatterns {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			m, err := se.buildSecondaryMatcher(SearchOptions{
				SecondaryQuery: p,
				IsRegex:        opts.ExcludeIsRegex,
				CaseSensitive:  opts.CaseSensitive,
			})
			if err != nil {
				return nil, fmt.Errorf("exclude pattern %q: %w", p, err)
			}
			excludeMatchers = append(excludeMatchers, m)
		}
		if len(excludeMatchers) == 0 {
			needExclude = false
		}
	}

	allowLevel := map[string]bool{}
	if needLevels {
		for _, l := range opts.Levels {
			allowLevel[strings.ToUpper(strings.TrimSpace(l))] = true
		}
	}

	var from, to time.Time
	if needTime {
		var err error
		if opts.TimeFrom != "" {
			from, err = parseFlexibleTime(opts.TimeFrom)
			if err != nil {
				return nil, fmt.Errorf("time_from: %w", err)
			}
		}
		if opts.TimeTo != "" {
			to, err = parseFlexibleTime(opts.TimeTo)
			if err != nil {
				return nil, fmt.Errorf("time_to: %w", err)
			}
		}
	}

	var nearbyMatch func([]byte) bool
	win := opts.NearbyWindow
	mode := strings.ToLower(strings.TrimSpace(opts.NearbyMode))
	if needNearby {
		if win <= 0 {
			win = 10
		}
		if win > 200 {
			win = 200 // hard cap — protects against pathological windows
		}
		if mode == "" {
			mode = "either"
		}
		var err error
		nearbyMatch, err = se.buildSecondaryMatcher(SearchOptions{
			SecondaryQuery: opts.NearbyQuery,
			IsRegex:        opts.IsRegex,
			CaseSensitive:  opts.CaseSensitive,
		})
		if err != nil {
			return nil, fmt.Errorf("nearby query: %w", err)
		}
	}

	// keepLine applies the per-line filters (exclude, level, time).
	keepLine := func(b []byte) bool {
		if needExclude {
			for _, m := range excludeMatchers {
				if m(b) {
					return false
				}
			}
		}

		if needLevels && !allowLevel[lineLevelBytes(b)] {
			return false
		}

		if needTime {
			ts, ok := parseLineTimeBytes(b)
			if !ok {
				return !opts.TimeRequireStamp
			}
			if !from.IsZero() && ts.Before(from) {
				return false
			}
			if !to.IsZero() && ts.After(to) {
				return false
			}
		}

		return true
	}

	if !needNearby {
		// Only the line itself is needed: read the list in spans.
		return se.filterByRuns(ctx, keepLine, lines)
	}

	return se.nearbyFilter(ctx, lines, keepLine, nearbyMatch, mode, int64(win))
}

// ExpandMatchesWithContext inserts neighboring line indices around each match.
// Order is preserved; duplicates are removed. before/after are clamped to [0, 50].
func ExpandMatchesWithContext(matches []int64, before, after int, totalLines int64) []int64 {
	if len(matches) == 0 || totalLines <= 0 {
		return matches
	}
	if before < 0 {
		before = 0
	}
	if after < 0 {
		after = 0
	}
	if before > 50 {
		before = 50
	}
	if after > 50 {
		after = 50
	}
	if before == 0 && after == 0 {
		return matches
	}

	// Matches arrive sorted ascending, so their context windows advance
	// monotonically: each window's end is >= the previous one's. A single
	// running watermark therefore dedupes overlapping windows exactly, which
	// replaces the old len(matches)*(before+after+1)-sized dedupe map — for
	// 1M matches with a 5+5 window that map preallocated ~88 MB for the map
	// plus ~88 MB for the output slice, transiently, on every search and
	// every live-tail tick.
	out := make([]int64, 0, len(matches))
	var lastEmitted int64 = -1

	for _, m := range matches {
		start := max(m-int64(before), 0)
		end := min(m+int64(after), totalLines-1)
		if start <= lastEmitted {
			start = lastEmitted + 1
		}

		for i := start; i <= end; i++ {
			out = append(out, i)
		}

		if end > lastEmitted {
			lastEmitted = end
		}
	}

	return out
}

// Pre-lowered fold needles for lineLevelBytes so the per-line level check is
// fully allocation-free: containsFoldASCIIBytes folds UPPERCASE bytes in the
// content on the fly while the needle stays a pre-lowered package-level
// literal (the compiler constant-folds []byte("literal"), so these cost no
// per-line allocation).
var (
	foldNeedleError    = []byte("error")
	foldNeedleFatal    = []byte("fatal")
	foldNeedleCritical = []byte("critical")
	foldNeedleWarn     = []byte("warn")
	foldNeedleInfo     = []byte("info")
	foldNeedleDebug    = []byte("debug")
	foldNeedleTrace    = []byte("trace")
)

// lineLevelBytes is the allocation-free []byte counterpart of lineLevel: it
// folds the first 200 bytes on the fly against pre-lowered needles instead of
// strings.ToLower-ing a copy of every filtered line (M2: one full-line
// allocation + copy per filtered line in ApplyAdvancedFilters before).
func lineLevelBytes(content []byte) string {
	u := content
	if len(u) > 200 {
		u = u[:200]
	}
	if containsFoldASCIIBytes(u, foldNeedleError) ||
		containsFoldASCIIBytes(u, foldNeedleFatal) ||
		containsFoldASCIIBytes(u, foldNeedleCritical) {
		return "ERROR"
	}
	if containsFoldASCIIBytes(u, foldNeedleWarn) {
		return "WARN"
	}
	if containsFoldASCIIBytes(u, foldNeedleInfo) {
		return "INFO"
	}
	if containsFoldASCIIBytes(u, foldNeedleDebug) || containsFoldASCIIBytes(u, foldNeedleTrace) {
		return "DEBUG"
	}
	return "OTHER"
}

// lineLevel is the string twin of lineLevelBytes, kept for existing callers.
func lineLevel(content string) string {
	return lineLevelBytes([]byte(content))
}

var timeLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05.000Z07:00",
	"2006-01-02 15:04:05.000",
	"2006-01-02 15:04:05",
	"2006/01/02 15:04:05",
	"Jan _2 15:04:05",
	"Jan 2 15:04:05",
}

func parseLineTime(content string) (time.Time, bool) {
	return parseLineTimeBytes([]byte(content))
}

// parseLineTimeBytes is the []byte twin of parseLineTime, used by the
// post-filter path so a filtered line is never copied into a string just to
// parse its timestamp. It splits at most the 40-byte prefix into up to three
// space-separated tokens manually (no strings.Fields slice), then tries the
// same candidates in the same order as before — token[0] first, then the
// 2-token and 3-token joins, each against every layout. The difference is
// laziness: the 2- and 3-token candidate strings are only built when the
// previous candidate failed, instead of always building all three.
func parseLineTimeBytes(content []byte) (time.Time, bool) {
	prefix := content
	if len(prefix) > 40 {
		prefix = prefix[:40]
	}

	var fields [3][]byte
	n := 0

	for i := 0; i < len(prefix) && n < 3; {
		for i < len(prefix) && (prefix[i] == ' ' || prefix[i] == '\t') {
			i++
		}

		if i >= len(prefix) {
			break
		}

		start := i
		for i < len(prefix) && prefix[i] != ' ' && prefix[i] != '\t' {
			i++
		}
		fields[n] = prefix[start:i]
		n++
	}

	if n == 0 {
		return time.Time{}, false
	}

	tryLayouts := func(c string) (time.Time, bool) {
		for _, layout := range timeLayouts {
			if t, err := time.Parse(layout, c); err == nil {
				return t, true
			}
		}

		return time.Time{}, false
	}

	if t, ok := tryLayouts(string(fields[0])); ok {
		return t, true
	}

	if n >= 2 {
		if t, ok := tryLayouts(string(fields[0]) + " " + string(fields[1])); ok {
			return t, true
		}
	}

	if n >= 3 {
		c := string(fields[0]) + " " + string(fields[1]) + " " + string(fields[2])
		if t, ok := tryLayouts(c); ok {
			return t, true
		}
	}

	return time.Time{}, false
}

func parseFlexibleTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("unrecognized time %q", s)
}
