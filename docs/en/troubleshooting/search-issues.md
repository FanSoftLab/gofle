# Search Issues Troubleshooting

> **Content type**: Troubleshooting — search and filter problems.
> **Audience**: All users
> **Verified**: 2026-12-28 — matches `pkg/search`

## Purpose

Explain why a search finds nothing or finds the wrong lines.

---

## No Results

1. Check the options next to the search field: **Match case** (`Alt+C`), **Regex** (`Alt+R`)
   and **Invert match** (`Alt+I`).
2. Look at the filter chips above the results. A highlighted chip is active.
3. If the second field is filled in, check if it is set to AND.
4. Check that the **Range** filter covers the lines you need.
5. If **Require timestamp** is on in the Time filter, lines without a recognized timestamp
   are dropped.

---

## Regex Error

GoFLE uses the [RE2 syntax](https://github.com/google/re2/wiki/Syntax) of Go. While the
pattern is not valid, the field shows an error and the search does not run.

| Not supported | Use instead |
|---------|-------------------|
| Lookahead and lookbehind: `(?=…)`, `(?!…)`, `(?<=…)` | The AND field, the **Exclude** filter |
| Backreferences: `\1` | None |

- To find special characters as plain text, turn Regex off or put `\` before them: `\[error\]`.
- A pattern can have at most 256 characters.

---

## Advanced Filters Not Working

- Click **Apply** after you change a filter.
- **Nearby** needs a pattern and a window from 1 to 200 lines.
- **Levels** looks for `ERROR`, `WARN` and similar words near the start of the line. If the
  level comes later in the line, use plain search.
- **Time** understands RFC 3339 and syslog-like timestamps. Enter dates as `YYYY-MM-DD`.
- **Range → From cursor down** starts at the first visible line of the log.
- With an empty search field, the filters apply to all lines.

---

## Highlighting Not Showing

1. Check the switches under **Settings → Search → Highlight terms in log**. Highlighting of
   the Exclude patterns is off by default.
2. With **Invert match** on, the lines found do not contain the pattern, so there is nothing
   to mark.

---

## Match Navigation Broken

`F3` and `Shift+F3` move through the lines in the results. If the counter shows 0, there is
nowhere to go. The single keys `n`, `p`, `[` and `]` do not work while the cursor is in a
text field.

---

## Case Sensitivity Wrong

Case is ignored unless **Match case** (`Alt+C`) is on. The state for new tabs is set in
**Settings → Viewer**.

---

## AND Field Ignored

The second field works as AND or OR; the switch is next to it. With OR, it adds lines
instead of removing them. The default is OR and can be changed in **Settings → Search**.

---

## Related Information

- [Search Basics](../user-guide/search-basics.md)
- [Advanced Search](../user-guide/search-advanced.md)
- [Search Settings](../configuration/settings-ui.md#search)
