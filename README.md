<div align="center">

<img src="build/appicon.png" alt="" width="96" height="96">

# GoFLE

**Open, search and follow multi-gigabyte logs, local or over SSH and FTP.**

A desktop app and a terminal viewer for Linux and Windows. Builds on macOS.

[![Release](https://img.shields.io/github/v/release/FanSoftLab/gofle)](https://github.com/FanSoftLab/gofle/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/FanSoftLab/gofle)](https://go.dev/)
[![Go Report Card](https://goreportcard.com/badge/github.com/FanSoftLab/gofle)](https://goreportcard.com/report/github.com/FanSoftLab/gofle)
[![License](https://img.shields.io/github/license/FanSoftLab/gofle)](./LICENSE.md)

[Install](#install) ·
[First steps](#first-steps) ·
[Search](#search) ·
[Remote logs](#remote-logs-ssh-and-ftp) ·
[Terminal viewer](#terminal-viewer) ·
[Build](#building-from-source) ·
[Docs](docs/index.md) · [Документація](docs/uk/index.md)

<img src="assets/gui-dark.png" alt="GoFLE window in the dark theme: api.log on the left with matches for the regex timeout|refused highlighted, the list of matching lines on the right" width="100%">

</div>

GoFLE (Go Fast Log Explorer) is for logs that are too big for a text editor. It
reads the file from disk where it is, so a 10 GB log does not need 10 GB of RAM.
The idea comes from [glogg](https://github.com/nickbnf/glogg); the code is Go and
[Wails](https://wails.io/).

## What it does

- **Opens huge files.** Only line positions stay in memory, about 2.2 bytes per
  line. The text is read when you scroll to it. `.gz` and `.tar.gz` open directly.
- **Shows matches next to the log.** Results have their own pane. Click a match to
  jump to its place in the full file.
- **Follows live logs**, including files that logrotate renames or truncates.
- **Reads remote logs** over SSH and FTP/FTPS in the same window as local ones.
- **Keeps many files in order** with tabs, colored groups and session restore.
- **Works in the terminal too.** `gofle_cli` shares settings, recent files and
  search presets with the desktop app.

The interface is in English and Ukrainian, with light, dark and system themes.
GoFLE does not edit logs or collect them on a server, and it does not parse JSON fields.

## Install

Download a file from the
[latest release](https://github.com/FanSoftLab/gofle/releases/latest):

| System | Desktop app | Terminal viewer |
| --- | --- | --- |
| Linux x86-64 | `gofle-linux-amd64` | `gofle_*_Linux_x86_64.tar.gz` |
| Linux ARM64 | [build from source](#building-from-source) | `gofle_*_Linux_arm64.tar.gz` |
| Windows x86-64 | `gofle-windows-amd64.exe` | `gofle_*_Windows_x86_64.zip` |
| Windows ARM64 | [build from source](#building-from-source) | `gofle_*_Windows_arm64.zip` |
| macOS | [build from source](#building-from-source) | [build from source](#building-from-source) |

On Linux, the desktop app needs WebKitGTK 4.1:

```bash
sudo apt install libwebkit2gtk-4.1-0    # Debian / Ubuntu
curl -LO https://github.com/FanSoftLab/gofle/releases/latest/download/gofle-linux-amd64
chmod +x gofle-linux-amd64
./gofle-linux-amd64 /var/log/syslog
```

On Windows, the desktop app needs the
[WebView2 runtime](https://developer.microsoft.com/microsoft-edge/webview2/).
`checksums.txt` in the release has the SHA-256 sums of all files.

## First steps

1. Open a file with `Ctrl+O`, or drop it on the window.
2. Press `/`, type `ERROR` and press `Enter`.
3. Move between matches with `F3` and `Shift+F3`.
4. Press `F` to follow new lines.

`F1` opens the built-in help, `?` shows all shortcuts.

<details>
<summary><b>Main keyboard shortcuts</b></summary>

| Shortcut | Action | Shortcut | Action |
| --- | --- | --- | --- |
| `Ctrl+O` | Open files | `/` | Focus search |
| `Ctrl+R` | Recent files | `F3` / `Shift+F3` | Next / previous match |
| `Ctrl+W` | Close tab | `Alt+Home` / `Alt+End` | First / last match |
| `Ctrl+Shift+T` | Reopen closed tab | `Alt+R` | Regex |
| `Ctrl+Tab` | Next tab | `Alt+C` | Match case |
| `Ctrl+G` | Go to line | `Alt+I` | Invert match |
| `F` | Follow | `Ctrl+S` | Save search results |

Full list: [keyboard shortcuts](docs/en/user-guide/keyboard-shortcuts.md).

</details>

## Search

<img src="assets/gui-light.png" alt="GoFLE window in the light theme: a search for connection refused AND attempt=1, with the results below the log" width="100%">

Search for plain text or a regular expression. All CPU cores share the work, and
results appear while the scan is still running. Then narrow the list down:

| Filter | Keeps |
| --- | --- |
| **AND / OR** | Lines that also match, or match instead, a second pattern |
| **Nearby** | Matches with another pattern within N lines |
| **Levels** | Only the chosen levels, for example ERROR and WARN |
| **Time** | Lines with a timestamp in the given window |
| **Exclude** | Lines without the patterns you list |
| **Range** | The whole file, from the cursor, or between two line numbers |

You can also show context lines around each match, count the most frequent match
texts (**Top**), save a set of filters as a **preset**, and export the matches.

<details>
<summary><b>Search pipeline and per-filter cost</b></summary>

```text
Primary query ──► parallel index scan ──► Secondary AND (same line)
                                      ──► Exclude patterns
                                      ──► Level filter (ERROR/WARN/…)
                                      ──► Time from/to (timestamp heuristic)
                                      ──► Nearby window (before | after | either)
                                      ──► Line range / from-cursor
                                      ──► Results pane (+ optional context)
                                      ──► Top unique (optional)
```

| Mode | What it does | Performance notes |
| --- | --- | --- |
| **Substring / Regex** | Match each line | Parallel workers; a regex without metacharacters runs as substring; lines without a required literal are skipped; the rest go through a DFA built from the pattern |
| **Case / Invert** | Sensitivity and non-match mode | Applied in the engine, no second pass |
| **Secondary AND** | Line must also match a second pattern | Refines primary hits when only AND or the filters change |
| **Nearby** | Another pattern within N lines | One post-pass; overlapping windows read once; window ≤ 200 |
| **Levels** | Keep ERROR / WARN / INFO / DEBUG / OTHER | Prefix scan of match lines only |
| **Time** | Keep lines with a timestamp in range | RFC 3339 and syslog-like layouts; optional "require timestamp" |
| **Exclude** | Drop lines matching any exclude pattern | Same matcher stack as AND; optional regex |
| **Range** | Whole file, from/to cursor, or line numbers | Uses `SearchRange`, scans less |
| **Context** | ±K lines around each visible match | Rendered in-row; list length unchanged |
| **Top** | Count duplicate match texts | Batches of 200; scans at most 20 000 matches |
| **Presets** | Named snapshots of advanced filters | Shared by the desktop app and the CLI (`search_presets.json`) |

Defaults (context lines, nearby mode and window, exclude-as-regex, timestamp
requirement, Top limit, highlight toggles) are in **Settings → Search**. Empty
advanced filters give plain primary + AND search.

</details>

## Remote logs (SSH and FTP)

Click **Open remote log** (the cloud icon) and enter a host, or pass a URL to the terminal viewer:
`gofle_cli ssh://deploy@logs.example.com/var/log/app.log`. GoFLE copies the file to a
local temp file and keeps adding new lines, so search and follow work as usual.

| | SSH (`ssh://`) | FTP / FTPS (`ftp://`) |
| --- | --- | --- |
| Sign-in | Password or private key | Password |
| New lines | Streamed as they are written | Checked every 30 s |
| Encryption | Always | None, `explicit` or `implicit` TLS |

The first time you connect, GoFLE shows the SHA-256 fingerprint of the host key or
certificate and asks you to confirm it. If it changes later, GoFLE refuses to connect.

## Terminal viewer

<img src="assets/tui.png" alt="gofle_cli in a terminal: tabs on top, the log on the left and matches for timeout or refused on the right" width="100%">

```bash
gofle_cli /var/log/syslog                                      # open a file
gofle_cli ssh deploy@logs.example.com                          # browse the server, pick a file
gofle_cli ssh deploy@logs.example.com --remote /var/log/app.log --dump | grep error
gofle_cli recent                                               # recent files
```

Press `?` in the viewer for help. The CLI asks for passwords without showing them
and has no `--password` flag, so passwords stay out of the shell history.

<details>
<summary><b>All commands and flags</b></summary>

| Command | Description |
| --- | --- |
| `gofle_cli [target]` | Open a file or `ssh://` / `ftp://` URL in the viewer. No argument prints help. |
| `gofle_cli version` | Print the version. |
| `gofle_cli ssh [flags] <host>` | Stream a remote file over SSH. Without `--remote`, browse the remote filesystem. |
| `gofle_cli ftp [flags] <host>` | Same over FTP/FTPS. |
| `gofle_cli recent` | Interactive recent-file picker. |
| `gofle_cli recent open <n>` | Reopen entry `<n>`. |
| `gofle_cli recent clear` | Clear the recent list. |
| `gofle_cli presets` | List search presets. |
| `gofle_cli presets import <file.json>` | Import presets from an export. |
| `gofle_cli presets export [file.json]` | Export presets to stdout or a file. |
| `gofle_cli session show` | List tabs in the saved session. |
| `gofle_cli session restore` | Open the saved session with all its tabs. |
| `gofle_cli session clear` | Clear the saved session. |

Flags for `ssh` / `ftp`:

| Flag | Description |
| --- | --- |
| `-H`, `--host [user@]host` | Remote host (instead of the positional `<host>`). |
| `-u`, `--user` | Username; overrides `user@` in the host. |
| `-p`, `--port` | Port (default 22 for SSH, 21 for FTP). |
| `--remote <path>` | Remote file. Omit to open the directory browser. |
| `-k`, `--key <path>` | SSH private key. |
| `--view` | Open in the viewer (default). |
| `--dump` | Print to stdout instead. |
| `--insecure-accept-host-key` | Trust an unknown host key / certificate without asking. |
| `--tls` | FTP only: `explicit` (default), `implicit`, `none` (plain FTP). |

Root targets (`gofle_cli <file>`, `gofle_cli ssh://…`) always open the viewer.
`gofle_cli --help` is the authoritative reference.

</details>

<details>
<summary><b>Viewer keys</b></summary>

| Key | Action |
| --- | --- |
| `↑` `↓` `PgUp` `PgDn` `Home` `End` | Scroll |
| `/` | Search (`Alt+R` regex, `Alt+I` invert, `Alt+C` case) |
| `\` | Secondary AND filter |
| `A` | Advanced filters: Nearby, Exclude, Levels, Time, Range, Context |
| `n` / `p` | Next / previous match |
| `[` / `]` | First / last match |
| `u` | Top unique match texts (`Enter` jumps) |
| `P` | Search presets |
| `r` | Results-only view |
| `s` / `m` | Split view / cycle view mode |
| `f` | Follow / tail |
| `g` | Go to line |
| `e` | Export file or matches |
| `F2` / `,` | Settings |
| `Y` | Restore tabs from the saved session |
| `G` | Group name and color for the active tab |
| `T` | Open a recent entry as a new tab (`t` inside the picker) |
| `Ctrl+Tab` / `Ctrl+Shift+Tab` | Next / previous tab (also `Ctrl+PgDn` / `Ctrl+PgUp`) |
| `1`…`9` | Jump to tab N |
| `Ctrl+W` | Close tab (closing the last one quits) |
| `?` | Help overlay |
| `q` / `Ctrl+C` | Quit |

</details>

## Configuration

| Platform | Config directory |
| --- | --- |
| Linux | `~/.config/gofle/` |
| macOS | `~/Library/Application Support/gofle/` |
| Windows | `%APPDATA%\gofle\` |

| File | Contents |
| --- | --- |
| `settings.json` | Theme, language, view and search defaults, window geometry |
| `recent.json` | Recent local / SSH / FTP files (credentials encrypted) |
| `saved_session.json` | Open tabs and groups, when "save tabs on exit" is on |
| `search_presets.json` | Search presets (desktop app and CLI) |
| `known_hosts`, `ftp_certs` | Trusted SSH host keys and FTPS certificates |
| `gofle.log`, `gofle.log.1` | Application log, up to 5 MB, and its previous part |

## Security

- **Credentials** are encrypted with AES-256-GCM. The master key is kept in the OS
  credential store (Secret Service / KWallet, macOS Keychain, Windows Credential
  Manager) or, when none is available, in `secret.key` (mode 0600).
  `GOFLE_KEYRING=off` forces the file.
- **Stored passwords stay in the backend.** The UI only learns that a password is
  saved. **Settings → Remember passwords** turns saving off and deletes saved ones.
- **Host keys and certificates** are pinned on first use, after you confirm the fingerprint.
- **Temp files** for remote logs are deleted when the tab closes or the app exits.
- **No telemetry.**

Details and reporting: [SECURITY.md](SECURITY.md).

## Building from source

### Docker build (recommended)

`build.sh` builds the GUI and CLI inside a container, so the host needs only Docker.

```bash
./build.sh                                  # linux/amd64 → ./dist/
./build.sh -os all -arch all                # all targets → ./dist/
./build.sh -run-tests -os linux -arch amd64 # go test + go vet first
```

| Flag | Values | Default |
| --- | --- | --- |
| `-mode` | `dev`, `prod` | `prod` |
| `-os` | `linux`, `mac`, `windows`, `all`, or a comma list | `linux` |
| `-arch` | `amd64`, `arm64`, `all`, or a comma list | `amd64` |
| `-target` | `cli`, `gui`, `all` | `all` |
| `-cli-name` | binary name | `gofle_cli` |
| `-v` | SemVer, e.g. `2.1.0` | from git |
| `-run-tests`, `-no-cache`, `-h` | flags | off |

### Build without Docker

You need:

- Go 1.27+, Node.js 18+ with npm
- Wails CLI v2: `go install github.com/wailsapp/wails/v2/cmd/wails@latest`
- Linux: CGO and GTK/WebKit dev packages
  ```bash
  sudo apt-get install -y build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev  # Debian/Ubuntu
  sudo dnf install gtk3-devel webkit2gtk4.1-devel gcc pkgconf-pkg-config                 # Fedora
  ```
- macOS: `xcode-select --install`
- Windows: [Wails prerequisites](https://wails.io/docs/gettingstarted/installation/#windows) (C compiler, WebView2)

```bash
cd frontend && npm install && npm run build && cd ..
wails build                       # → build/bin/gofle
go build -o gofle_cli ./cmd/gofle # CLI
```

The Go module path is `GoFLE`, which a module proxy cannot resolve, so
`go install …@latest` does not work. Build from a clone.

<details>
<summary><b>Install, update and uninstall on Linux</b></summary>

`scripts/install.sh` picks the binary for the current OS and architecture (next to
the script, then in `dist/`, then the repo root), installs the icon and generates
a `.desktop` entry. GoFLE then appears in the app menu and can be the default
handler for `.log` / `.txt`.

```bash
./scripts/install.sh --user                    # current user, no sudo (default)
sudo ./scripts/install.sh --system             # /usr/local/bin
./scripts/install.sh --user --install-cli      # also install gofle_cli

./scripts/update.sh --user                     # rebuild; reinstall if the version changed
./scripts/update.sh --user --no-build          # reinstall existing binaries
./scripts/update.sh --user --force             # reinstall even if unchanged

./scripts/uninstall.sh --user --uninstall-cli
sudo ./scripts/uninstall.sh --system
```

</details>

Maintainers: see [how to make a release](docs/en/contributing/releasing.md).

## Architecture

The desktop app and the terminal viewer use the same Go packages. The desktop UI is
TypeScript in a native webview and calls Go through Wails.

```mermaid
flowchart LR
    subgraph UI["Frontend (TypeScript + Vite)"]
        VS[VirtualScroller]
        TM[TabManager]
        SA[Search toolbar]
    end
    subgraph Go["Go backend"]
        APP["App<br/>tabs · polling · events"]
        IDX["pkg/indexer<br/>offset index · pread · tail"]
        SRCH["pkg/search<br/>parallel scan"]
        CFG["pkg/config<br/>settings · recent · secrets"]
        REM["pkg/remote"]
        SSH[pkg/ssh]
        FTP[pkg/ftp]
    end
    UI -- "wailsjs bridge" --> APP
    APP --> IDX
    APP --> SRCH --> IDX
    APP --> CFG
    APP --> REM
    SSH -. implements .-> REM
    FTP -. implements .-> REM
    SSH & FTP --> TMP[(local temp file)] --> IDX
    CLI["gofle_cli<br/>(Bubbletea)"] --> IDX & SRCH & REM & CFG
```

<details>
<summary><b>Data flow</b></summary>

1. **Open.** `App.OpenFile` creates a `FileIndexer`, which scans the file once and
   stores line-start offsets in blocks of 64 lines with 2- or 4-byte deltas
   (~2.2 bytes per line). The file handle stays open for random access.
2. **Render.** `VirtualScroller` requests visible ranges with
   `App.GetLogLines(tabID, start, count)`.
3. **Tail.** A 500 ms ticker calls `Indexer.UpdateIndex()`, which appends new
   lines and emits `file_updated`. An active search re-scans only the new range
   (`SearchEngine.SearchRange`); after a rotation it runs again over the new file.
4. **Search.** `SearchEngine` splits the range into 3000-line chunks across
   `runtime.NumCPU()` workers and merges the results in order.
5. **Remote.** `ssh.Streamer` / `ftp.Streamer` copy the file to a temp file and
   keep appending, reconnecting when the connection drops; from there it is a
   local file.

</details>

<details>
<summary><b>Project layout</b></summary>

```text
gofle/
├── main.go, app*.go       # Wails entry point; App: tabs, polling, search, sessions, secrets
├── cmd/gofle/             # CLI companion (cobra + Bubbletea)
├── pkg/
│   ├── indexer/           # Offset index, pread line access, incremental tail
│   ├── search/            # Parallel substring/regex engine
│   ├── remote/            # Streamer/Lister contract
│   ├── ssh/               # SSH streamer, known_hosts verification
│   ├── ftp/               # FTP/FTPS streamer, certificate pinning
│   ├── config/            # Config files, recent, sessions, encrypted secrets
│   └── logging/           # slog setup (stderr + gofle.log)
├── frontend/src/          # TypeScript UI: scroller, tabs, search, settings, i18n
├── scripts/               # install / update / uninstall / release / licenses
├── docs/                  # documentation (en / uk)
├── build.sh, Dockerfile   # Reproducible Docker build
└── build/                 # App icons
```

</details>

## Development

```bash
wails dev                                        # app with frontend hot reload
wails generate module                            # regenerate wailsjs after changing App methods
go test ./... && go vet ./... && golangci-lint run   # run before every PR
```

`frontend/dist` must exist before `go build` or `go test`, because it is embedded.

## Contributing

Issues and pull requests are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) covers the
build paths, tests and lint; please also read the
[Code of Conduct](CODE_OF_CONDUCT.md).

## License

GoFLE is released under the [MIT license](LICENSE.md). It includes Go modules under
MIT, BSD, ISC and Apache-2.0, fonts under OFL-1.1 and icons under MIT and
CC BY 4.0: see [LICENSES.md](LICENSES.md). The full texts are in the app
(**Help → Licenses**) and in
[third-party-licenses.txt](frontend/src/assets/third-party-licenses.txt).
