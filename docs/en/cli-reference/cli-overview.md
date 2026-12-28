# CLI Overview

> **Content type**: Concept — what `gofle_cli` does and when to use it.
> **Audience**: Terminal users, automation scripts, SSH sessions
> **Verified**: 2026-12-28 — matches `cmd/gofle/main.go`

## Purpose

`gofle_cli` is the terminal companion of the GoFLE desktop app. It opens local and remote
logs in an interactive viewer, or prints a remote log to stdout. It uses the same Go
packages as the desktop app, so indexing, search and remote access work the same way.

---

## When to Use It

| Task | Tool |
|------|------|
| Read a log on a server without a display | `gofle_cli` |
| Send a remote log to `grep`, `jq` or another program | `gofle_cli ssh … --dump` |
| Search, follow, filters, tabs and presets | Both |
| Drag-and-drop, file associations, context menus | Desktop app |

---

## Installation

Take the archive for your system from the
[latest release](https://github.com/FanSoftLab/gofle/releases/latest), or build it
(Go 1.27+):

```bash
go build -o gofle_cli ./cmd/gofle
```

`go install …@latest` does not work: a module proxy cannot resolve the module path
`GoFLE`. Build from a clone.

---

## Commands

| Command | Description |
|---------|-------------|
| `gofle_cli [target]` | Open a file or a saved `ssh://` / `ftp://` log |
| `gofle_cli ssh`, `gofle_cli ftp` | Connect to a server and open a file |
| `gofle_cli recent` | Recent logs |
| `gofle_cli presets` | Search presets |
| `gofle_cli session` | Saved tabs |
| `gofle_cli version` | Version |

All flags are in [CLI Commands](cli-commands.md).

---

## Files Shared with the Desktop App

| Data | File |
|-------|----------|
| Settings | `settings.json` |
| Recent logs and saved logins | `recent.json` |
| Open tabs | `saved_session.json` |
| Search presets | `search_presets.json` |
| Trusted servers | `known_hosts`, `ftp_certs` |

The files are in the [config directory](../configuration/config-files.md#config-directory).

---

## Trust in Servers

- For an unknown SSH host key or FTPS certificate, the CLI shows the fingerprint and asks
  `Trust this host? (y/N)`. After `y` it saves the key and connects.
- If a saved key or certificate changed, the CLI refuses to connect.

---

## Related Information

- [CLI Commands](cli-commands.md)
- [CLI Viewer Keys](cli-viewer-keys.md)
- [CLI Examples](cli-examples.md)
- [Open Files](../user-guide/open-files.md)
