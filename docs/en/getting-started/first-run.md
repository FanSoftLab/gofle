# First Run

> **Content type**: Task — launch GoFLE and open your first log file.
> **Audience**: All users
> **Prerequisites**: [Installation complete](install-docker.md) — the `gofle` binary is in `dist/` (Docker build) or `build/bin/` (local build)
> **Verified**: 2026-10-29 — tested on Linux, macOS, Windows

## Purpose

Launch GoFLE for the first time and open a log file using the GUI or command line.

## Procedure

### Option 1: Launch GUI and Open File

1. Start GoFLE:
   ```bash
   ./dist/gofle        # Docker build
   ./build/bin/gofle   # local build
   ```

2. The main window opens with an empty state showing:
   - "Open a log to get started"
   - Drop zone for drag-and-drop
   - Toolbar with Open, Recent, Remote, Go to Line, Help, Settings

3. Open a log file:
   - **Drag and drop** a `.log` or `.txt` file onto the window, OR
   - Press `Ctrl+O` and select one or more files, OR
   - Click the **Open** toolbar button (folder icon)

4. The file opens in a new tab. The line-offset index is built first; for a large file this takes a few seconds. The log content appears in the upper pane.

### Option 2: Open File from Command Line

```bash
# Open one or more files in the desktop app
gofle /var/log/syslog /home/user/app.log

# Open a remote file in the terminal viewer
gofle_cli ssh user@host --remote /var/log/nginx/access.log
gofle_cli ftp user@host --remote /path/to/log.txt
```

The desktop app opens each file in its own tab. It takes local files only; open remote
logs with the **Open remote log** button or with `gofle_cli`.

## Expected Result

- GoFLE window opens
- Selected file(s) load in tabs
- Status bar shows file name, size, line count
- Follow button shows "Follow: ACTIVE" (new lines appear automatically)

## Verification

1. Open a known log file (e.g., `/var/log/syslog` or any `.log` file)
2. Confirm log lines appear in upper pane
3. Type a search term in the search box (in the toolbar)
4. Press `Enter` — results appear in lower pane
5. Press `F` — follow toggles (status bar changes)

## Next Steps

- [Search Basics](../user-guide/search-basics.md)
- [Follow (Live Tail)](../user-guide/follow-tail.md)
- [Open Remote (SSH)](../user-guide/open-remote-ssh.md)
- [Keyboard Shortcuts](../user-guide/keyboard-shortcuts.md)

## Troubleshooting

| Symptom | Cause | Resolution |
|---------|-------|------------|
| Window opens but empty | No file opened | Use `Ctrl+O` or drag file |
| "Failed to open file" | Permission denied | Check file read permissions |
| Binary crashes on start | Missing system libs (Linux) | Install prerequisites from [Prerequisites](prerequisites.md) |

## Related Information

- [Open Files](../user-guide/open-files.md)
- [Search Basics](../user-guide/search-basics.md)
- [Configuration](../configuration/settings-ui.md)