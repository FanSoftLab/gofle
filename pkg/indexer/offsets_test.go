package indexer

import (
	"math/rand/v2"
	"testing"
)

// values returns all entries as a plain slice (tests only).
func (t *offsetTable) values() []int64 {
	out := make([]int64, t.n)
	for i := range out {
		out[i] = t.get(i)
	}

	return out
}

// The compact table must return exactly what was appended, across every
// block kind and the promotions between them (mid-block and at the first
// entry of a block).
func TestOffsetTableRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	steps := []func() int64{
		func() int64 { return 1 + r.Int64N(300) },           // narrow
		func() int64 { return 1 + r.Int64N(70_000) },        // forces wide
		func() int64 { return 1 + r.Int64N(5_000_000_000) }, // forces abs
		func() int64 { return 1 },
	}
	for trial := range 40 {
		tab := newOffsetTable(r.IntN(500))
		var want []int64
		v := int64(r.IntN(1000))
		n := 1 + r.IntN(3000)
		for i := range n {
			if i > 0 {
				// Mostly one kind per trial, with occasional outliers.
				k := trial % len(steps)
				if r.IntN(50) == 0 {
					k = r.IntN(len(steps))
				}
				v += steps[k]()
			}
			tab.append(v)
			if r.IntN(3) == 0 { // as an unfinished last line does
				tab.pop()
				tab.append(v)
			}
			want = append(want, v)
			if tab.len() != len(want) || tab.last() != v {
				t.Fatalf("trial %d: after append %d: len %d last %d", trial, i, tab.len(), tab.last())
			}
		}
		tab.clip()
		got := tab.values()
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("trial %d: entry %d = %d, want %d", trial, i, got[i], want[i])
			}
		}
		tab.reset()
		if tab.len() != 0 {
			t.Fatal("reset must empty the table")
		}
	}
}

// Typical log lines (~120 bytes) stay in narrow blocks: ~2.2 bytes per line.
func TestOffsetTableCompact(t *testing.T) {
	const n = 1_000_000
	tab := newOffsetTable(0)
	v := int64(0)
	for i := range n {
		tab.append(v)
		v += int64(80 + i%90)
	}
	tab.clip()
	if per := float64(tab.sizeBytes()) / n; per > 2.5 {
		t.Fatalf("%.2f bytes per line, want <= 2.5", per)
	}
}
