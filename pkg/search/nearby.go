package search

import (
	"context"
	"errors"
	"slices"
)

// Nearby filter: keep a line when keepLine accepts it and nearbyMatch hits
// another line inside its window.
//
// Matches whose windows overlap are grouped into a cluster, and the cluster's
// whole span (first window start .. last window end) is read with a single
// ScanLines pass. Every line of the span is tested with nearbyMatch once, and
// a prefix sum of the hits answers "any hit in this window" in O(1) per
// match. The previous form read every window line with its own pread and
// re-tested lines shared by neighboring windows.
//
// A cluster whose bulk read fails is retried line by line (nearbyPerLine),
// which keeps the old error semantics: an unreadable matched line fails the
// filter, an unreadable window line is skipped.

// nearbyClusterMax bounds a cluster's span so the per-span hit table stays
// small (4 bytes per line); a longer run of matches is split, and the
// windows at the split are simply read twice.
const nearbyClusterMax = 1 << 16

// nearbyWindow returns the window [start, end) of line ln, excluding ln
// itself only through the caller (mode "either" contains ln).
func nearbyWindow(ln, win, total int64, mode string) (start, end int64) {
	switch mode {
	case "before":
		start, end = max(ln-win, 0), ln
	case "after":
		start, end = ln+1, ln+1+win
	default:
		start, end = max(ln-win, 0), ln+1+win
	}

	return start, min(end, total)
}

func (se *SearchEngine) nearbyFilter(ctx context.Context, lines []int64, keepLine, nearbyMatch func([]byte) bool, mode string, win int64) ([]int64, error) {
	total := se.indexer.TotalLines()
	out := make([]int64, 0, min(len(lines), 4096))

	var prefix []int32 // prefix[k] = hits in span lines [0, k)

	for i := 0; i < len(lines); {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		// Cluster: next match's window starts at most spanMaxGap lines after
		// the current window ends.
		j := i + 1
		for j < len(lines) &&
			lines[j] > lines[j-1] &&
			lines[j]-lines[j-1] <= 2*win+1+spanMaxGap &&
			lines[j]-lines[i] < nearbyClusterMax {
			j++
		}
		cluster := lines[i:j]
		i = j

		spanStart, _ := nearbyWindow(cluster[0], win, total, mode)
		spanStart = min(spanStart, cluster[0])
		_, spanEnd := nearbyWindow(cluster[len(cluster)-1], win, total, mode)
		spanEnd = max(spanEnd, cluster[len(cluster)-1]+1)
		spanEnd = min(spanEnd, total)

		n := int(spanEnd - spanStart)
		prefix = slices.Grow(prefix[:0], n+1)[:n+1]
		prefix[0] = 0
		kept := make([]bool, len(cluster))
		next := 0 // index in cluster of the next matched line
		seen := int64(0)

		err := se.indexer.ScanLines(spanStart, spanEnd-spanStart, func(idx int64, content []byte) bool {
			k := int(idx - spanStart)
			hit := int32(0)
			if nearbyMatch(content) {
				hit = 1
			}
			prefix[k+1] = prefix[k] + hit
			if next < len(cluster) && idx == cluster[next] {
				kept[next] = keepLine(content)
				next++
			}
			seen++

			return seen&0xfff != 0 || ctx.Err() == nil
		})
		if err == nil && (seen < spanEnd-spanStart || next < len(cluster)) {
			// Stopped early (cancellation), the table shrank under us, or a
			// listed line lies past the end: the per-line form reports it.
			if cerr := ctx.Err(); cerr != nil {
				return nil, cerr
			}
			err = errShortSpan
		}
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}
			if out, err = se.nearbyPerLine(ctx, cluster, keepLine, nearbyMatch, mode, win, out); err != nil {
				return nil, err
			}
			continue
		}

		for c, ln := range cluster {
			if !kept[c] {
				continue
			}
			start, end := nearbyWindow(ln, win, total, mode)
			hits := prefix[end-spanStart] - prefix[start-spanStart]
			if mode != "before" && mode != "after" && prefix[ln-spanStart+1]-prefix[ln-spanStart] == 1 {
				hits-- // the line itself is not its own neighbor
			}
			if hits > 0 {
				out = append(out, ln)
			}
		}
	}

	return out, nil
}

var errShortSpan = errors.New("nearby: span read stopped early")

// nearbyPerLine is the line-by-line form, used when a cluster's bulk read
// fails. It appends the kept lines of cluster to out.
func (se *SearchEngine) nearbyPerLine(ctx context.Context, cluster []int64, keepLine, nearbyMatch func([]byte) bool, mode string, win int64, out []int64) ([]int64, error) {
	total := se.indexer.TotalLines()
	for i, ln := range cluster {
		if i&0xff == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}

		b, err := se.indexer.GetLineBytes(ln)
		if err != nil {
			return nil, err
		}
		if !keepLine(b) {
			continue
		}

		start, end := nearbyWindow(ln, win, total, mode)
		for j := start; j < end; j++ {
			if j == ln {
				continue
			}
			nb, e := se.indexer.GetLineBytes(j)
			if e != nil {
				continue
			}
			if nearbyMatch(nb) {
				out = append(out, ln)
				break
			}
		}
	}

	return out, nil
}
