package main

import (
	"fmt"
	"regexp"
	"unicode/utf8"
)

// maxHighlightLines bounds one HighlightRegex call; the page asks for the rows
// it shows, which are far fewer.
const maxHighlightLines = 2000

// HighlightRegex returns the matches of pattern in every line as a flat list of
// start, end pairs in UTF-16 units, the way JavaScript indexes strings. The page
// must not run user patterns itself: its RegExp backtracks, and a pattern such
// as (a+)+$ can freeze the window. Case is ignored, as in all highlighting.
func (a *App) HighlightRegex(pattern string, lines []string) ([][]int, error) {
	if len(pattern) > maxRegexLen {
		return nil, fmt.Errorf("regular expression too long (max %d characters)", maxRegexLen)
	}

	if len(lines) > maxHighlightLines {
		return nil, fmt.Errorf("too many lines to highlight (max %d)", maxHighlightLines)
	}

	re, err := regexp.Compile("(?i)" + pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regular expression: %w", err)
	}

	out := make([][]int, len(lines))
	for i, line := range lines {
		out[i] = matchesUTF16(re, line)
	}

	return out, nil
}

func matchesUTF16(re *regexp.Regexp, line string) []int {
	res := []int{} // not nil, which the page would get as null
	pos, units := 0, 0

	// to converts byte offsets, which come in ascending order.
	to := func(offset int) int {
		for pos < offset {
			r, size := utf8.DecodeRuneInString(line[pos:])
			if r > 0xffff {
				units++
			}

			units++
			pos += size
		}

		return units
	}

	for _, m := range re.FindAllStringIndex(line, -1) {
		if m[0] < m[1] {
			res = append(res, to(m[0]), to(m[1]))
		}
	}

	return res
}
