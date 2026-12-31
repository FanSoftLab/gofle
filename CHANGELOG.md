# Changelog

All notable changes to this project are documented in this file.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed

- **Regex search is much faster when most lines contain the fixed part of the
  pattern**, for example `latency=[89]\d{2}ms`, or when it has none. The matches
  are the same as before.
- **Large files open faster.** Several CPU cores now index the file.
- **Less memory after a search with millions of matches.** GoFLE returns the
  memory of the old result to the system.

### Fixed

- **The last line is shown even if it does not end with a line break.** While a program
  is still writing the line, its text, the search results and the error and warning
  counts follow it.

## [2.2.2] - 2026-12-28

### Added

- **Complete documentation in Ukrainian** in `docs/uk`. Pages in both languages now
  match the current commands, keys and settings.

### Fixed

- **The CLI no longer prints "interrupted, winding down" on a normal exit.** The
  message sometimes appeared after a command had finished.
- **A silent FTP server no longer hangs the app.** Connecting stops after 30 s
  and can be cancelled. Directory listings over SSH and FTP stop after 60 s.
- **The desktop app and the CLI keep each other's changes.** Saving settings in
  one no longer removes recent files, input history and settings that the other
  saved meanwhile.
- **A lost master key is not replaced silently.** If the OS credential store no
  longer has the key, GoFLE logs a warning and keeps the stored passwords
  untouched. Delete `secret.keyring` to start with a new key.
- **IPv6 servers.** `ssh://[::1]/path` and addresses such as `::1` in the
  connect form work.
- **A slow tab no longer delays the others.** Following continues in the other
  tabs during a long search in one of them.
- **SSH tail after a rotation** could stop with an internal error.
- **`gofle ftp --help` and the connect form show the real TLS default.** An FTP
  login saved without a TLS mode is opened with explicit FTPS, not plain FTP.
- **`install.sh`** passes `--interactive` to sudo only when it was given, and
  `install.sh` and `update.sh` report a missing binary.

### Changed

- **Regex highlighting runs in the Go backend.** A pattern such as `(a+)+$` could
  freeze the window.
- **The highlight cache is limited by size**, not by the number of lines.
- **`gofle.log` is limited to 5 MB.** The previous part is kept as `gofle.log.1`.

### Security

- **The CLI does not use another user's saved password.** `ssh://bob@host` used
  the login saved for `alice@host`, and the terminal viewer could pick a login of
  another host with a similar name.
- **A password saved for FTPS is not sent over plain FTP.**
- **SSH directory listings are limited to 64 MB**, so that a server cannot fill
  the memory.

## [2.2.1] - 2026-12-23

### Fixed

- **Regex matches are highlighted in the desktop app.** The log marked only
  plain-text matches; a pattern such as `timeout|refused` found lines but did not
  mark the text.
- **Error and warning counters after a session restore.** The status bar could
  show `E:0 W:0`, the counts of another tab, until the file grew.
- **`gofle_cli session restore` opens all saved tabs.** It opened only the active
  one, and closing the viewer then saved the session without the others.
- **Tab groups in the terminal viewer.** A new tab no longer joins the group of
  the tab before it, and an open tab gets its saved group back on restore.

## [2.2.0] - 2026-12-23

### Added

- **"Remember passwords" in the TUI settings** (F2 or `,`), the same
  setting as in the desktop app; `n` deletes the stored passwords.
- **Full license texts in the app.** **Help → Licenses → Full license texts**
  shows the license of GoFLE and of everything in it: Go, the Go modules and the
  code of other projects inside them, fonts and icons. The same file is in the
  CLI archives and is released as `gofle-third-party-licenses.txt`.
  `scripts/collect-licenses.sh` writes it, and `scripts/release.sh` stops when it
  is out of date.
- **LGPL notice for the Linux desktop app.** GTK, WebKitGTK and the other system
  libraries it links to are listed in **Help → Licenses** with the LGPL 2.1 text.
  Cascadia Code is now the unmodified file of the official release 2407.24.
- **CLI companion (`gofle`).** A terminal companion that reuses the Go backend to
  open a log — local, or over `ssh://` / `ftp://` — in an interactive Bubbletea
  viewer. Commands: `gofle [target]`, `gofle version`, `gofle ssh [flags] <host>`,
  `gofle ftp [flags] <host>`, and `gofle recent` / `gofle recent open <n>` /
  `gofle recent clear` (recent files shared with the GUI).
- **FTP / FTPS transport.** Files can now be opened over `ftp://` as well as
  `ssh://`. FTPS (explicit/implicit) pins the server certificate in the
  `ftp_certs` trust store; an unknown certificate is confirmed before trust, and
  a changed one is rejected as a possible MITM.
