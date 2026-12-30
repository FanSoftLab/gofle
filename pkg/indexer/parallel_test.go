package indexer

import (
	"bytes"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func sequentialIndex(t *testing.T, data []byte) (offsetTable, []LevelCount, levelTotals) {
	t.Helper()

	offsets := newOffsetTable(1024)
	offsets.append(0)

	var run levelTotals
	counts, err := appendLineOffsetsWithLevels(bytes.NewReader(data), &offsets, []LevelCount{{}}, &run, 0, int64(len(data)), "test")
	if err != nil {
		t.Fatal(err)
	}

	return offsets, counts, run
}

func sameOffsets(a, b *offsetTable) bool {
	if a.len() != b.len() {
		return false
	}
	for i := range a.len() {
		if a.get(i) != b.get(i) {
			return false
		}
	}

	return true
}

func needWorkers(t *testing.T) {
	t.Helper()
	old := runtime.GOMAXPROCS(4)
	t.Cleanup(func() { runtime.GOMAXPROCS(old) })
}

// indexTestData makes size bytes of lines. The level tags and line ends fall on
// both sides of the block borders.
func indexTestData(r *rand.Rand, size, maxLine int, finalNewline bool) []byte {
	tags := []string{"ERROR", "WARN", "FATAL", "PANIC", "INFO", ""}
	data := make([]byte, 0, size+maxLine)

	for len(data) < size {
		pad := r.IntN(maxLine)
		at := r.IntN(min(pad, 200) + 1)
		data = append(data, bytes.Repeat([]byte("x"), at)...)
		data = append(data, tags[r.IntN(len(tags))]...)
		data = append(data, bytes.Repeat([]byte("y"), pad-at)...)
		data = append(data, '\n')
	}

	if !finalNewline {
		data = append(data, "ERROR unfinished"...)
	}

	return data
}

func TestParallelIndexMatchesSequential(t *testing.T) {
	needWorkers(t)
	r := rand.New(rand.NewPCG(1, 2))

	border := bytes.Repeat([]byte("z"), 10*indexBlockSize)
	for i := 1; i < 10; i++ { // line ends and tags right at the borders
		border[i*indexBlockSize-1-i%3] = '\n'
		copy(border[i*indexBlockSize-i%3:], "ERROR")
	}

	cases := map[string][]byte{
		"short lines":     indexTestData(r, 9*indexBlockSize, 120, true),
		"unfinished line": indexTestData(r, 9*indexBlockSize+77, 300, false),
		"long lines":      indexTestData(r, 12*indexBlockSize, 3*indexBlockSize, true),
		"empty lines":     bytes.Repeat([]byte("\n"), 8*indexBlockSize),
		"no line end":     bytes.Repeat([]byte("q"), 9*indexBlockSize),
		"borders":         border,
	}

	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a.log")
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}

			fi, err := NewFileIndexer(path)
			if err != nil {
				t.Fatal(err)
			}
			defer fi.Close()

			offsets, counts, run := sequentialIndex(t, data)
			if !sameOffsets(&fi.offsets, &offsets) {
				t.Fatalf("offsets differ: %d entries, want %d", fi.offsets.len(), offsets.len())
			}
			if !slices.Equal(fi.levelCounts, counts) || fi.levelRun != run {
				t.Fatalf("levels differ: %+v, want %+v", fi.levelRun, run)
			}
		})
	}
}

// Growth larger than parallelIndexMin and a rebuild after truncation take the
// parallel path too.
func TestParallelIndexGrowthAndRebuild(t *testing.T) {
	needWorkers(t)
	r := rand.New(rand.NewPCG(3, 4))
	first := indexTestData(r, 9*indexBlockSize, 200, false)
	more := indexTestData(r, 20*indexBlockSize, 200, true)

	path := filepath.Join(t.TempDir(), "a.log")
	if err := os.WriteFile(path, first, 0o600); err != nil {
		t.Fatal(err)
	}
	fi, err := NewFileIndexer(path)
	if err != nil {
		t.Fatal(err)
	}
	defer fi.Close()

	for _, data := range [][]byte{append(slices.Clone(first), more...), more[:10*indexBlockSize]} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := fi.UpdateIndex(); err != nil {
			t.Fatal(err)
		}

		offsets, counts, run := sequentialIndex(t, data)
		if !sameOffsets(&fi.offsets, &offsets) || !slices.Equal(fi.levelCounts, counts) || fi.levelRun != run {
			t.Fatalf("index of %d bytes differs from the sequential one", len(data))
		}
	}
}

// A file that shrinks during the scan leaves a valid prefix, and the workers
// stop.
func TestParallelIndexShortRead(t *testing.T) {
	needWorkers(t)
	data := indexTestData(rand.New(rand.NewPCG(5, 6)), 10*indexBlockSize, 100, true)

	offsets := newOffsetTable(1024)
	offsets.append(0)

	var run levelTotals
	counts := appendOffsetsParallel(bytes.NewReader(data), &offsets, []LevelCount{{}}, &run, int64(len(data))+5*indexBlockSize)

	at := offsets.last()
	counts, err := appendLineOffsetsWithLevels(io.NewSectionReader(bytes.NewReader(data), at, int64(len(data))-at), &offsets, counts, &run, at, int64(len(data)), "test")
	if err != nil {
		t.Fatal(err)
	}

	want, wantCounts, wantRun := sequentialIndex(t, data)
	if !sameOffsets(&offsets, &want) || !slices.Equal(counts, wantCounts) || run != wantRun {
		t.Fatal("index after a short read differs from the sequential one")
	}
}
