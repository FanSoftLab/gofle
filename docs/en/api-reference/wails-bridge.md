# Wails Bridge API Reference

> **Content type**: Reference — Go methods exposed to the frontend via Wails v2.
> **Audience**: Frontend developers, contributors
> **Verified**: 2026-12-22 — matches the exported methods of `App` (`app*.go`, `exports.go`)

## Purpose

Document the `App` methods the frontend calls through `window.go.main.App.*`, and the
events the backend sends.

Every method returns a Promise. A Go `error` rejects it. Signatures below are the Go
ones; `int64` is a `number` in TypeScript. After you change a method, run
`wails generate module` to refresh `frontend/src/wailsjs/`.

---

## Local Files and Tabs

| Method | Description |
|--------|-------------|
| `OpenFile(filePath string) (*FileStatsResponse, error)` | Open a local log. A path that is already open returns its existing tab |
| `OpenFiles(paths []string) ([]*FileStatsResponse, error)` | Open several logs. A failed file is skipped and reported with a `file_error` event |
| `OpenFileDialog() (*FileStatsResponse, error)` | Native file picker, one file |
| `OpenMultipleFilesDialog() ([]*FileStatsResponse, error)` | Native file picker, several files |
| `CloseTab(tabID string) (bool, error)` | Close a tab and delete its temporary files. `false` if there is no such tab |
| `SetActiveTab(tabID string) (bool, error)` | Mark a tab as active. `false` if there is no such tab |
| `RenameTab(tabID, newName string) (bool, error)` | Change the tab title. The file is not renamed |
| `SetAutoScroll(tabID string, enabled bool)` | Turn follow on or off for a tab |

Tab order and groups live in the frontend. It saves them with `SaveSession`.

### `FileStatsResponse`

```typescript
interface FileStatsResponse {
  tab_id: string;
  file_path: string;      // local path, or a display URL for a remote log
  file_name: string;
  file_size: number;
  total_lines: number;
  matched_lines: number;
  is_ssh: boolean;        // true for SSH and FTP tabs
  is_ftp: boolean;        // true for FTP and FTPS tabs
  ssh?: SSHConfigSummary; // remote tabs only, without passwords
}
```

---

## Log Content

| Method | Description |
|--------|-------------|
| `GetLogLines(tabID string, start, count int64) ([]LogLineResponse, error)` | Lines `[start, start+count)` of the log |
| `GetFilteredLines(tabID string, start, count int64) ([]LogLineResponse, error)` | The same range of the search results |
| `GetLevelStats(tabID string) (map[string]int64, error)` | Counters `E` (ERROR, FATAL, PANIC) and `W` (WARN) |

`start` is 0-based. An unknown tab or a range past the end gives an empty list.

```typescript
interface LogLineResponse {
  index: number;     // 0-based line number in the log
  content: string;
  is_match: boolean; // false for a context line around a match
}
```

---

## Search

### `SearchLines`

```go
SearchLines(tabID, query string, isRegex, caseSensitive, invertMatch bool, secondaryQuery string) (int64, error)
```

Search a tab without advanced filters and return the number of result rows.
`secondaryQuery` must match on the same line (AND). Empty queries clear the results.
Read the rows with `GetFilteredLines`.

### `SearchLinesAdvanced`

```go
SearchLinesAdvanced(tabID, query string, isRegex, caseSensitive, invertMatch bool, secondaryQuery string, filterJSON string) (int64, error)
```

The same search with filters. `filterJSON` is a JSON object; every key is optional:

| Key | Type | Description |
|-----|------|-------------|
| `secondary_mode` | string | `and` (default) or `or` |
| `exclude_patterns` | string[] | Drop lines that match any of these |
| `exclude_is_regex` | bool | Treat exclude patterns as regular expressions |
| `nearby_query` | string | Pattern that must occur near the match |
| `nearby_mode` | string | `either` (default), `before`, `after` |
| `nearby_window` | int | Distance in lines, default 10, at most 200 |
| `levels` | string[] | `ERROR`, `WARN`, `INFO`, `DEBUG`, `OTHER` |
| `line_start`, `line_end` | int | Range `[line_start, line_end)`, 0-based. `line_end` 0 means the end of the file |
| `time_from`, `time_to` | string | Inclusive bounds: RFC 3339 or `2006-01-02 15:04:05` |
| `time_require_stamp` | bool | Drop lines without a recognized timestamp |
| `context_before`, `context_after` | int | Context lines around each match, at most 50 |

With context lines, the returned number includes them.

```typescript
const rows = await window.go.main.App.SearchLinesAdvanced(
  tabId, 'timeout', false, false, false, '',
  JSON.stringify({ levels: ['ERROR'], exclude_patterns: ['healthcheck'] }),
);
```

A new search in the same tab cancels the previous one. New lines of a followed log go
through the same query and filters. A regular expression may have at most 256
characters.

### `HighlightRegex`

```go
HighlightRegex(pattern string, lines []string) ([][]int, error)
```

Returns the matches in each line as a flat list of start and end positions in
UTF-16 units, for marking them in the log. Case is ignored.

### `ValidateRegex`

```go
ValidateRegex(pattern string) (RegexValidationResult, error)
```

Returns `{ is_valid: boolean, error_message: string }`. The syntax is Go RE2.

---

## Export

| Method | Description |
|--------|-------------|
| `SaveSearchResults(tabID string) (string, error)` | Save the search results, each line with its 1-based number |
| `SaveFullLogAs(tabID string) (string, error)` | Save the whole log |

Both show the native save dialog and return the saved path, or an empty string if the
user cancels. They refuse to write over the log being viewed.

---

## Remote Logs

