# Performance Troubleshooting

> **Content type**: Troubleshooting — speed and memory problems.
> **Audience**: All users
> **Verified**: 2026-12-28 — matches source code

## Purpose

Explain what takes time and memory in GoFLE, and what to do about it.

---

## Slow Indexing

When a file opens, GoFLE reads it once from start to end to find the lines. The time
depends mainly on the disk.

- Copy a log from a network mount to a local disk before you open it.
- A `.gz` log is unpacked to a temporary file first. This needs free disk space.

---

## High Memory Usage

GoFLE keeps the line index in memory, not the text: about 2.2 bytes per line for typical
logs and about 4.2 bytes when lines are longer than about 1 KiB. An index of 10 million
lines takes about 22 MB. Search results take memory too, about 8 bytes per match.

- Close the tabs you do not need.
- Clear a search that matches most of the lines (`Esc`).

If memory keeps growing with the same tabs open, [report it](index.md#reporting-issues).

---

## UI Lag

- Turn off **Settings → Appearance → Word wrap** for files with very long lines.
- A row shows at most 64 KB of a line, then a `… +N MB` marker. Copy still takes the whole
  line.

---

## Slow Search

A search reads the whole range of the file on all CPU cores.

- Set the **Range** filter to "Last N lines of file" when you need only recent lines.
- Use plain text instead of a regular expression where you can.
- In a regular expression, include a fixed word, for example `timeout after \d+`. Lines
  without this word are skipped quickly.
- A search with only the **Time** or **Levels** filter also reads every line of the range.

---

## Follow CPU Spike

Each new line of a followed log goes through the active search and filters. For a log with
thousands of new lines per second, clear the search or pause follow with `F`.

---

## File Opens Empty

- The file has no line break yet. The last line appears once the program writes the line
  break.
- The file is binary or not in UTF-8. Such bytes appear as `�`. Check it with
  `file app.log` and convert the text if needed:

```bash
iconv -f UTF-16 -t UTF-8 app.log > app-utf8.log
```

---

## Remote Download Stalls

See [SSH](ssh-connection.md#slow-initial-load) or [FTP](ftp-connection.md#slow-download).

---

## Related Information

- [Open Files](../user-guide/open-files.md)
- [Advanced Search](../user-guide/search-advanced.md)
- [Follow (Live Tail)](../user-guide/follow-tail.md)