- **Mouse in the terminal viewer.** The wheel scrolls the pane under the
  pointer. Click a log row to focus it, drag to select lines, double-click to
  select one line. Click a result to scroll the log to it; double-click also
  moves focus to the log. Scrollbars accept clicks and drags. Tabs switch on
  left click and close on middle click. In overlays (lists, forms) a click
  picks an item and a double-click opens it. Key `M` turns mouse capture off
  and on; the choice is saved as `cli_mouse` in `settings.json` (default on).
  While capture is on, hold `Shift` to select text with the terminal.
- **Terminal viewer layout.** A tab row (when two or more tabs are open), pane
  headers, scrollbars for the log and results panes, and a status line that
  shows only the hints that fit the terminal width.

### Changed

- **The results pane keeps its share of the window.** Its size is saved in
  percent, separately for the horizontal and vertical layout, and both panes
  always keep a minimum size. Before, a size in pixels from a large window did
  not fit in a smaller one. A size saved by an older version is reset to half.
- **Results as a side panel in a small window.** When two panes do not fit
  (window up to 800 px wide, or up to 560 px high with panes one above the
  other), the log has the whole window and the results slide over it. A search
  opens the panel; a click on a result, `Esc` or `R` closes it.
- **Faster resizing.** Resizing the window or dragging the divider between the
  panes no longer rebuilds all rows at every step.
- **One list of search presets.** The desktop app now keeps presets in
  `search_presets.json`, as the CLI does. Presets of older versions are moved
  there at the first start. Saving under a taken name asks before replacing.
- **Any readable log can be opened,** for example from `/opt` or `/mnt`. Before,
  only the home, current, temporary and `/var/log` directories worked.
  Directories, devices and pipes are refused.
- **Smaller line index.** Line offsets are stored in blocks of 64 lines with
  2- or 4-byte deltas: about 2.2 bytes per line for typical logs instead of 8
  (100M lines: ~220 MB instead of ~800 MB). Lines longer than ~1 KiB cost
  about 4.2 bytes.
- **Faster regex search.** Lines that cannot contain a literal required by the
  pattern skip the regex engine; patterns that are plain literal alternations
  skip it completely. Results are unchanged.
- **Faster case-insensitive search.** ASCII and non-ASCII (for example
  Cyrillic) queries find candidates with vectorized byte search instead of
  decoding every character. Non-ASCII queries start from their rarest letter.
- **Faster AND, exclude, level, time and Nearby filters.** Filters read runs
  of neighbouring lines in one pass instead of one read per line. The Nearby
  filter reads each group of overlapping windows once.
- **Desktop log view.** Scrolling with the wheel and keys moves by real row
  heights, so the step stays the same with word wrap and in very large files.
  Only visible rows block a frame; rows outside the view load in the
  background.
- **Faster search with many matches in the desktop app.** Results are no longer
  copied several times, and progress events are limited to ten per second.
  Changing only filters or the AND pattern reuses the previous scan.
- **ERROR/WARN counters appear at once.** The first count reads the totals
  collected during indexing instead of the whole file.

### Removed

- **Web mode (`-web`).** GoFLE no longer runs as an HTTP + WebSocket server
  for a browser. Use the desktop app or the CLI companion (`gofle`).
  `GOFLE_WEB_TOKEN` is ignored.
- **Syntax colouring of log text in the desktop app.** Dates, IPs, URLs, JSON
  keys, levels and other tokens are no longer coloured; search matches are
  still highlighted. Rendering is faster, most on long lines. The TUI never
  coloured log text.

### Fixed

- **Desktop layout in small windows.** Below about 1180 px the search box moves
  to a second toolbar row; before, the match navigation and save buttons were cut
  off. The status bar stays on one line, dialogs taller than the window scroll,
  and the window cannot be made smaller than 640×480.
- **Desktop dialogs and the keyboard.** `Esc` closes every dialog and menu and no
  longer clears the search behind it. Focus moves into the dialog and back,
  `Tab` stays inside, `Enter` submits (go to line, connect, rename), and
  single-key shortcuts do not act on the log under a dialog. `F1` opened the help
  and the shortcut list on top of each other; the list is now only on `?`.
- **`Ctrl+W`, `Ctrl+Tab` and `Ctrl+Shift+Tab`** work in the desktop app; the help
  listed them, but they did nothing.
- **Desktop shortcuts work with a Cyrillic layout.** Before, `Ctrl+O`, `Alt+R`,
  `f`, `/` and the others needed a Latin one. `Ctrl+,` (settings) and
  `Ctrl+Shift+S` (save the whole log), listed in the docs, now exist. `Ctrl`
  with a single-key shortcut (`Ctrl+F`) no longer triggers it.
- **`Ctrl+Shift+T` stopped working after "Close all tabs"**, even a cancelled one.
- **Layout jump at startup.** The desktop window stays plain until the saved
  theme, language and pane layout are applied.
