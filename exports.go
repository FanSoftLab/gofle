package main

import (
	"GoFLE/pkg/indexer"
	"bufio"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strconv"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// createExportFile opens path for an export of tab, but never the log itself.
func createExportFile(path string, tab *TabState) (*os.File, error) {
	return indexer.CreateExportFile(path, tab.FilePath, tab.Indexer.FilePath())
}

// SaveSearchResults writes the current search matches (prefixed with their
// 1-based line numbers) to a user-chosen file. Returns the saved path, or an
// empty string if cancelled.
func (a *App) SaveSearchResults(tabID string) (string, error) {
	a.mu.RLock()
	tab, exists := a.tabs[tabID]
	a.mu.RUnlock()

	if !exists {
		return "", fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
	}

	// Read FileName under the tab lock: RenameTab mutates it concurrently.
	tab.mu.RLock()
	fileName := tab.FileName
	tab.mu.RUnlock()

	savePath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Зберегти результати пошуку",
		DefaultFilename: fmt.Sprintf("search_results_%s.log", fileName),
		Filters: []runtime.FileFilter{
			{DisplayName: "Log Files (*.log, *.txt, *.tar.gz, *.tgz)", Pattern: "*.log;*.txt;*.tar.gz;*.tgz"},
			{DisplayName: "Text Files (*.txt)", Pattern: "*.txt"},
			{DisplayName: "Compressed Logs (*.gz, *.tar.gz, *.tgz)", Pattern: "*.gz;*.tar.gz;*.tgz"},
		},
	})

	if err != nil || savePath == "" {
		return "", err
	}

	// Snapshot the matched lines under the tab lock, then export WITHOUT it:
	// holding tab.mu across a long export blocked CloseTab/RenameTab for the
	// whole write. The indexer has its own locking for the reads.
	tab.mu.RLock()
	matched := slices.Clone(tab.MatchedLines)
	gen := tab.result.gen
	tab.mu.RUnlock()

	file, err := createExportFile(savePath, tab)
	if err != nil {
		return "", err
	}

	defer func() {
		if cerr := file.Close(); cerr != nil {
			slog.Warn("SaveSearchResults: failed to close output file", "path", savePath, "err", cerr)
		}
	}()

	writer := bufio.NewWriter(file)

	// Export via bulk ScanLines over contiguous runs of the (ascending) match
	// list instead of one pread+string per match — measured ~15x on a 1M-match
	// export. Matches beyond the live total (snapshot raced a rotation) count
	// as skipped, matching what GetLine would have reported.
	total := tab.Indexer.TotalLines()

	skipped, writeErr := writeMatchedRuns(tab.Indexer, matched, total, writer)
	if writeErr == nil && tab.Indexer.Generation() != gen {
		writeErr = indexer.ErrIndexRebuilt // the match indices belong to the old file
	}

	if writeErr != nil {
		// A line that cannot be read (e.g. raced a rotation) must not vanish
		// silently — the export would look complete while missing hits.
		_ = writer.Flush()
		return "", fmt.Errorf("failed to write search results: %w", writeErr)
	}

	if ferr := writer.Flush(); ferr != nil {
		return "", fmt.Errorf("failed to flush search results: %w", ferr)
	}

	if skipped > 0 {
		return savePath, fmt.Errorf(
			"exported %d of %d matches to %s; %d unreadable lines skipped",
			len(matched)-skipped, len(matched), savePath, skipped)
	}

	return savePath, nil
}

// writeMatchedRuns streams the (ascending) matched lines to writer in bulk
// contiguous runs — one ScanLines pass per run instead of one pread+string
// per match — and returns how many matches were skipped (unreadable or raced a
// rotation) plus the first write error. Line numbers are appended into one
// reusable buffer instead of fmt.Fprintf per line (H1): Fprintf boxes the line
// number into an interface (allocating above 255) and runs reflection over the
// args for every row of a multi-million-match export.
func writeMatchedRuns(idx *indexer.FileIndexer, matched []int64, total int64, writer *bufio.Writer) (int, error) {
	num := make([]byte, 0, 32)
	skipped := 0

	var writeErr error

	i := 0
	for i < len(matched) && writeErr == nil {
		if matched[i] >= total {
			skipped++
			i++

			continue
		}

		runEnd := i + 1
		for runEnd < len(matched) && matched[runEnd] == matched[runEnd-1]+1 && matched[runEnd] < total {
			runEnd++
		}

		start, count := matched[i], int64(runEnd-i)

		done := i

		// Not ScanLinesRetry: its restart would write lines twice.
		serr := idx.ScanLines(start, count, func(ln int64, line []byte) bool {
			num = strconv.AppendInt(num[:0], ln+1, 10)
			num = append(num, ']', ' ')
			num = append(num, line...)

			if _, e := writer.Write(num); e != nil {
				writeErr = e

				return false
			}

			if e := writer.WriteByte('\n'); e != nil {
				writeErr = e

				return false
			}

			done++

			return true
		})

		if errors.Is(serr, indexer.ErrIndexRebuilt) {
			writeErr = serr
		}

		if writeErr != nil {
			break
		}

		if serr != nil {
			// Chunk read failed: fall back to per-line reads for the rest of
			// this run so skip accounting stays precise.
			var (
				fskip int
				ferr  error
			)

			fskip, ferr = writeRunFallback(idx, matched, done, runEnd, writer)
			skipped += fskip

			if ferr != nil {
				writeErr = ferr

				break
			}
		}

		i = runEnd
	}

	return skipped, writeErr
}

