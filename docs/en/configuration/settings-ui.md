# Settings UI Reference

> **Content type**: Reference — complete settings organized by tab.
> **Audience**: All users
> **Verified**: 2026-12-22 — matches `frontend/src/settings_manager.ts` and `pkg/config/config.go`

## Purpose

Document every user-facing setting in the GoFLE Settings dialog.

## Settings Tabs

### Appearance

| Setting | Values | Default | Description |
|---------|--------|---------|-------------|
| **Theme** | `System`, `Dark`, `Light` | `System` | Color theme. "System" follows the OS. |
| **Language** | `uk`, `en`, `system` | `system` | Interface language. "System" follows OS locale. |
| **Log Font** | `monospace`, `JetBrains Mono`, `Fira Code`, `Cascadia Code`, `Medeo Mono`, `Consolas` | `monospace` | Font of the log text. |
| **Font Size** | `12`, `13`, `14`, `15`, `16`, `18` px | `13` | Log text size. |
| **Line Density** | `Compact`, `Normal`, `Comfortable` | `Normal` | Vertical spacing between log rows. |
| **Word Wrap** | `On`, `Off` | `Off` | Wrap long lines (no horizontal scroll). Heavier scrolling on huge files. |
| **Line Numbers** | `On`, `Off` | `On` | Show line number column left of log text. |

### Viewer

| Setting | Values | Default | Description |
|---------|--------|---------|-------------|
| **View Mode** | `Split` (Log + Results), `Results Only`, `Log Only` | `Split` | Default pane layout when opening a file. |
| **Follow (Tail)** | `On`, `Off` | `On` | Enable follow mode when opening a file. |
| **Search Orientation** | `Horizontal`, `Vertical` | `Horizontal` | Results pane above/below (Horizontal) or left/right (Vertical). |
| **Results Side** | `Bottom`, `Top`, `Left`, `Right` | `Bottom` | Which side of log holds results pane. In a small window the results are a side panel over the log; `R` or the toolbar button opens it. |
| **Match Case**, **Regex**, **Invert** | `On`, `Off` | `Off` | Search options of a newly opened tab. |

### Search

| Setting | Values | Default | Description |
|---------|--------|---------|-------------|
| **Second Field Mode** | `OR`, `AND` | `OR` | How the second search field is combined with the first. |
| **Context Lines Before** | `0`–`50` | `0` | Lines shown before each match in the results. |
| **Context Lines After** | `0`–`50` | `0` | Lines shown after each match in the results. |
| **Default Nearby Mode** | `Either`, `Before`, `After` | `Either` | Default for Nearby filter. |
| **Default Nearby Window** | from `1` | `10` | Default window in lines for Nearby filter. The search uses at most 200. |
| **Exclude as Regex** | `On`, `Off` | `Off` | Treat Exclude patterns as regex by default. |
| **Require Timestamp** | `On`, `Off` | `Off` | Default for Time filter: drop lines without parseable timestamp. |
| **Top: Max Unique Rows** | `10`–`1000` | `100` | Maximum unique patterns shown in Top aggregation. |
| **Highlight: Primary** | `On`, `Off` | `On` | Highlight primary query terms in log text. |
| **Highlight: AND** | `On`, `Off` | `On` | Highlight AND field terms in log text. |
| **Highlight: Nearby** | `On`, `Off` | `On` | Highlight Nearby pattern terms in log text. |
| **Highlight: Exclude** | `On`, `Off` | `Off` | Highlight Exclude pattern terms in log text. |

### Session

| Setting | Values | Default | Description |
|---------|--------|---------|-------------|
| **Remember Open Tabs** | `On`, `Off` | `On` | Save tabs on exit; restore on next launch. |
| **On Startup** | `Restore tabs`, `Empty`, `Open dialog` | `Restore tabs` | What GoFLE shows after launch. |
| **Recent List Size** | `1`–`200` | `20` | Maximum entries in Recent (Ctrl+R) list. |
| **Search History Size** | `1`–`1000` | `100` | Maximum saved queries in search input history. |
| **Confirm Closing SSH/FTP Tabs** | `On`, `Off` | `On` | Prompt before closing tab with active remote connection. |

### Remote

| Setting | Values | Default | Description |
|---------|--------|---------|-------------|
| **Connection Timeout** | `3`–`120` sec | `10` | Seconds to wait for SSH/FTP connection before abort. |
| **Download Silence Timeout** | `10`–`600` sec | `60` | Abort if no bytes received for this long during initial download. Slow but active transfers not affected. |
| **Auto-Accept Host Key** | `On`, `Off` | `Off` | **Dangerous**: store unknown SSH host key / FTPS cert without prompting. Unsafe on untrusted networks. |
| **Remember Passwords** | `On`, `Off` | `On` | Store passwords and key passphrases, encrypted. "Off" deletes the stored ones. |
| **Failed Attempt Limit** | `1`–`100` | `20` | After this many failed connections to one host, pause further tries. Successful connections and directory browsing do not count. |
| **Attempt Window** | `1`–`120` min | `5` | Time span for counting failed attempts. |
| **Lockout Duration** | `1`–`120` min | `1` | Minutes to block new attempts after limit exceeded. |

## Settings Persistence

- Stored in `settings.json` in config directory
- Changes apply immediately, without a restart
- Exported/imported with config directory backup

## Config Directory Locations

| Platform | Path |
|----------|------|
| Linux | `~/.config/gofle/` |
| macOS | `~/Library/Application Support/gofle/` |
| Windows | `%APPDATA%\gofle\` |

## Related Information

- [Config Files](config-files.md)
- [Settings Reference](settings-reference.md)
- [CLI Settings](../cli-reference/cli-commands.md#settings)