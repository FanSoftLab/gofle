package tui

import (
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

// Mouse hit zones for overlays, lists and the tab bar.
//
// A renderer wraps a clickable region in zoneMark(name, s). The marker is a
// CSI sequence with the final byte 'z' (no terminal command uses a parameter
// in the zone range), so it has zero display width for every width function
// in this package. View() passes the frame through scanZones, which removes
// the markers and records the cells each zone covers. Mouse handling then
// looks the pointer up in the zones of the frame on screen, so it never
// re-derives the layout of a list or form.
//
// The log and results panes do not use zones: their rows are computed from
// the same geometry as the renderer (see mouse.go).

const (
	zoneBase = 5000 // first marker parameter; ansiRe accepts up to 4 digits
	zoneMax  = 4999 // registry size before it is reset
)

type zoneRect struct {
	name   string
	y      int
	x0, x1 int // x1 exclusive
}

var (
	zoneMu    sync.Mutex
	zoneIDs   = map[string]int{}
	zoneNames []string
	zoneRects []zoneRect // zones of the last frame returned by View
)

// zoneMark wraps s in the start and end markers of the zone called name.
// Use it on one terminal row; mark each row of a multi-row item separately.
func zoneMark(name, s string) string {
	e := zoneEdge(name)

	return e + s + e
}

// zoneEdge returns the marker of the zone called name. The same marker opens
// and closes a zone, so a renderer that writes a row piece by piece can emit
// it before and after the row.
func zoneEdge(name string) string {
	zoneMu.Lock()
	id, ok := zoneIDs[name]
	if !ok {
		if len(zoneNames) >= zoneMax {
			// Names come from list indices; a reset only drops names that are
			// no longer rendered (each frame registers its own again).
			zoneIDs = map[string]int{}
			zoneNames = zoneNames[:0]
		}
		id = len(zoneNames)
		zoneIDs[name] = id
		zoneNames = append(zoneNames, name)
	}
	zoneMu.Unlock()

	return "\x1b[" + strconv.Itoa(zoneBase+id) + "z"
}

// scanZones removes zone markers from a frame and returns the clean frame and
// the cells of every zone. A zone without an end marker on its row (clipped
// by truncation) ends at the end of that row.
func scanZones(frame string) (string, []zoneRect) {
	if !strings.Contains(frame, "z") || !strings.Contains(frame, "\x1b[") {
		return frame, nil
	}

	zoneMu.Lock()
	names := zoneNames
	zoneMu.Unlock()

	var (
		out   strings.Builder
		rects []zoneRect
	)
	out.Grow(len(frame))

	lines := strings.Split(frame, "\n")
	for y, line := range lines {
		if y > 0 {
			out.WriteByte('\n')
		}
		open := map[int]int{} // zone id -> start column
		col := 0
		for i := 0; i < len(line); {
			if line[i] == 0x1b && i+1 < len(line) && line[i+1] == '[' {
				j := i + 2
				for j < len(line) && line[j] >= '0' && line[j] <= '9' {
					j++
				}
				if j < len(line) && line[j] == 'z' && j > i+2 {
					n, err := strconv.Atoi(line[i+2 : j])
					if err == nil && n >= zoneBase && n-zoneBase < len(names) {
						id := n - zoneBase
						if x0, ok := open[id]; ok {
							rects = append(rects, zoneRect{name: names[id], y: y, x0: x0, x1: col})
							delete(open, id)
						} else {
							open[id] = col
						}
						i = j + 1
						continue
					}
				}
				// Any other CSI: copy through, zero width.
				k := i + 2
				for k < len(line) {
					c := line[k]
					k++
					if c >= 0x40 && c <= 0x7e {
						break
					}
				}
				out.WriteString(line[i:k])
				i = k
				continue
			}
			if line[i] == 0x1b {
				out.WriteByte(line[i])
				i++
				continue
			}
			r, size := utf8.DecodeRuneInString(line[i:])
			out.WriteString(line[i : i+size])
			col += runewidth.RuneWidth(r)
			i += size
		}
		for id, x0 := range open {
			rects = append(rects, zoneRect{name: names[id], y: y, x0: x0, x1: col})
		}
	}

	return out.String(), rects
}

// setFrameZones stores the zones of the frame View just returned.
func setFrameZones(rects []zoneRect) {
	zoneMu.Lock()
	zoneRects = rects
	zoneMu.Unlock()
}

// zoneAt returns the name of the zone under the cell (x, y) in the last frame.
func zoneAt(x, y int) (string, bool) {
	zoneMu.Lock()
	defer zoneMu.Unlock()

	for _, r := range zoneRects {
		if r.y == y && x >= r.x0 && x < r.x1 {
			return r.name, true
		}
	}

	return "", false
}

// zoneIndex parses "prefix:<n>" zone names. ok is false for other names.
func zoneIndex(name, prefix string) (int, bool) {
	rest, found := strings.CutPrefix(name, prefix+":")
	if !found {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	if err != nil {
		return 0, false
	}

	return n, true
}