| Method | Description |
|--------|-------------|
| `OpenRemoteFile(cfg remote.Config) (*FileStatsResponse, error)` | Open an SSH or FTP log, chosen by `cfg.protocol` |
| `ListRemoteFiles(cfg remote.Config, path string) ([]remote.DirEntry, error)` | List a remote directory. An empty path or `~` is the home directory |
| `AckFTPCert(host string) error` | Trust the FTPS certificate reported for this host |
| `AckSSHHost(host string) error` | Trust the SSH host key reported for this host |
| `AcceptSSHHost(host string) (*FileStatsResponse, error)` | Trust the SSH host key and repeat the open |
| `OpenSSHFile(sshCfg SSHConfig) (*FileStatsResponse, error)` | SSH-only form of `OpenRemoteFile` |
| `ListSSHFiles(sshCfg SSHConfig, path string) ([]ssh.DirEntry, error)` | SSH-only form of `ListRemoteFiles` |

```typescript
interface RemoteConfig {
  protocol: string;         // "ssh" | "ftp"
  host: string;
  port: number;
  username: string;
  auth_type: string;        // "password" | "key" (key: SSH only)
  password?: string;
  key_path?: string;
  key_passphrase?: string;
  remote_file_path: string;
  tls_mode?: string;        // FTP: "" or "explicit", "implicit", "none"
}

interface DirEntry {
  name: string;
  path: string;
  kind: string;             // "dir" | "file" | "symlink"
  size: number;
  mod_time: number;         // unix seconds
}
```

**Trust flow.** When the host key or certificate is unknown, the open or list call
fails. Show the fingerprint from the error, call `AckSSHHost` or `AckFTPCert` after the
user agrees, then repeat the call. A changed key or certificate is always refused.

**Passwords.** The backend never returns stored passwords. A summary has
`has_password` and `has_key_passphrase` instead, and the backend fills in the stored
values when it connects.

---

## Session and Recent Files

| Method | Description |
|--------|-------------|
| `SaveSession(s config.SavedSession) error` | Save tabs, groups, order and the active tab |
| `GetSavedSession() (config.SavedSession, error)` | Read the saved session, without passwords |
| `ClearSavedSession() error` | Delete the saved session |
| `RestoreTab(item config.SavedTabItem) (*FileStatsResponse, error)` | Reopen a saved tab under its old id |
| `GetRecentFiles() ([]config.RecentFileItem, error)` | Recent local, SSH and FTP logs, without passwords |
| `RemoveRecentFile(path string) (bool, error)` | Remove one recent entry |
| `ClearRecentFiles() (bool, error)` | Remove all recent entries |

The fields are described in [Config Files](../configuration/config-files.md).

---

## Search Presets

| Method | Description |
|--------|-------------|
| `GetSearchPresets() ([]config.SearchPreset, error)` | All presets, shared with the CLI |
| `SaveSearchPreset(p config.SearchPreset) error` | Add a preset, or replace the one with the same name |
| `RemoveSearchPreset(name string) error` | Delete a preset |
| `MigrateSearchPresets(raw string) error` | Add presets of older versions from `localStorage`; never replaces one |

---

## Input History

| Method | Description |
|--------|-------------|
| `GetInputHistory(namespace string) ([]string, error)` | Entries, newest first |
| `AddInputHistory(namespace, value string) error` | Add an entry; a duplicate moves to the top |
| `RemoveInputHistoryItem(namespace, value string) error` | Remove one entry |
| `ClearInputHistory(namespace string) error` | Remove all entries |
| `SetMaxHistorySize(size int) error` | Set the limit per namespace |

The search field uses the namespace `search`.

---

## Settings and Layout

| Method | Description |
|--------|-------------|
| `GetSettings() (map[string]any, error)` | All settings, plus `startup_args` (files given on the command line) |
| `SaveAppSettings(settings map[string]any) error` | Save the given settings; missing keys keep their value |
| `SaveSettings(theme, language string, saveTabs bool) error` | Save only these three |
| `SaveLogFontSize(px int) error` | Save the log font size, limited to 11–22 |
| `GetSearchPaneHeight() (int, error)`, `SaveSearchPaneHeight(height int) error` | Results pane size in percent, horizontal layout |
| `GetSearchPaneWidth() (int, error)`, `SaveSearchPaneWidth(width int) error` | Results pane size in percent, vertical layout |
| `GetSearchPaneLayout() (map[string]string, error)` | `orientation` and `side` of the results pane |
| `SaveSearchPaneLayout(orientation, side string) error` | Save them |

Keys and defaults are in [Settings Reference](../configuration/settings-reference.md).

---

## Application

| Method | Description |
|--------|-------------|
| `GetVersion() string` | Application version |
| `GetWindowGeometry() (int, int, bool)` | Used by `main.go` at startup |
| `Startup`, `Shutdown`, `SaveCurrentWindowGeometry` | Wails lifecycle hooks; do not call them from the frontend |

---

## Events

The backend sends these events. Listen with `window.runtime.EventsOn(name, callback)`.

| Event | Payload | When |
|-------|---------|------|
| `file_updated` | `{tab_id, total_lines, file_size, added_lines, match_count}` | A followed log grew or was rotated, or its search caught up |
| `file_error` | `{path, error}` or `{tab_id, error}` | A file in a batch did not open, or a tab can no longer be read |
| `file_truncated` | `{path, limit_gb}` | A compressed log was cut at the unpack limit |
| `search_progress` | `{tabId, gen, count, done}` | Matches so far, at most ten times a second |
| `ssh:progress` | `{stage, done, total, host}` | Opening an SSH or FTP log. `total` is -1 when the size is unknown |
| `app:open-files` | `{paths, files}` | A second GoFLE start passed its files to this window |
| `app:before-close` | none | The window is closing; save the session now |

## Related Information

- [Go Packages](go-packages.md)
- [Frontend Modules](frontend-modules.md)
