package shared

import (
	"strings"
	"unicode"
)

// TerminalSafe makes untrusted text safe to print to a terminal: it drops
// control characters (C0 including ESC, DEL, C1) and Unicode bidi controls.
// Without ESC no escape sequence can start, so text from a log line, a remote
// file name or a server error cannot set the clipboard (OSC 52), retitle the
// window, plant a hyperlink (OSC 8) or redraw the screen. Tabs become spaces.
func TerminalSafe(s string) string {
	if isPlainASCII(s) {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))

	for _, r := range s {
		switch {
		case r == '\t':
			b.WriteByte(' ')
		case r == unicode.ReplacementChar, unicode.IsControl(r), isBidiControl(r):
			continue
		default:
			b.WriteRune(r)
		}
	}

	return b.String()
}

func isPlainASCII(s string) bool {
	for i := range len(s) {
		if s[i] < 0x20 || s[i] >= 0x7f {
			return false
		}
	}

	return true
}

// isBidiControl reports the embedding/override/isolate controls that can make
// displayed text read differently from its bytes ("Trojan Source").
func isBidiControl(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F || r == 0x061C
}
