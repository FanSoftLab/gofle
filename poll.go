package main

import (
	"errors"
	"log/slog"
	"os"
	"runtime/debug"
	"sync"
)

// pollSem limits how many tabs are polled at once.
var pollSem = make(chan struct{}, 8)

// pollFileUpdates polls every tab and waits for the result.
func (a *App) pollFileUpdates() {
	a.startPolls().Wait()
}

// startPolls is invoked by the 500 ms ticker. For each tab it appends newly
// written lines to the index, extends the active search to them (refreshSearch),
// and emits a file_updated runtime event so the UI can refresh. It does not wait:
// a long search in one tab must not stop the others from being updated.
//
//nolint:gocyclo,funlen // the per-tab poll body runs inline in its worker goroutine
func (a *App) startPolls() *sync.WaitGroup {
	a.mu.RLock()

	tabsToPoll := make([]*TabState, 0, len(a.tabs))
	for _, tab := range a.tabs {
		tabsToPoll = append(tabsToPoll, tab)
	}

	a.mu.RUnlock()

	wg := &sync.WaitGroup{}

	for _, tab := range tabsToPoll {
		if !tab.polling.CompareAndSwap(false, true) {
			continue // the previous poll still runs
		}

		wg.Add(1)

		go func(t *TabState) {
			defer wg.Done()
			defer t.polling.Store(false)

			pollSem <- struct{}{}
			defer func() { <-pollSem }()
			// A panic while polling one tab (file reads, SSH-streamed bytes,
			// regex over arbitrary log content) must not take down the whole
			// GUI. Declared after wg.Done/sem so bookkeeping still runs.
			defer func() {
				if r := recover(); r != nil {
					slog.Error("panic while polling tab", "tab_id", t.ID, "panic", r, "stack", string(debug.Stack()))
				}
			}()

			// Snapshot the bits that need tab.mu, then release it: the (often
			// expensive) index update, search and event emit run WITHOUT the lock
			// so the UI thread (GetFilteredLines/RenameTab/close) is never
			// starved by a big search (B3). The indexer and search engine have
			// their own mutexes.
			t.mu.Lock()
			// Adaptive backoff (O3): an idle tab is skipped for several ticks so
			// the 500 ms ticker doesn't re-stat files that never change, while an
			// active tab keeps being polled every tick.
			if t.pollSkip > 0 {
				t.pollSkip--
				t.mu.Unlock()

				return
			}

			t.mu.Unlock()

			added, err := t.Indexer.UpdateIndex()
			if err != nil {
				if errors.Is(err, os.ErrClosed) {
					return // tab closed mid-poll — normal teardown, nothing to report
				}

				t.mu.Lock()
				t.pollFailures++
				failures := t.pollFailures
				t.mu.Unlock()

				if failures == 1 || failures%120 == 0 {
					slog.Warn("failed to update index for tab",
						"tab_id", t.ID, "path", t.FilePath, "consecutive_failures", failures, "err", err)
				}

				if failures == 1 {
					a.emitEvent("file_error", map[string]any{
						"tab_id": t.ID,
						"error":  err.Error(),
					})
				}

				return
			}

			// Consumed on every tick: a rebuild can leave added at 0.
			rebuilt := t.Indexer.TakeRebuiltFlag()

			// The lines changed even if the search fails, so the UI is told
			// anyway; the search catches up on a later tick.
			searched, searchErr := a.refreshSearch(t)

			t.mu.Lock()
			t.pollFailures = 0

			if searchErr != nil {
				t.searchFailures++
			} else {
				t.searchFailures = 0
			}

			searchFailures := t.searchFailures
			matchCount := len(t.MatchedLines)
			changed := rebuilt || added > 0 || searched

			if changed {
				t.pollSkip = 0
			} else {
				t.pollSkip = 9 // idle: 9 skipped ticks at 500 ms is about 5 s
			}

			t.mu.Unlock()

			if searchFailures == 1 || (searchFailures > 0 && searchFailures%120 == 0) {
				slog.Warn("tail search failed", "tab_id", t.ID, "consecutive_failures", searchFailures, "err", searchErr)
			}

			if changed {
				a.emitEvent("file_updated", map[string]any{
					"tab_id":      t.ID,
					"total_lines": t.Indexer.TotalLines(),
					"file_size":   t.Indexer.FileSize(),
					"added_lines": added,
					"match_count": matchCount,
				})
			}
		}(tab)
	}

	return wg
}
