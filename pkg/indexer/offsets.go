package indexer

import "slices"

// offsetTable is the line-start offset table in compact form.
//
// Entries are grouped in blocks of 64. Each block keeps the absolute offset
// of its first entry (base) and stores every entry as a delta from it, in the
// narrowest width that fits the whole block:
//
//	narrow: uint16 deltas  (block spans < 64 KiB, i.e. lines < ~1 KiB)
//	wide:   uint32 deltas  (block spans < 4 GiB)
//	abs:    int64 values   (anything larger)
//
// A typical log line costs ~2.2 bytes instead of 8 for a plain []int64, so
// 100M lines need ~220 MB instead of ~800 MB. Blocks of long lines cost
// ~4.2 bytes per line, and only pathological multi-GiB blocks fall back to
// 8 bytes.
//
// Only the last block is ever written, and it is widened in place when an
// appended delta does not fit. The table therefore has the same concurrency
// contract as the slice it replaces: mutate under fi.mu's write lock (or on
// a private copy, as rebuildIndex does), read under the read lock.
type offsetTable struct {
	n      int
	bases  []int64  // per block: offset of its first entry
	meta   []uint32 // per block: kind (top 2 bits) and block index in its kind's store
	narrow []uint16
	wide   []uint32
	abs    []int64
}

const (
	offBlockShift = 6
	offBlockSize  = 1 << offBlockShift
	offBlockMask  = offBlockSize - 1

	offKindShift  = 30
	offIndexMask  = 1<<offKindShift - 1
	offKindNarrow = 0
	offKindWide   = 1
	offKindAbs    = 2
)

// newOffsetTable returns an empty table with room for capEntries entries in
// the narrow form.
func newOffsetTable(capEntries int) offsetTable {
	blocks := capEntries/offBlockSize + 1

	return offsetTable{
		bases:  make([]int64, 0, blocks),
		meta:   make([]uint32, 0, blocks),
		narrow: make([]uint16, 0, blocks*offBlockSize),
	}
}

// len returns the number of entries.
func (t *offsetTable) len() int { return t.n }

// get returns entry i (0 <= i < len).
func (t *offsetTable) get(i int) int64 {
	b := i >> offBlockShift
	m := t.meta[b]
	slot := int(m&offIndexMask)<<offBlockShift | i&offBlockMask

	if m>>offKindShift == offKindNarrow { // the common case first
		return t.bases[b] + int64(t.narrow[slot])
	}

	switch m >> offKindShift {
	case offKindWide:
		return t.bases[b] + int64(t.wide[slot])
	default:
		return t.abs[slot]
	}
}

// last returns the last entry; the table must not be empty.
func (t *offsetTable) last() int64 { return t.get(t.n - 1) }

// append adds v. Offsets only grow, so v >= every earlier entry.
func (t *offsetTable) append(v int64) {
	o := t.n & offBlockMask
	if o == 0 {
		t.bases = append(t.bases, v)
		t.meta = append(t.meta, offMeta(offKindNarrow, len(t.narrow)>>offBlockShift))
		t.narrow = append(t.narrow, make([]uint16, offBlockSize)...)
	}
	b := t.n >> offBlockShift
	d := v - t.bases[b]

	for {
		m := t.meta[b]
		slot := int(m&offIndexMask)<<offBlockShift | o

		switch m >> offKindShift {
		case offKindNarrow:
			if d >= 0 && d <= 0xFFFF {
				t.narrow[slot] = uint16(d)
				t.n++
				return
			}
			t.promoteToWide(b, o)
		case offKindWide:
			if d >= 0 && d <= 0xFFFFFFFF {
				t.wide[slot] = uint32(d)
				t.n++
				return
			}
			t.promoteToAbs(b, o)
		default:
			t.abs[slot] = v
			t.n++
			return
		}
	}
}

// pop removes the last entry; the table must not be empty.
func (t *offsetTable) pop() {
	t.n--
	if t.n&offBlockMask != 0 {
		return
	}

	// It was the only entry of its block, the last one of its kind's store.
	b := len(t.bases) - 1
	m := t.meta[b]
	from := int(m&offIndexMask) << offBlockShift

	switch m >> offKindShift {
	case offKindNarrow:
		t.narrow = t.narrow[:from]
	case offKindWide:
		t.wide = t.wide[:from]
	default:
		t.abs = t.abs[:from]
	}

	t.bases, t.meta = t.bases[:b], t.meta[:b]
}

// promoteToWide moves the last block (b, holding o entries) to the wide
// store. It is the last narrow block, so its narrow slots are dropped.
func (t *offsetTable) promoteToWide(b, o int) {
	from := int(t.meta[b]&offIndexMask) << offBlockShift
	idx := len(t.wide) >> offBlockShift
	t.wide = append(t.wide, make([]uint32, offBlockSize)...)
	to := idx << offBlockShift
	for k := range o {
		t.wide[to+k] = uint32(t.narrow[from+k])
	}
	t.narrow = t.narrow[:from]
	t.meta[b] = offMeta(offKindWide, idx)
}

// promoteToAbs moves the last block (b, holding o entries) to the abs store.
func (t *offsetTable) promoteToAbs(b, o int) {
	from := int(t.meta[b]&offIndexMask) << offBlockShift
	idx := len(t.abs) >> offBlockShift
	t.abs = append(t.abs, make([]int64, offBlockSize)...)
	to := idx << offBlockShift
	for k := range o {
		t.abs[to+k] = t.bases[b] + int64(t.wide[from+k])
	}
	t.wide = t.wide[:from]
	t.meta[b] = offMeta(offKindAbs, idx)
}

// offMeta packs a block's kind and its index in that kind's store. 30 bits
// of index allow 2^30 blocks of 64 lines (~68 billion lines) per kind.
func offMeta(kind uint32, idx int) uint32 {
	if idx < 0 || idx > offIndexMask {
		panic("indexer: offset table exceeds 2^30 blocks")
	}

	return kind<<offKindShift | uint32(idx)
}

// clip releases spare capacity.
func (t *offsetTable) clip() {
	t.bases = slices.Clip(t.bases)
	t.meta = slices.Clip(t.meta)
	t.narrow = slices.Clip(t.narrow)
	t.wide = slices.Clip(t.wide)
	t.abs = slices.Clip(t.abs)
}

// reset empties the table, keeping its storage.
func (t *offsetTable) reset() {
	t.n = 0
	t.bases = t.bases[:0]
	t.meta = t.meta[:0]
	t.narrow = t.narrow[:0]
	t.wide = t.wide[:0]
	t.abs = t.abs[:0]
}

// sizeBytes is the memory held by the table (capacity, not length).
func (t *offsetTable) sizeBytes() int {
	return cap(t.bases)*8 + cap(t.meta)*4 + cap(t.narrow)*2 + cap(t.wide)*4 + cap(t.abs)*8
}
