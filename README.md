<div align="center">

<img src="build/appicon.png" alt="GoFLE" width="96" height="96">

# GoFLE

**Go Fast Log Explorer**: a desktop viewer for multi-gigabyte local and remote logs.

[![Go Version](https://img.shields.io/github/go-mod/go-version/FanSoftLab/gofle)](https://go.dev/)
[![Wails](https://img.shields.io/badge/Wails-v2-df0000)](https://wails.io/)
[![Platforms](https://img.shields.io/badge/platform-Linux%20%7C%20Windows%20%7C%20macOS-555)](#requirements)
[![Go Report Card](https://goreportcard.com/badge/github.com/FanSoftLab/gofle)](https://goreportcard.com/report/github.com/FanSoftLab/gofle)
[![License](https://img.shields.io/github/license/FanSoftLab/gofle)](./LICENSE.md)

[Quick start](#quick-start) ·
[Features](#features) ·
[SSH & FTP](#remote-logs-ssh--ftp) ·
[CLI](#cli-companion) ·
[Web UI](#web-ui) ·
[Build](#building-from-source) ·
[Docs](https://gofle.dev)

<img src="assets/gofle-1.png" alt="GoFLE desktop window: log view with search results pane" width="100%">

</div>

GoFLE follows the idea of [glogg](https://github.com/nickbnf/glogg), rebuilt in
**Go** and **Wails v2**. The Go backend indexes, searches and streams files; the UI
is TypeScript + Vite in a native webview. One codebase runs on Linux, Windows and
macOS, and the same backend powers a terminal viewer (`gofle_cli`).

## Why GoFLE

Production logs are often several gigabytes and keep growing. Text editors stall
on them, `less` has no multi-file workflow, and web log viewers need an ingestion
pipeline. GoFLE opens the file in place and keeps memory low.

| Need | How GoFLE handles it |
| --- | --- |
| Open huge files | Keeps only a byte-offset index (~2.2 bytes per line); lines are read on demand with `pread` |
| Scroll smoothly | Virtualized view: only visible rows are in the DOM |
| Find the signal | Parallel substring / regex search with AND, nearby, level, time and exclude filters |
| Watch live systems | Follow mode tails local and remote files without reopening them |
| Work with many files | Tabs, colored groups, session restore, recent files |
| Reach remote hosts | SSH and FTP/FTPS logs open in the same view as local files |

GoFLE reads logs; it does not collect, ship or edit them. Search is line-based,
with no structured-field parsing.

## Quick start

```bash
git clone https://github.com/FanSoftLab/gofle.git && cd gofle
./build.sh          # builds inside Docker; no host GTK/WebKit needed
./gofle             # launch the GUI
./gofle /var/log/syslog /srv/app/app.log   # or open files directly
```

Then:

1. Open a file with `Ctrl+O`, drag-and-drop, or **Open via SSH** for a remote one.
2. Type a query (for example `ERROR|WARN`), turn on **Regex** with `Alt+R`.
3. Jump between matches with `F3` / `Shift+F3`.
4. Press `F` to follow new lines as they are written.

Press **F1** in the app for the built-in help (Ukrainian / English, searchable).

## Features

**Viewing**

- Instant open of multi-GB files: one indexing pass, no file content in RAM.
- Live tail: a background poller appends new lines without a full reload.
- Tabs with colored groups, drag-to-reorder and session restore.
- Ukrainian / English UI; light, dark and system themes.

**Search**

- Parallel engine across all CPU cores; substring or regex, case, invert.
- Secondary **AND**, **Nearby** (pattern within N lines before/after), **Exclude**,
  **Levels**, **Time** window, **Range** (whole file, from cursor, line numbers).
- Context lines around each match, **Top unique** match texts, saved **presets**.
- Distinct highlight colors for primary, AND, nearby and exclude terms.
- Export matches (`Ctrl+S`) or the whole file.

**Remote and other modes**

- SSH and FTP/FTPS streaming with host-key and certificate pinning.
- Recent list shared between GUI and CLI; credentials encrypted at rest.
- Browser UI (`-web`) and a terminal viewer (`gofle_cli`) on the same backend.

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
| **Substring / Regex** | Match each line | Parallel workers; a regex without metacharacters runs as substring; lines without a required literal skip the regex engine |
| **Case / Invert** | Sensitivity and non-match mode | Applied in the engine, no second pass |
| **Secondary AND** | Line must also match a second pattern | Refines primary hits when only AND changes |
| **Nearby** | Another pattern within N lines | One post-pass; overlapping windows read once; window ≤ 200 |
| **Levels** | Keep ERROR / WARN / INFO / DEBUG / OTHER | Prefix scan of match lines only |
| **Time** | Keep lines with a timestamp in range | RFC 3339 and syslog-like layouts; optional "require timestamp" |
| **Exclude** | Drop lines matching any exclude pattern | Same matcher stack as AND; optional regex |
| **Range** | Whole file, from/to cursor, or line numbers | Uses `SearchRange`, scans less |
| **Context** | ±K lines around each visible match | Rendered in-row; list length unchanged |
| **Top** | Count duplicate match texts | Batches of 200; scans at most 20 000 matches |
| **Presets** | Named snapshots of advanced filters | Stored in the shared `search_presets.json` |

Defaults (context lines, nearby mode and window, exclude-as-regex, timestamp
requirement, Top limit, highlight toggles) are in **Settings → Search**. Empty
advanced filters give plain primary + AND search.

</details>

## Remote logs (SSH & FTP)

Both transports implement one contract in `pkg/remote`: copy the remote file to a
local temp file and keep appending to it. The indexer then treats it like any
local file, so search and tail behave the same everywhere. A URL of either scheme
opens in the GUI (**Open via SSH** also accepts `ftp://`) and in the CLI.

| | SSH (`ssh://`) | FTP / FTPS (`ftp://`) |
| --- | --- | --- |
| Auth | Password or private key (+ passphrase) | Password |
| Tail interval | 2 s (`tail -c +N`) | 30 s |
| Trust store | `known_hosts` (OpenSSH format) | `ftp_certs` (`host:port <sha256>`) |
| TLS | n/a | `none`, `explicit` (`AUTH TLS`), `implicit` |

An unknown host key or certificate is shown with its SHA-256 fingerprint and is
saved only after you confirm it. A key or certificate that changes after you
trust it is rejected as a possible MITM.

## Web UI

The same frontend runs in a browser:

```bash
./gofle -web                  # 127.0.0.1:8080
./gofle -web 127.0.0.1:9090   # custom address
```

Open the URL printed at startup (`http://127.0.0.1:8080/?token=…`). The token is
new on each run; set `GOFLE_WEB_TOKEN` (16+ characters) to keep it fixed. The
browser stores it in a cookie; scripts send `Authorization: Bearer <token>`.

> [!WARNING]
> `-web :9090` or `-web 0.0.0.0:9090` exposes the server over plain HTTP. The token
> and log data can be intercepted, so use it only on a trusted network.

Local files are uploaded through the browser file picker; SSH/FTP works as on the
desktop. Search progress and tail updates arrive over WebSocket.

## CLI companion

`gofle_cli` opens local, `ssh://` and `ftp://` logs in a terminal viewer built
with Bubbletea, or dumps a remote file to stdout. It shares recent files,
presets, settings and the saved session with the GUI.

<div align="center">
<img src="assets/gofle-2.png" alt="gofle_cli terminal viewer with search results" width="100%">
</div>

```bash
gofle_cli /var/log/syslog                                    # interactive viewer
gofle_cli ssh deploy@10.0.0.5 --remote /var/log/app.log      # stream over SSH
gofle_cli ssh host --remote /var/log/x.log --dump | grep error
gofle_cli ftp host --tls explicit                            # browse, then open
gofle_cli recent                                             # shared recent list
```

There is no `--password` flag: the CLI prompts for passwords without echo, so they
never reach shell history or the process list.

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
| `gofle_cli presets` / `list` | List search presets. |
| `gofle_cli presets import <file.json>` | Import presets in the GUI format. |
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
| `--tls` | FTP only: `""` (plain), `explicit`, `implicit`. |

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

## Keyboard shortcuts

| Shortcut | Action | Shortcut | Action |
| --- | --- | --- | --- |
| `Ctrl+O` | Open file(s) | `Alt+C` | Match case |
| `Ctrl+R` | Recent files | `Alt+R` | Regex |
| `Ctrl+G` | Go to line | `Alt+I` | Invert match |
| `Ctrl+S` | Save search results | `F3` / `Alt+↓` | Next match |
| `/` | Focus search | `Shift+F3` / `Alt+↑` | Previous match |
| `F` | Follow / tail | `Alt+Home` / `Alt+End` | First / last match |
| `F1` | Help | | |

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
| `search_presets.json` | Advanced-search presets (GUI and CLI) |
| `known_hosts`, `ftp_certs` | Trusted SSH host keys and FTPS certificates |
| `gofle.log` | Application log |

## Security

- **Credentials** are encrypted with AES-256-GCM. The master key is kept in the OS
  credential store (Secret Service / KWallet, macOS Keychain, Windows Credential
  Manager) or, when none is available, in `secret.key` (mode 0600).
  `GOFLE_KEYRING=off` forces the file.
- **Stored passwords stay in the backend.** The UI only learns that a password is
  saved. **Settings → Remember passwords** turns saving off and deletes saved ones.
- **Host keys and certificates** are pinned on first use, after you confirm the fingerprint.
- **Temp files** for remote logs are deleted when the tab closes.
- **No telemetry.**

Details and reporting: [SECURITY.md](SECURITY.md).

## Building from source

### Requirements

- Go 1.27+, Node.js 18+ with npm
- Wails CLI v2: `go install github.com/wailsapp/wails/v2/cmd/wails@latest`
- Linux: CGO and GTK/WebKit dev packages
  ```bash
  sudo apt-get install -y build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev  # Debian/Ubuntu
  sudo dnf install gtk3-devel webkit2gtk4.1-devel gcc pkgconf-pkg-config                 # Fedora
  ```
- macOS: `xcode-select --install`
- Windows: [Wails prerequisites](https://wails.io/docs/gettingstarted/installation/#windows) (C compiler, WebView2)

### Docker build (recommended)

`build.sh` builds the GUI and CLI inside a container, so the host needs only Docker.

```bash
./build.sh                                  # linux/amd64 → ./gofle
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

### Local Wails build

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

<details>
<summary><b>Releasing (maintainers)</b></summary>

Releases are built on a local machine for Linux and Windows (amd64 / arm64).
macOS is not released, because the Wails GUI cannot be cross-compiled for it
from Linux. `build.sh` produces CLI and GUI binaries in `dist/`; GoReleaser packs
the prebuilt CLI, adds the GUI as extra files, writes checksums and publishes the
release. `scripts/release.sh` checks that both `gofle_cli-*` and `gofle-*` exist
first, and that the shipped license texts are current.

```bash
export GITHUB_TOKEN=ghp_…                 # classic PAT, scope: repo
./scripts/release.sh v2.1.0               # build + package + publish
./scripts/release.sh v2.1.0 --snapshot    # no publish
./scripts/release.sh v2.1.0 --skip-build  # package the existing dist/
```

Config: `.goreleaser.yaml`. After a `go.mod` change, refresh the third-party
license texts with `scripts/collect-licenses.sh`.

</details>

## Architecture

The Go `App` is bound to the webview through Wails; the frontend calls its methods
via the generated `wailsjs` bridge (or over HTTP/WebSocket in web mode).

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
    UI -- "wailsjs bridge / HTTP + WS" --> APP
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
   (`SearchEngine.SearchRange`).
4. **Search.** `SearchEngine` splits the range into 3000-line chunks across
   `runtime.NumCPU()` workers and merges the results in order.
5. **Remote.** `ssh.Streamer` / `ftp.Streamer` copy the file to a temp file and
   keep appending; from there it is a local file.

</details>

<details>
<summary><b>Project layout</b></summary>

```text
gofle/
├── main.go, app*.go       # Wails entry point; App: tabs, polling, search, sessions, secrets
├── webserver.go, webauth.go  # -web mode: REST + WebSocket, token guard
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
├── docs/                  # mkdocs site (en / uk)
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

[MIT](LICENSE.md). Third-party licenses: [LICENSES.md](LICENSES.md).
