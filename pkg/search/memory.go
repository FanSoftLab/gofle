package search

import (
	"runtime/debug"
	"sync/atomic"
)

// releaseMin is the number of matches (8 bytes each) that makes returning
// memory worth a garbage collection.
const releaseMin = 2 << 20

var releasing atomic.Bool

// ReleaseMemory returns freed memory to the system in the background, after the
// caller has replaced or dropped a result of n matches. Without it Go keeps the
// space of the old result, up to hundreds of MB, for its own later use. It does
// nothing for a small n or while another release runs.
func ReleaseMemory(n int) {
	if n < releaseMin || !releasing.CompareAndSwap(false, true) {
		return
	}

	go func() {
		defer releasing.Store(false)

		debug.FreeOSMemory()
	}()
}