- **"Results only" in the desktop app** now gives the results the whole window.
- **"System" theme.** The app follows a change of the system theme while it is
  running, and no longer opens with a dark window on a light system.
- **White flicker in the dark theme** while the desktop window is resized or
  opened, also when a maximized window is restored: the window, the web view
  and the first frame of the page now have the background of the theme.
- **Log context menu** stays inside the window.
- **Light theme:** search matches and the selected pane layout were white on a
  pale background. The dark theme has lighter secondary text. Small buttons are
  now at least 24×24 px.
- **Remote logs over 100 MB could be corrupted.** Parallel SSH and FTP
  downloads wrote to the wrong places in the local copy, and FTP could crash.
  Every part is now checked; if one is incomplete, the file is downloaded again
  in one stream.
- **Live tail stopped when logrotate renamed the log.** Local tabs now switch to
  the new file as soon as it has content, in the desktop app and the TUI. The
  TUI also repeats the search after a rotation instead of keeping old matches.
- **Large `.gz` logs were cut at 10 GB without notice.** The desktop app and the
  TUI now warn that the end of the log is missing.
- **FTP logs appeared twice.** The live tail started from the beginning of the
  file and appended a second copy.
- **Live tail did not recover from a dropped connection.** SSH and FTP tabs now
  reconnect. They stop if the host key or certificate changed or the server
  rejects the login.
- **Saving a log over itself erased it.** The desktop app and the TUI now
  refuse to export to the file being viewed. An export also stops with an error
  if the log is rotated meanwhile, instead of mixing old and new lines.
- **"OR" search worked as "AND" in the desktop app.** A search with only the
  second pattern filled in now works too.
- **New lines in a tailed log ignored filters.** Exclude, level, time, Nearby,
  line range and context now apply to appended lines, also after a rotation.
- **ERROR/WARN counters were wrong in growing logs** longer than 1000 lines.
- **Browsing remote directories could lock the host out.** Only failed
  connections count towards the limit now.
- **Restored FTPS tabs did not find their trusted certificate**, and FTP
  without an explicit TLS mode used implicit instead of explicit TLS.
- **Opening one file twice at the same moment created two tabs.**
- **`gofle presets import` lost most filters of desktop presets.** Only the name
  and the levels were kept.
- **A damaged `search_presets.json` was overwritten** when a preset was saved.
  GoFLE now reports an error and keeps the file.
- **Highlighting of the second, Nearby and exclude patterns** could break the
  line when the pattern matched HTML markup such as `span` or `amp`.
- **Window froze on files with multi-megabyte lines.** With word wrap on, a
  line of 1 MB or more (for example in a `.jsonl` session log) blocked the UI
  for minutes, also when such a tab was restored at startup. A row now shows
  at most 64 KB of the line, followed by a `… +N MB` marker. Copy still copies
  the full line.
- **CLI no longer writes FTPS certificate pins into the SSH `known_hosts`.**
  The TUI, `gofle open`, `gofle ftp` and `gofle recent` pinned FTPS
  certificates in `known_hosts`; one such line made every later SSH connection
  fail (`knownhosts: missing key type pattern`), and an FTP host that also had
  an SSH key was reported as a possible MITM. Pins now go to `ftp_certs`, the
  store the desktop app uses; existing stray lines are moved there on start.
- **TUI asks to trust an unknown FTPS certificate** instead of failing the
  connection, and `gofle open ftp://…` asks too. The trust prompt is now also
  shown while browsing a remote directory (it was answered blind before).
- **Help → Licenses was out of date.** It now lists what ships in GoFLE (Go
  runtime, credential-store and WebView modules, Medeo Mono, Feather and Font
  Awesome icons) and no longer lists build tools. Search highlighting in the
  help window no longer breaks on queries such as `amp` or `lt`.
- **CLI viewer: trusting an unknown SSH host while opening a file looped.**
  Pressing `y` re-ran the open without saving the key, so the prompt came back.
  The key is now saved first.
- **SSH/FTP connection rate limiting bug.** The first failed connection attempt incorrectly triggered an immediate 5-minute lockout due to `lockedUntil` being set unconditionally in `recordConnFailure`. Now lockout only occurs after the configured number of failed attempts (default 20).
- **Default rate limit values increased** to be less aggressive for normal use: max attempts 5→20, window 15→5 min, lockout 5→1 min.
- **Jump to a selected search result with word wrap on.** In the terminal
  viewer, navigating the results pane (arrows, Enter, next/previous) and the
  goto-line prompt now position the log pane in visual rows: a match can no
  longer land below the viewport when the lines above it soft-wrap, and a stale
  wrapped-row offset no longer hides the first rows of the target line. In the
  desktop/web UI, clicking a result, next/previous match, and go-to-line jump
  through the wrap-safe content anchor, so the target row stays in place while
  row heights are measured (previously the jump could stop well above the
  target in unvisited regions of wrapped logs).
