# Development Setup

> **Content type**: Task — set up a development environment.
> **Audience**: Contributors
> **Verified**: 2026-12-28

## Purpose

Build GoFLE from a clone and run its tests.

---

## Prerequisites

Go 1.27+, Node.js 18+, the Wails CLI v2 and, on Linux, the GTK and WebKitGTK development
packages. The install commands are in [Prerequisites](../getting-started/prerequisites.md).

---

## Clone and Build

```bash
git clone https://github.com/FanSoftLab/gofle.git
cd gofle

# The Go code embeds frontend/dist, so build the frontend first
cd frontend && npm install && npm run build && cd ..

# Desktop app → build/bin/gofle
wails build

# Terminal viewer
go build -o gofle_cli ./cmd/gofle
```

`gofle_cli` does not embed the frontend. You can build it without Node.js and Wails.

---

## Development Loop

```bash
wails dev
```

This starts the app together with the Vite server. Changes in `frontend/src/` appear at
once; after a change in Go code Wails rebuilds the app. Press `F12` for the web inspector.

After you change the signature of an exported `App` method, update the generated bridge in
`frontend/src/wailsjs/`:

```bash
wails generate module
```

---

## Checks

```bash
go vet ./...
go test ./...
golangci-lint run
cd frontend && npx tsc --noEmit && npm test
```

See [Testing](testing.md) and [Coding Conventions](coding-conventions.md#linters).

---

## Project Layout

| Path | Contents |
|------|----------------|
| `main.go`, `app*.go`, `exports.go`, `poll.go` | Desktop app: window, tabs, search, sessions, follow |
| `cmd/gofle` | Terminal companion: cobra commands and the Bubbletea viewer |
| `pkg/indexer` | Line index, random access, live tail |
| `pkg/search` | Search engine and filters |
| `pkg/remote` | Interfaces shared by `pkg/ssh` and `pkg/ftp` |
| `pkg/ssh`, `pkg/ftp` | Remote logs, host key and certificate checks |
| `pkg/config` | Settings, recent logs, sessions, encryption of passwords |
| `pkg/logging`, `pkg/version` | Application log, version |
| `frontend/` | Interface: TypeScript and Vite |
| `scripts/` | Install, release and license scripts |
| `docs/` | Documentation in English and Ukrainian |

---

## Dependencies

After any change of `go.mod`, update the license texts that ship with GoFLE:

```bash
go mod tidy
scripts/collect-licenses.sh
```

`scripts/release.sh` refuses to make a release when these texts are out of date.

---

## Application Log

```bash
tail -f ~/.config/gofle/gofle.log
```

---

## Related Information

- [Coding Conventions](coding-conventions.md)
- [Testing](testing.md)
- [PR Workflow](pr-workflow.md)
