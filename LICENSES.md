# Third-Party Licenses

This document lists the open-source libraries and assets that are part of the
**Go Fast Log Explorer (GoFLE)** programs: the desktop app (`GoFLE`) and the
CLI companion (`gofle`).

Application license: **MIT** — see [LICENSE.md](LICENSE.md).

The Go list covers every module compiled into the two programs on Linux,
Windows and macOS (state: 2026-12-23). To regenerate it:

```bash
for os in linux windows darwin; do
  GOOS=$os go list -tags desktop,production -deps \
    -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{end}}{{end}}' . ./cmd/gofle
done | sort -u
```

Modules that appear in `go.mod` but are not compiled into either program (for
example `github.com/labstack/echo/v4`, used only by Wails development tooling)
are not listed.

---

## Go toolchain

### Go standard library and runtime
- **Link:** https://go.dev/
- **License:** BSD-3-Clause
- **Used in:** both programs (compiled in).

---

## Direct dependencies (Go)

| Module | Version | License | Used in | Purpose |
|--------|---------|---------|---------|---------|
| [github.com/wailsapp/wails/v2](https://github.com/wailsapp/wails) | v2.17.0 | MIT | GoFLE | Desktop shell: Go backend + WebView frontend |
| [github.com/zalando/go-keyring](https://github.com/zalando/go-keyring) | v0.2.9 | MIT | both | Master key for stored credentials in the OS credential store |
| [github.com/jlaffaye/ftp](https://github.com/jlaffaye/ftp) | v0.2.4 | ISC | both | FTP/FTPS client for remote logs |
| [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto) | v0.56.0 | BSD-3-Clause | both | SSH client; Argon2id (reads old stored credentials) |
| [golang.org/x/sync](https://pkg.go.dev/golang.org/x/sync) | v0.22.0 | BSD-3-Clause | both | `singleflight`, `errgroup` |
| [golang.org/x/term](https://pkg.go.dev/golang.org/x/term) | v0.45.0 | BSD-3-Clause | gofle | Password prompt without echo, terminal size |
| [github.com/charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) | v1.3.10 | MIT | gofle | Terminal UI framework of the CLI viewer |
| [github.com/charmbracelet/bubbles](https://github.com/charmbracelet/bubbles) | v1.0.0 | MIT | gofle | TUI components (text input, etc.) |
| [github.com/charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss) | v1.1.0 | MIT | gofle | Terminal styling and layout |
| [github.com/spf13/cobra](https://github.com/spf13/cobra) | v1.10.2 | Apache-2.0 | gofle | CLI commands, flags and help |
| [github.com/mattn/go-runewidth](https://github.com/mattn/go-runewidth) | v0.0.19 | MIT | gofle | Display width of Unicode text |

---

## Transitive dependencies (Go)

All platforms unless the "Platforms" column says otherwise.

| Module | Version | License | Platforms | Pulled in by |
|--------|---------|---------|-----------|--------------|
| [github.com/godbus/dbus/v5](https://github.com/godbus/dbus) | v5.2.2 | BSD-2-Clause | Linux | go-keyring (Secret Service), Wails |
| [github.com/danieljoos/wincred](https://github.com/danieljoos/wincred) | v1.2.3 | MIT | Windows | go-keyring (Credential Manager) |
| [github.com/wailsapp/go-webview2](https://github.com/wailsapp/go-webview2) | v1.0.22 | MIT | Windows | Wails |
| [github.com/go-ole/go-ole](https://github.com/go-ole/go-ole) | v1.3.0 | MIT | Windows | Wails |
| [git.sr.ht/~jackmordaunt/go-toast/v2](https://git.sr.ht/~jackmordaunt/go-toast) | v2.0.3 | MIT | Windows | Wails (notifications) |
| [github.com/bep/debounce](https://github.com/bep/debounce) | v1.2.1 | MIT | Windows | Wails |
| [github.com/google/uuid](https://github.com/google/uuid) | v1.6.0 | BSD-3-Clause | Windows | Wails |
| [github.com/gabriel-vasile/mimetype](https://github.com/gabriel-vasile/mimetype) | v1.4.16 | MIT | Linux, Windows | Wails |
| [github.com/leaanthony/go-ansi-parser](https://github.com/leaanthony/go-ansi-parser) | v1.6.1 | MIT | | Wails |
| [github.com/leaanthony/slicer](https://github.com/leaanthony/slicer) | v1.6.0 | MIT | | Wails |
| [github.com/leaanthony/u](https://github.com/leaanthony/u) | v1.1.1 | MIT | | Wails |
| [github.com/samber/lo](https://github.com/samber/lo) | v1.49.1 | MIT | | Wails |
| [github.com/tkrajina/go-reflector](https://github.com/tkrajina/go-reflector) | v0.5.8 | Apache-2.0 | | Wails |
| [github.com/pkg/browser](https://github.com/pkg/browser) | v0.0.0-20240102092130 | BSD-2-Clause | | Wails |
| [github.com/pkg/errors](https://github.com/pkg/errors) | v0.9.1 | BSD-2-Clause | | Wails |
| [github.com/spf13/pflag](https://github.com/spf13/pflag) | v1.0.9 | BSD-3-Clause | | cobra |
| [github.com/inconshreveable/mousetrap](https://github.com/inconshreveable/mousetrap) | v1.1.0 | Apache-2.0 | Windows | cobra |
| [github.com/charmbracelet/colorprofile](https://github.com/charmbracelet/colorprofile) | v0.4.1 | MIT | | Lip Gloss |
| [github.com/charmbracelet/x/ansi](https://github.com/charmbracelet/x) | v0.11.6 | MIT | | Bubble Tea, Lip Gloss |
| [github.com/charmbracelet/x/cellbuf](https://github.com/charmbracelet/x) | v0.0.15 | MIT | | Lip Gloss |
| [github.com/charmbracelet/x/term](https://github.com/charmbracelet/x) | v0.2.2 | MIT | | Bubble Tea |
| [github.com/muesli/termenv](https://github.com/muesli/termenv) | v0.16.0 | MIT | | Lip Gloss |
| [github.com/muesli/ansi](https://github.com/muesli/ansi) | v0.0.0-20230316100256 | MIT | | Bubble Tea |
| [github.com/muesli/cancelreader](https://github.com/muesli/cancelreader) | v0.2.2 | MIT | | Bubble Tea |
| [github.com/aymanbagabas/go-osc52/v2](https://github.com/aymanbagabas/go-osc52) | v2.0.1 | MIT | | termenv |
| [github.com/xo/terminfo](https://github.com/xo/terminfo) | v0.0.0-20220910002029 | MIT | | termenv |
| [github.com/lucasb-eyer/go-colorful](https://github.com/lucasb-eyer/go-colorful) | v1.3.0 | MIT | | Lip Gloss |
| [github.com/clipperhouse/displaywidth](https://github.com/clipperhouse/displaywidth) | v0.9.0 | MIT | | go-runewidth |
| [github.com/clipperhouse/stringish](https://github.com/clipperhouse/stringish) | v0.1.1 | MIT | | go-runewidth |
| [github.com/clipperhouse/uax29/v2](https://github.com/clipperhouse/uax29) | v2.5.0 | MIT | | go-runewidth |
| [github.com/rivo/uniseg](https://github.com/rivo/uniseg) | v0.4.7 | MIT | | Lip Gloss, go-runewidth |
| [github.com/mattn/go-isatty](https://github.com/mattn/go-isatty) | v0.0.22 | MIT | | Bubble Tea, termenv |
| [github.com/mattn/go-localereader](https://github.com/mattn/go-localereader) | v0.0.1 | MIT ¹ | Windows | Bubble Tea |
| [github.com/erikgeiser/coninput](https://github.com/erikgeiser/coninput) | v0.0.0-20211004153227 | MIT | Windows | Bubble Tea |
| [github.com/atotto/clipboard](https://github.com/atotto/clipboard) | v0.1.4 | BSD-3-Clause | | Bubbles |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | v0.47.0 | BSD-3-Clause | | many |
| [golang.org/x/text](https://pkg.go.dev/golang.org/x/text) | v0.41.0 | BSD-3-Clause | | many |
| [golang.org/x/net](https://pkg.go.dev/golang.org/x/net) | v0.57.0 | BSD-3-Clause | Linux, Windows | Wails |

¹ `go-localereader` ships no LICENSE file; its README states "License: MIT".

### Code of other projects inside these modules

| Code | License | Platforms | Inside |
|------|---------|-----------|--------|
| WebView2 loader (`webviewloader`) | ISC | Windows | go-webview2 |
| winc | MIT | Windows | Wails |
| go-common-file-dialog | MIT | Windows | Wails |
| typescriptify | Apache-2.0 | | Wails |
| shellescape | MIT | macOS | go-keyring |
| UTF-8 functions of the Go standard library | BSD-3-Clause | | stringish |

The Windows app also contains the Microsoft Edge WebView2 bootstrapper
(`MicrosoftEdgeWebview2Setup.exe`), which Wails embeds to install the WebView2
runtime when it is missing. It is Microsoft software under
[Microsoft's own terms](https://developer.microsoft.com/microsoft-edge/webview2/),
not open source.

---

## Frontend assets bundled into the app

### Fonts

| Font | Files | License |
|------|-------|---------|
| [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono) | `JetBrainsMono-Regular.woff2`, `JetBrainsMono-Cyrillic.woff2` | SIL Open Font License 1.1 |
| [Fira Code](https://github.com/tonsky/FiraCode) | `FiraCode-Regular.woff2`, `FiraCode-Cyrillic.woff2` | SIL Open Font License 1.1 |
| [Cascadia Code](https://github.com/microsoft/cascadia-code) | `CascadiaCode-Regular.woff2` (unmodified, from `woff2/static/` of the official release 2407.24) | SIL Open Font License 1.1 |
| [Medeo Mono](https://github.com/DNFDEVS/medeo-font) | `MedeoMonoVariable.woff2`, `MedeoMonoVariable-Italic.woff2` | SIL Open Font License 1.1 |

Files are in `frontend/src/assets/fonts/` and are embedded in the build.

### Icons

| Icons | Where | License |
|-------|-------|---------|
| [Feather Icons](https://github.com/feathericons/feather) (Copyright (c) 2013-2023 Cole Bemis) | Inline 24×24 SVG icons in `frontend/index.html` and `frontend/src/*.ts` | MIT |
| [Font Awesome Free](https://fontawesome.com/license/free) "triangle-exclamation" (Copyright Fonticons, Inc.) | Warning icon next to "Auto-accept host key" in Settings | CC BY 4.0 |

---

## System libraries (Linux, not shipped)

The Linux desktop app links dynamically to libraries of the system:

| Library | License |
|---------|---------|
| [GTK 3](https://gitlab.gnome.org/GNOME/gtk) | LGPL-2.0-or-later |
| [GLib](https://gitlab.gnome.org/GNOME/glib) | LGPL-2.1-or-later |
| [WebKitGTK](https://webkitgtk.org/) | LGPL-2.0-or-later, LGPL-2.1-or-later, BSD-2-Clause |
| [libsoup](https://gitlab.gnome.org/GNOME/libsoup) | LGPL-2.0-or-later |
| [glibc](https://www.gnu.org/software/libc/) | LGPL-2.1-or-later |

How GoFLE meets the LGPL 2.1 (section 6):

- the notice and the license text are in the app and in every release
  ([source](third_party/licenses/assets/linux-system-libraries.txt));
- linking is dynamic, so the user can replace a library with a modified one;
- the MIT license of GoFLE permits modification and reverse engineering.

Keep the linking dynamic. A package that contains these libraries (AppImage,
Flatpak without a shared runtime, a container image) must also offer their exact
source code, include the license texts of everything added, and leave the
libraries as separate files that can be replaced.

---

## Build and test tools (not shipped)

Used to build or test the frontend; none of their code is in the programs.

| Package | License |
|---------|---------|
| [Vite](https://vitejs.dev/) | MIT |
| [TypeScript](https://www.typescriptlang.org/) | Apache-2.0 |
| [Vitest](https://vitest.dev/) | MIT |
| [jsdom](https://github.com/jsdom/jsdom) | MIT |
| [@fortawesome/fontawesome-free](https://fontawesome.com/) (devDependency; the UI does not load it) | Font Awesome Free License (icons CC BY 4.0, fonts OFL 1.1, code MIT) |

---

## License texts

[`frontend/src/assets/third-party-licenses.txt`](frontend/src/assets/third-party-licenses.txt)
has the full license texts of GoFLE, Go, every Go module above, the fonts, the
icons and the Linux system libraries. The desktop app includes it: **Help → Licenses → Full license texts**. It
is also in each CLI archive and published next to the GUI binaries as
`gofle-third-party-licenses.txt`.

`scripts/collect-licenses.sh` writes this file. Run it after a dependency change.
`scripts/release.sh` stops when the file is out of date (`--check`). Texts that do
not come from Go modules are in [`third_party/licenses/`](third_party/licenses/).
