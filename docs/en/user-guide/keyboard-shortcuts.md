# Keyboard Shortcuts Reference

> **Content type**: Reference — keyboard shortcuts of the desktop app.
> **Audience**: All users
> **Verified**: 2026-12-28 — matches the key handlers in the code

## Purpose

Complete reference of all keyboard shortcuts for efficient GoFLE usage.

## GUI Shortcuts

Letter shortcuts work with any keyboard layout, Cyrillic included.

### File & Navigation

| Shortcut | Action | Context |
|----------|--------|---------|
| `Ctrl+O` | Open file(s) | Global |
| `Ctrl+R` | Recent files | Global |
| `Ctrl+G` | Go to line | Global |
| `Ctrl+W` | Close current tab | Global |
| `Ctrl+Tab` | Next tab | Global |
| `Ctrl+Shift+Tab` | Previous tab | Global |
| `Alt+1`–`Alt+9` | Jump to tab or group 1–9 | Global |
| `Ctrl+Shift+T` | Reopen a closed local file | Global |

### Search

| Shortcut | Action | Context |
|----------|--------|---------|
| `/` | Focus search box | Global |
| `Enter` | Execute search | Search field |
| `Esc` | Clear search / close dialog | Search field, dialogs |
| `Alt+C` | Toggle Match Case | Global |
| `Alt+R` | Toggle Regex | Global |
| `Alt+I` | Toggle Invert Match | Global |
| `\` | Focus AND field | Global |
| `F3` / `Alt+↓` | Next match | Global |
| `Shift+F3` / `Alt+↑` | Previous match | Global |
| `n` / `p` | Next / previous match | Outside text fields |
| `[` / `]` | First / last match | Outside text fields |
| `Alt+Home` | First match | Global |
| `Alt+End` | Last match | Global |

### Follow & View

| Shortcut | Action | Context |
|----------|--------|---------|
| `F` | Toggle Follow (Tail) | Global |
| `r` | Toggle Results Only view | Global |

### Help & Settings

| Shortcut | Action | Context |
|----------|--------|---------|
| `F1` | Open Help | Global |
| `?` | Show the shortcut list | Global |
| `Ctrl+,` | Open Settings | Global |

### Export

| Shortcut | Action | Context |
|----------|--------|---------|
| `Ctrl+S` | Save search results | Global |
| `Ctrl+Shift+S` | Save the whole log | Global |
| `e` | Save the search results, or the whole log if there are none | Outside text fields |
| `Ctrl+C` | Copy the selected text or lines | Log, results |
| `Ctrl+Shift+C` | Copy the selected lines in full | Log, results |

### Dialogs & Forms

| Shortcut | Action | Context |
|----------|--------|---------|
| `Esc` | Close dialog / blur focus | Any dialog |
| `Enter` | Submit form / apply filter | Forms |
| `Tab` / `Shift+Tab` | Next/previous field | Forms |

## Terminal Viewer

The keys of `gofle_cli` are in [CLI Viewer Keys](../cli-reference/cli-viewer-keys.md).

---

## Mouse Shortcuts

| Action | Result |
|--------|--------|
| Middle-click tab | Close tab |
| Drag tab | Reorder tabs |
| Drag splitter | Resize panes |
| Click result | Jump to line in log |
| Right-click log/results | Context menu |
| Right-click tab | Tab context menu |
| Right-click group label | Group context menu |
| Scroll wheel | Scroll pane |

## Customization

Shortcuts are **not currently customizable**. They are hardcoded in:
- GUI: `frontend/src/main.ts` and component files
- CLI: `cmd/gofle/internal/tui/*.go`

## Related Information

- [Search Basics](search-basics.md)
- [Advanced Search](search-advanced.md)
- [Tabs and Groups](tabs-groups.md)
- [Follow (Live Tail)](follow-tail.md)
- [CLI Viewer Keys](../cli-reference/cli-viewer-keys.md)