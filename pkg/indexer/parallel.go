package indexer

import (
	"bytes"
	"errors"
	"io"
	"runtime"
	"sync"
)

const (
	// indexBlockSize is the part of the file one worker scans at a time.
	indexBlockSize = 1 << 20
	// parallelIndexMin is the smallest range worth starting workers for. The
	// tail poller stays below it.
	parallelIndexMin = 8 * indexBlockSize
)

// indexBlock lists the line ends found in one block, in file order.
type indexBlock struct {
	ends []uint32 // offset just past each '\n', from the start of the block
	// levels[i] is the level of the line that begins at ends[i]. Its head may
	// lie in the next block.
	levels []lineLevel
	err    error
}

// appendOffsetsParallel indexes the complete lines from the last entry of
// offsets up to limit with several workers, and returns the updated
// levelCounts. It only speeds up appendLineOffsetsWithLevels, which must run
// after it from the new last entry: that pass indexes the unfinished last line,
// small ranges, and everything after a failed or short read, whose error it
// reports.
func appendOffsetsParallel(file io.ReaderAt, offsets *offsetTable, levelCounts []LevelCount, run *levelTotals, limit int64) []LevelCount {
	start := offsets.last()

	workers := runtime.GOMAXPROCS(0)
	if limit-start < parallelIndexMin || workers < 2 {
		return levelCounts
	}

	head := make([]byte, levelScanWindow)
	if _, err := file.ReadAt(head, start); err != nil {
		return levelCounts
	}
	level := levelOf(firstLine(head)) // of the line that ends next

	// Worker w scans the blocks w, w+workers, ... so reading the channels in
	// turn gives the blocks in file order.
	blocks := make([]chan indexBlock, workers)
	stop := make(chan struct{})

	var wg sync.WaitGroup
	defer wg.Wait()
	defer close(stop)

	for w := range workers {
		out := make(chan indexBlock, 1)
		blocks[w] = out

		wg.Go(func() {
			buf := make([]byte, indexBlockSize+levelScanWindow)

			for at := start + int64(w)*indexBlockSize; at < limit; at += int64(workers) * indexBlockSize {
				b := scanIndexBlock(file, buf, at, limit)

				select {
				case out <- b:
				case <-stop:
					return
				}

				if b.err != nil {
					return
				}
			}
		})
	}

	for i, at := 0, start; at < limit; i, at = i+1, at+indexBlockSize {
		b := <-blocks[i%workers]
		if b.err != nil {
			return levelCounts
		}

		for j, end := range b.ends {
			offsets.append(at + int64(end))
			run.add(level)
			level = b.levels[j]

			if n := int64(offsets.len() - 1); n%levelCountInterval == 0 {
				levelCounts = append(levelCounts, LevelCount{LineIndex: n, Errors: run.errs, Warns: run.warns})
			}
		}
	}

	return levelCounts
}

// scanIndexBlock finds the line ends in the block that starts at offset at. buf
// also has room for the head of a line that begins at the very end of it.
func scanIndexBlock(file io.ReaderAt, buf []byte, at, limit int64) indexBlock {
	buf = buf[:min(int64(len(buf)), limit-at)]
	if n, err := file.ReadAt(buf, at); n < len(buf) {
		if err == nil {
			err = io.ErrUnexpectedEOF
		}

		return indexBlock{err: err}
	} else if err != nil && !errors.Is(err, io.EOF) {
		return indexBlock{err: err}
	}

	size := min(len(buf), indexBlockSize)
	b := indexBlock{
		ends:   make([]uint32, 0, size/96),
		levels: make([]lineLevel, 0, size/96),
	}

	for pos := 0; pos < size; {
		n := bytes.IndexByte(buf[pos:size], '\n')
		if n < 0 {
			break
		}

		pos += n + 1
		b.ends = append(b.ends, uint32(pos)) //nolint:gosec // at most indexBlockSize
		b.levels = append(b.levels, levelOf(firstLine(buf[pos:min(pos+levelScanWindow, len(buf))])))
	}

	return b
}

// firstLine cuts b before its first '\n'.
func firstLine(b []byte) []byte {
	line, _, _ := bytes.Cut(b, []byte{'\n'})

	return line
}