// writeRunFallback re-reads exactly one failed run line by line (a chunk read
// that raced a rotation) and writes the survivors with their line numbers.
// Returns how many lines were unreadable (counted as skipped) and the first
// write error. It uses its own scratch buffer: the fallback is the rare path
// and must not disturb the hot loop's buffer.
func writeRunFallback(idx *indexer.FileIndexer, matched []int64, from, to int, writer *bufio.Writer) (int, error) {
	num := make([]byte, 0, 32)
	skipped := 0

	for k := from; k < to; k++ {
		content, gerr := idx.GetLine(matched[k])
		if gerr != nil {
			skipped++
			continue
		}

		num = strconv.AppendInt(num[:0], matched[k]+1, 10)
		num = append(num, ']', ' ')
		num = append(num, content...)

		if _, e := writer.Write(num); e != nil {
			return skipped, e
		}

		if e := writer.WriteByte('\n'); e != nil {
			return skipped, e
		}
	}

	return skipped, nil
}

// SaveFullLogAs exports the entire log of a tab to a user-chosen file, read in
// streaming chunks. Returns the saved path, or an empty string if cancelled.
//
//nolint:gocyclo // full-log export loop over chunks is inherently branchy
func (a *App) SaveFullLogAs(tabID string) (string, error) {
	a.mu.RLock()
	tab, exists := a.tabs[tabID]
	a.mu.RUnlock()

	if !exists {
		return "", fmt.Errorf("%w: %s", ErrTabNotFound, tabID)
	}

	// Read FileName under the tab lock: RenameTab mutates it concurrently.
	tab.mu.RLock()
	fileName := tab.FileName
	tab.mu.RUnlock()

	savePath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Зберегти лог як",
		DefaultFilename: fileName,
		Filters: []runtime.FileFilter{
			{DisplayName: "Log Files (*.log, *.txt, *.tar.gz, *.tgz)", Pattern: "*.log;*.txt;*.tar.gz;*.tgz"},
			{DisplayName: "All Files (*.*)", Pattern: "*.*"},
		},
	})

	if err != nil || savePath == "" {
		return "", err
	}

	gen := tab.Indexer.Generation()
	total := tab.Indexer.TotalLines()

	file, err := createExportFile(savePath, tab)
	if err != nil {
		return "", err
	}

	defer func() {
		if cerr := file.Close(); cerr != nil {
			slog.Warn("SaveFullLogAs: failed to close output file", "path", savePath, "err", cerr)
		}
	}()

	writer := bufio.NewWriter(file)
	// Stream the file in chunks via ScanLines, which reads each range in a
	// single ReadAt instead of one pread per line (GetLines/getLineUnlocked).
	// Exporting a 10M-line log used to issue ~10M syscalls; this collapses it
	// to a handful (O4). The chunk bounds peak memory for very large files.
	const exportChunk = int64(500_000)

	var exportErr error

	for start := int64(0); start < total; start += exportChunk {
		count := min(exportChunk, total-start)

		var werr error

		// Not ScanLinesRetry: its restart would write lines twice.
		err := tab.Indexer.ScanLines(start, count, func(_ int64, line []byte) bool {
			if werr != nil {
				return false
			}

			if _, e := writer.Write(line); e != nil {
				werr = e
				return false
			}

			if e := writer.WriteByte('\n'); e != nil {
				werr = e
				return false
			}

			return true
		})

		if werr != nil {
			exportErr = werr
			break
		}

		if err != nil {
			exportErr = err
			break
		}
	}

	if exportErr == nil && tab.Indexer.Generation() != gen {
		exportErr = indexer.ErrIndexRebuilt
	}

	if exportErr != nil {
		_ = writer.Flush()
		return "", fmt.Errorf("failed to export the log: %w", exportErr)
	}

	if werr := writer.Flush(); werr != nil {
		return "", fmt.Errorf("failed to flush full log export: %w", werr)
	}

	return savePath, nil
}
