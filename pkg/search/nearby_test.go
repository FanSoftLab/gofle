package search

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// The clustered Nearby pass must keep exactly the lines the per-line form
// keeps, for every mode, window size and match density, including windows
// clipped at the start and end of the file.
func TestNearbyFilterMatchesPerLine(t *testing.T) {
	var sb strings.Builder
	r := rand.New(rand.NewPCG(9, 10))
	const total = 2000
	for i := range total {
		tag := "plain"
		switch r.IntN(25) {
		case 0:
			tag = "NEAR"
		case 1:
			tag = "NEAR DROP"
		}
		fmt.Fprintf(&sb, "%04d %s\n", i, tag)
	}
	idx := newIndexer(t, sb.String())
	se := NewSearchEngine(idx)
	keep := func(b []byte) bool { return !bytes.Contains(b, []byte("DROP")) }
	near := func(b []byte) bool { return bytes.Contains(b, []byte("NEAR")) }

	for _, mode := range []string{"either", "before", "after", "other"} {
		for _, win := range []int64{1, 3, 10, 200} {
			for _, step := range []int{1, 3, 30, 400} {
				var lines []int64
				for ln := int64(r.IntN(step)); ln < total; ln += int64(1 + r.IntN(step)) {
					lines = append(lines, ln)
				}
				lines = append([]int64{0}, lines...)
				lines = slices.Compact(lines)
				if lines[len(lines)-1] != total-1 {
					lines = append(lines, total-1)
				}

				got, err := se.nearbyFilter(t.Context(), lines, keep, near, mode, win)
				if err != nil {
					t.Fatal(err)
				}
				want, err := se.nearbyPerLine(t.Context(), lines, keep, near, mode, win, nil)
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(got, want) {
					t.Fatalf("mode %s win %d step %d: kept %d lines, per-line kept %d", mode, win, step, len(got), len(want))
				}
			}
		}
	}
}

// A listed line past the end of the file fails the filter, as before.
func TestNearbyFilterLineOutOfRange(t *testing.T) {
	idx := newIndexer(t, "a\nNEAR\nc\n")
	se := NewSearchEngine(idx)
	near := func(b []byte) bool { return bytes.Contains(b, []byte("NEAR")) }
	keep := func([]byte) bool { return true }
	if _, err := se.nearbyFilter(t.Context(), []int64{0, 7}, keep, near, "either", 2); err == nil {
		t.Fatal("expected an error for a line past the end")
	}
}