- **Flicker when opening or scrolling large files (desktop/web).** The log view
  keeps the current rows on screen until all rows of the new position are
  loaded, so it no longer goes blank while data arrives.
- **`Shift+F3` (desktop/web) went to the next match.** It now goes to the
  previous match, as documented. The tooltips of the next and previous buttons
  were swapped and are corrected.
- **Result selection in the desktop/web results pane** scrolls the log to the
  line without an extra backend call and pauses follow mode, so new lines do
  not move the log away from the selected result.
- **Word wrap in the terminal viewer** lost two characters at the end of each
  wrapped row.

### Security

- **Settings and the secret key are written atomically.** A crash or a full disk
  can no longer leave a truncated `secret.key`, settings or recent list.
- **Remote directory browsing is tied to the login.** Switching the user on the
  same host no longer reuses the previous user's connection. Directory names
  that look like `find` options are no longer passed to it as options.
- **Local copies of remote logs are removed on exit**, also when the connection
  does not close in time.
- **Go 1.27.5**, which fixes GO-2026-7052 (`net/http`) and GO-2026-7038
  (`encoding/json`).
- **Help window links open in the system browser.** Links on the Licenses page
  had no handler, so a click could load a third-party page inside the app
  window, next to the backend bindings. They now go to the system browser (web
  mode: a new tab), and only `https://` links are followed.
- **Terminal escape injection in the CLI viewer.** A log line, a remote file
  name or a server error could carry OSC/DCS escape sequences to the terminal
  (OSC 52 clipboard write, window title, OSC 8 links): the escape filter did not
  recognize OSC and let a stray ESC through. Escape sequences are now removed,
  any remaining ESC is dropped, and file names, listings and error text are
  cleaned before display in the TUI and in `gofle` command output.
- **Exports are created with mode 0600** (TUI `e` and desktop export), not
  0644: they copy log content.
- **Web mode requires an access token.** `-web` now prints a URL with a random
  per-run token (or `GOFLE_WEB_TOKEN`); the browser trades it for an HttpOnly
  `SameSite=Strict` cookie, scripts send `Authorization: Bearer <token>`. CORS
  `*` is gone, cross-origin requests and WebSocket handshakes are refused, and
  unknown `Host` names are rejected (DNS rebinding). Before this, any website
  open in the same browser could read local files and the decrypted SSH/FTP
  credentials through the API.
- **Web mode listens on `127.0.0.1:8080` by default** (was all interfaces,
  `:8080`). A non-loopback address prints a plain-HTTP warning.
- **FTPS pin is checked on resumed TLS sessions.** The pin moved from
  `VerifyPeerCertificate` (skipped on resumption) to `VerifyConnection`.
- **Web uploads go to a private per-upload temp directory** instead of being
  renamed into the shared temp dir, where they could overwrite a same-name file.
- **Master key moved to the OS credential store.** The key that encrypts stored
  SSH/FTP credentials is now kept in Secret Service/KWallet, macOS Keychain or
  Windows Credential Manager when available; `secret.key` is replaced by a
  `secret.keyring` marker. Without a store (or with `GOFLE_KEYRING=off`) the file
  is used as before. If the marker exists but the store is unreachable (e.g. the
  CLI over SSH), GoFLE runs without stored passwords instead of making a new key.
- **Stored passwords no longer reach the UI.** Recent entries, the saved session
  and tab info carry `has_password` instead of the password; the backend fills
  it in on connect. This also covers the web API (`/api/recent`, `/api/session`).
- **"Remember passwords" setting.** Turning it off stops storing passwords and
  key passphrases and deletes the stored ones.
- **New credential format `v2:`** (AES-256-GCM, HKDF key). The old Argon2id step
  ran with an empty salt and added only startup cost. Old values are rewritten
  on start; older GoFLE builds cannot read the new ones.
- **Config permissions enforced.** The config directory is set to 0700 and its
  files to 0600 on every start.
- **Web uploads are deleted** when their tab closes, or on exit when tabs are not
  saved.

## [2.0.0] - 2026-10-04

### Added

- Cross-platform desktop log viewer (Linux/macOS/Windows) built with Wails v2 and Go.
- Byte-offset file indexer with random line access and live tail / follow for very large logs.
- Parallel regex and substring search engine with an LRU compiled-regex cache.
- Remote log streaming over SSH with host-key verification (known_hosts).
- AES-GCM encryption of stored SSH secrets at rest.
- Session restore, search-pane layout persistence, and per-item input-history management.

### Security

- Shell-injection hardening on SSH cat/tail paths; configurable remote path validation.