# CLI Viewer Keybindings

> **Content type**: Reference — keys of the `gofle_cli` terminal viewer.
> **Audience**: CLI users
> **Verified**: 2026-12-28 — matches `cmd/gofle/internal/tui/*.go`

## Purpose

List the keys and mouse actions of the terminal viewer. Press `?` in the viewer for a
short version.

---

## Navigation

| Key | Action |
|-----|--------|
| `↑` / `↓`, `k` / `j` | Scroll by one row |
| `←` / `→`, `h` / `l` | Scroll sideways |
| `PgUp` / `PgDn`, `Ctrl+U` / `Ctrl+D` | Scroll by one page |
| `Home` / `End` | Go to the top or the bottom |
| `g` | Go to a line number |
| `Tab` | Move between the log and the results |

---

## Search

| Key | Action |
|-----|--------|
| `/` | Open the search field |
| `\` | Open the AND field |
| `Tab` (in a field) | Switch between the two fields |
| `Alt+R`, `Alt+I`, `Alt+C` | Regex, invert match, match case |
| `n` / `p`, `F3` / `Shift+F3` | Next or previous match |
| `[` / `]` | First or last match |
| `x`, `Esc` | Clear the search |

Prefixes in the search field: `/pattern` is a regular expression, `!pattern` inverts the
match, `i:pattern` ignores case.

---

## Filters and Presets

| Key | Action |
|-----|--------|
| `A` | Advanced filters: Exclude, Nearby, Levels, Time, line range, context |
| `u` | Top unique; `Enter` goes to the first such line |
| `P` | Search presets |

In the filter form, `Tab` or arrows move between fields, `Enter` applies, `Ctrl+X` clears
the form, `Esc` cancels.

In the preset list, `Enter` loads a preset, `s` saves the current search and filters, `d`
deletes a preset, `Esc` closes the list.

---

## Tabs

| Key | Action |
|-----|--------|
| `o` | Open a recent log in this tab |
| `T` | Open a recent log in a new tab (`t` does the same in the list opened with `o`) |
| `S` | Connect to a server |
| `b` | Open another file on the same server |
| `Ctrl+Tab` / `Ctrl+Shift+Tab`, `Ctrl+PgDn` / `Ctrl+PgUp` | Next or previous tab |
| `1`–`9` | Go to tab N |
| `Ctrl+W` | Close the tab; closing the last one quits |
| `G` | Name of the tab group. Tabs with the same name have the same color |
| `Y` | Restore the saved tabs |

In lists, `G` goes to the end.

---

## View, Selection, Export

| Key | Action |
|-----|--------|
| `m` | Next layout: log and results, results only, log only |
| `s` | Split view on or off |
| `r` | Results only on or off |
| `w` | Word wrap on or off |
| `f` | Follow on or off |
| `v` | Start selecting lines; scroll to extend the selection |
| `c` | Copy the selection |
| `e` | Export to a file |

---

## Settings and Help

| Key | Action |
|-----|--------|
| `F2`, `,` | Settings: `Tab` moves, `Enter` saves, `Esc` cancels |
| `M` | Mouse capture on or off |
| `?`, `F1` | Help |
| `q`, `Ctrl+C` | Quit |

---

## Mouse

Mouse capture is on by default. The choice made with `M` is saved as `cli_mouse` in
`settings.json`. While capture is on, hold `Shift` and drag to select text with the
terminal. The terminal must report mouse events; most modern ones do.

| Action | Result |
|--------|--------|
| Wheel | Scroll the pane under the pointer |
| Click a log row | Move the focus to the log |
| Drag on log rows | Select lines |
| Double-click a log row | Select that line |
| Click a result | Scroll the log to that line |
| Double-click a result | The same, and move the focus to the log |
| Click or drag a scrollbar | Go to that position |
| Click a tab | Switch to it |
| Middle-click a tab | Close it |
| Click in a list or form | Select the item or field |
| Double-click in a list | Open the item |

---

## Tab Row and Status Line

- The tab row appears when two or more tabs are open and the terminal is at least 60
  columns wide and 18 rows high.
- The status line shows only the key hints that fit the width.

---

## Match Colors

| Match | Color |
|---------|-------|
| Main query | Gold |
| AND field | Green |
| Nearby | Cyan |
| Exclude | Red, off by default |

Turn each kind on or off in the settings (`F2`).

---

## Related Information

- [CLI Overview](cli-overview.md)
- [CLI Commands](cli-commands.md)
- [CLI Examples](cli-examples.md)
- [Keyboard Shortcuts](../user-guide/keyboard-shortcuts.md)
