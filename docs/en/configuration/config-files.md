# Config Files Reference

> **Content type**: Reference — structure and contents of GoFLE configuration files.
> **Audience**: Advanced users, administrators
> **Verified**: 2026-12-22 — matches `pkg/config`

## Purpose

Describe the files in which GoFLE keeps its settings and state. The desktop app and the
CLI use the same files. Close both before you edit a file by hand.

## Config Directory

| Platform | Path |
|----------|------|
| Linux | `~/.config/gofle/` |
| macOS | `~/Library/Application Support/gofle/` |
| Windows | `%APPDATA%\gofle\` |

## Files Overview

| File | Purpose | Encrypted Fields |
|------|---------|------------------|
| `settings.json` | Settings and window size | None |
| `recent.json` | Recent local, SSH and FTP logs | Username, password, key passphrase |
| `saved_session.json` | Open tabs and groups, when "Remember open tabs" is on | Username, password, key passphrase |
| `history.json` | Search field history | None |
| `search_presets.json` | Search presets | None |
| `known_hosts` | Trusted SSH host keys, OpenSSH format | None |
| `ftp_certs` | Trusted FTPS certificates, `host:port <sha256>` per line | None |
| `secret.key` | Master key for stored credentials, when no OS credential store is available | Is the key (0600) |
| `secret.keyring` | Marker: the master key is in the OS credential store. Do not delete while passwords are stored. If the store lost the key, delete it to start with a new one; stored passwords must then be entered again | None |
| `gofle.log`, `gofle.log.1` | Application log, up to 5 MB, and its previous part | None |

The desktop app and the CLI use the same files and can run at the same time. Each
keeps the recent files, history and settings that the other one saved.
`saved_session.json` is the exception: the last program to save it wins.

If a JSON file is damaged, GoFLE uses the defaults and writes a warning to `gofle.log`.
An old `saved_tabs.json` is converted to `saved_session.json` on start.

---

## settings.json

A flat JSON object. All keys, defaults and limits are in
[Settings Reference](settings-reference.md). A short example:

```json
{
  "theme": "system",
  "language": "en",
  "save_tabs_exit": true,
  "log_font_size": 13,
  "word_wrap": false,
  "max_recent_files": 20,
  "ssh_connect_timeout_sec": 10,
  "remember_passwords": true
}
```

---

## recent.json

An array, newest first:

```json
[
  {
    "path": "/var/log/syslog",
    "file_size": 482133,
    "last_opened": "2026-12-22 10:00:00",
    "is_ssh": false
  },
  {
    "path": "ssh://10.0.0.5:22/var/log/nginx/access.log",
    "file_size": 1048576,
    "last_opened": "2026-12-22 09:30:00",
    "is_ssh": true,
    "ssh": {
      "host": "10.0.0.5",
      "port": 22,
      "username": "v2:...",
      "remote_file_path": "/var/log/nginx/access.log",
      "auth_type": "key",
      "key_path": "/home/user/.ssh/id_ed25519",
      "key_passphrase": "v2:..."
    }
  }
]
```

| Field | Type | Description |
|-------|------|-------------|
| `path` | string | Local path, or the URL of a remote log |
| `file_size` | int | Size in bytes when it was opened |
| `last_opened` | string | Local time, `YYYY-MM-DD HH:MM:SS` |
| `is_ssh` | bool | `true` for every remote log, FTP included |
| `ssh` | object | Connection, remote logs only |

### Connection Object

| Field | Type | Description |
|-------|------|-------------|
| `host`, `port` | string, int | Server address |
| `username` | string | **Encrypted** |
| `remote_file_path` | string | Path on the server |
| `auth_type` | string | `password` or `key` |
| `password` | string | **Encrypted** |
| `key_path` | string | Path to the private key |
| `key_passphrase` | string | **Encrypted** |
| `protocol` | string | `ssh` or `ftp`. Missing means `ssh` |
| `tls_mode` | string | FTP only: `explicit`, `implicit` or `none`. Missing means `explicit` |

---

## saved_session.json

```json
{
  "active_tab_id": "tab_1",
  "top_level": [
    { "type": "group", "id": "group_1" },
    { "type": "tab", "id": "tab_2" }
  ],
  "tabs": [
    { "id": "tab_1", "title": "syslog", "path": "/var/log/syslog", "is_ssh": false, "group_id": "group_1" },
    { "id": "tab_2", "title": "app.log", "path": "/home/user/app.log", "is_ssh": false }
  ],
  "groups": [
    { "id": "group_1", "title": "System", "color": "#3b82f6", "collapsed": false, "member_ids": ["tab_1"] }
  ]
}
```

| Field | Description |
|-------|-------------|
| `active_tab_id` | Tab that is shown after the restore |
| `top_level` | Order of the tab bar. A group takes one place |
| `tabs` | Open tabs. A remote tab also has `ssh`, the [connection object](#connection-object) |
| `groups` | Tab groups. `member_ids` is the order of tabs in the group |

Scroll position and search text are not saved.

---

## history.json

Entries by input field, newest first:

```json
{ "search": ["ERROR|WARN", "timeout"] }
```

---

## search_presets.json

Presets of the desktop app and the CLI viewer. If the file is damaged, GoFLE reports an
error and does not overwrite it.

```json
[
  {
    "name": "Production errors",
    "query": "timeout",
    "levels": ["ERROR"],
    "exclude_patterns": ["healthcheck"],
    "nearby_query": "UserService",
    "nearby_mode": "before",
    "nearby_window": 15
  }
]
```

| Field | Type | Description |
|-------|------|-------------|
| `name` | string | Preset name. Case does not matter |
| `query`, `secondary_query` | string | Search patterns |
| `is_regex`, `case_sensitive`, `invert_match` | bool | Search options |
| `exclude_patterns`, `exclude_is_regex` | string[], bool | Exclude filter |
| `nearby_query`, `nearby_mode`, `nearby_window` | string, string, int | Nearby filter: `before`, `after` or `either`; up to 200 lines |
| `levels` | string[] | `ERROR`, `WARN`, `INFO`, `DEBUG`, `OTHER` |
| `time_from`, `time_to` | string | RFC 3339 or `YYYY-MM-DD HH:MM:SS` |
| `time_require_stamp` | bool | Drop lines without a recognized timestamp |
| `line_start`, `line_end` | int | Line range, 0-based; `line_end` is not included |
| `ctx_before`, `ctx_after` | int | Context lines, used by the CLI only |
| `range_mode` | string | `from_cursor`, or `last_n` for the last `last_n` lines. Replaces `line_start` and `line_end` |
| `last_n` | int | Number of lines for `last_n` |
| `top_mode` | bool | Show the Top panel, desktop app only |

All fields except `name` are optional.

---

## Encryption Details

- **Algorithm**: AES-256-GCM. Values look like `v2:<hex nonce+ciphertext>`; the AES key is HKDF-SHA256 of the master key
- **Master key**: 32 random bytes, generated once. Kept in the OS credential store (service `gofle`) when available, else in `secret.key` (0600). `GOFLE_KEYRING=off` forces the file
- **Nonce**: Random per-encryption, stored with ciphertext
- **Scope**: SSH/FTP usernames, passwords, key passphrases
- **Never encrypted**: File paths, hostnames, settings, presets
- **Older values**: Values without the `v2:` prefix (Argon2id-derived key, older builds) are still read and rewritten as `v2:` on start. Older GoFLE builds cannot read `v2:` values
- **Permissions**: The config directory is set to 0700 and its files to 0600 on every start

## Backup & Migration

**Backup**: Copy entire config directory. If `secret.keyring` is present, the master key is in the OS credential store and is not in the copy: restored passwords decrypt only on a machine whose store holds that key. Otherwise re-enter them.

**Migration**: Config files are forward-compatible. New fields get defaults. Downgrade may lose new settings.

**Reset**: Delete config directory → fresh defaults on next launch.

## Related Information

- [Settings UI](settings-ui.md)
- [Settings Reference](settings-reference.md)
- [Security Notes](../../../SECURITY.md)
