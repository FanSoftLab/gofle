# CLI Commands Reference

> **Content type**: Reference — command syntax, flags and behavior.
> **Audience**: Terminal users, automation
> **Verified**: 2026-12-28 — matches `cmd/gofle/internal/cmds/*.go`

## Purpose

Describe all commands and flags of `gofle_cli`, the terminal companion of GoFLE.
If you build it with `go build ./cmd/gofle`, the file is called `gofle`; the commands are
the same.

---

## Global Flags

| Flag | Description |
|------|-------------|
| `--help`, `-h` | Show help for the command |
| `--version`, `-v` | Print the version and exit |

---

## `gofle_cli [target]`

Open one local file or remote URL in the interactive viewer.

```bash
gofle_cli /var/log/syslog
gofle_cli ssh://user@host:22/var/log/app.log
gofle_cli ftp://user@host:21/logs/app.log
```

- Without a target, the command prints help.
- It takes one target. Open more files as tabs in the viewer (key `T`).
- A URL uses the saved login of that server. If there is none, connect once with
  `gofle_cli ssh` or `gofle_cli ftp`.
- It always opens the viewer. To print to stdout, use `ssh` or `ftp` with `--dump`.

---

## `gofle_cli version`

Print the version, the commit and the build date.

---

## `gofle_cli ssh [flags] <host>`

Open a remote file over SSH.

```bash
# Browse the server and pick a file
gofle_cli ssh user@host

# Open a file in the viewer
gofle_cli ssh user@host -p 2222 --remote /var/log/app.log

# Print to stdout
gofle_cli ssh user@host --remote /var/log/app.log --dump | grep ERROR
```

### SSH Flags

| Flag | Short | Description |
|------|-------|-------------|
| `--host` | `-H` | Remote host, `user@host` or `host`. Use it instead of `<host>`, not together with it |
| `--user` | `-u` | Username; overrides `user@` in the host |
| `--port` | `-p` | Port, default 22 |
| `--remote` | | Remote file path. Without it, a directory browser opens |
| `--key` | `-k` | Path to the private key. Without it, the command asks for a password |
| `--view` | | Open in the viewer (default) |
| `--dump` | | Print to stdout instead |
| `--insecure-accept-host-key` | | Trust an unknown host key without asking. **Dangerous** |

---

## `gofle_cli ftp [flags] <host>`

Open a remote file over FTP or FTPS.

```bash
# Explicit FTPS (default)
gofle_cli ftp user@host --remote /logs/app.log

# Implicit FTPS
gofle_cli ftp user@host --port 990 --remote /logs/app.log --tls implicit

# Plain FTP, no encryption
gofle_cli ftp user@host --remote /logs/app.log --tls none

# Print to stdout
gofle_cli ftp user@host --remote /logs/app.log --dump
```

### FTP Flags

`--host`, `--user`, `--remote`, `--view` and `--dump` work as for SSH. The others:

| Flag | Short | Description |
|------|-------|-------------|
| `--port` | `-p` | Port, default 21. Set 990 for implicit FTPS |
| `--tls` | | `explicit` (default), `implicit` or `none` (plain FTP) |
| `--insecure-accept-host-key` | | Trust an unknown FTPS certificate without asking. **Dangerous** |

---

## `gofle_cli recent`

Pick a recent local, SSH or FTP log. The list is shared with the desktop app.

| Command | Description |
|---------|-------------|
| `gofle_cli recent` | Interactive picker. `Enter` opens, `b` browses the same server, `Esc` cancels |
| `gofle_cli recent open <n>` | Open entry `<n>` |
| `gofle_cli recent clear` | Clear the list |

---

## `gofle_cli presets`

Search presets, shared with the desktop app.

| Command | Description |
|---------|-------------|
| `gofle_cli presets`, `gofle_cli presets list` | List presets |
| `gofle_cli presets import <file.json>` | Import presets from a file |
| `gofle_cli presets export [file.json]` | Export presets to a file or stdout |

The file format is in [Search Presets](../user-guide/search-presets.md#cli-preset-management).

---

## `gofle_cli session`

Saved tabs, shared with the desktop app.

| Command | Description |
|---------|-------------|
| `gofle_cli session show` | List the saved tabs |
| `gofle_cli session restore` | Open all saved tabs |
| `gofle_cli session clear` | Delete the saved session |

---

## Passwords

- There is no `--password` flag, so a password does not get into the shell history or the
  process list. The command asks for it and does not show it.
- `--key` does not ask for a passphrase. Open a log with an encrypted key in the desktop
  app first; the CLI then uses the saved login from `gofle_cli recent`.

---

## Exit Codes

| Code | Meaning |
|------|---------|
| `0` | Success |
| `1` | The command failed: file not found, no connection, login rejected |
| `2` | Wrong command line: unknown flag, missing host, too many arguments |

---

## Related Information

- [CLI Overview](cli-overview.md)
- [CLI Viewer Keys](cli-viewer-keys.md)
- [CLI Examples](cli-examples.md)
- [Config Files](../configuration/config-files.md)
