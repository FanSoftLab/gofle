# Settings Reference Table

> **Content type**: Reference — complete settings in tabular format for quick lookup.
> **Audience**: Advanced users, administrators
> **Verified**: 2026-12-22 — matches `pkg/config/config.go` and the Settings dialog

## Purpose

Single-table reference of all settings with keys, types, defaults, and config file location.

## Complete Settings Table

All settings are in `settings.json`. A missing key gets the default. No setting needs a
restart unless noted.

| Setting | JSON Key | Type | Default | Valid Values |
|---------|----------|------|---------|--------------|
| **Appearance** | | | | |
| Theme | `theme` | string | `system` | `system`, `dark`, `light` |
| Language | `language` | string | `system` | `system`, `uk`, `en` |
| Log Font | `log_font_family` | string | `monospace` | CSS font list, for example `'JetBrains Mono', monospace` |
| Font Size | `log_font_size` | int | `13` | `11`–`22`; other values reset to `13` |
| Line Density | `line_density` | string | `normal` | `compact`, `normal`, `comfortable` |
| Word Wrap | `word_wrap` | bool | `false` | `true`, `false` |
| Line Numbers | `show_line_numbers` | bool | `true` | `true`, `false` |
| **Viewer** | | | | |
| View Mode | `view_mode` | string | `split` | `split`, `results`, `normal` |
| Follow on Open | `default_follow` | bool | `true` | `true`, `false` |
| Match Case on Open | `default_search_case` | bool | `false` | `true`, `false` |
| Regex on Open | `default_search_regex` | bool | `false` | `true`, `false` |
| Invert on Open | `default_search_invert` | bool | `false` | `true`, `false` |
| Results Orientation | `search_orientation` | string | `horizontal` | `horizontal`, `vertical` |
| Results Side | `search_side` | string | `bottom` | `bottom`, `top`, `left`, `right` |
| **Search** | | | | |
| Second Field Mode | `default_search_combine` | string | `or` | `or`, `and` |
| Context Before | `ctx_before` | int | `0` | `0`–`50` |
| Context After | `ctx_after` | int | `0` | `0`–`50` |
| Nearby Mode | `nearby_mode` | string | `either` | `either`, `before`, `after` |
| Nearby Window | `nearby_window` | int | `10` | from `1`; the search uses at most `200` |
| Exclude as Regex | `exclude_regex_default` | bool | `false` | `true`, `false` |
| Require Timestamp | `time_require_stamp` | bool | `false` | `true`, `false` |
| Top: Max Rows | `top_limit` | int | `100` | `10`–`1000` |
| Highlight Primary | `hl_primary` | bool | `true` | `true`, `false` |
| Highlight AND | `hl_secondary` | bool | `true` | `true`, `false` |
| Highlight Nearby | `hl_nearby` | bool | `true` | `true`, `false` |
| Highlight Exclude | `hl_exclude` | bool | `false` | `true`, `false` |
| **Session** | | | | |
| Remember Open Tabs | `save_tabs_exit` | bool | `true` | `true`, `false` (deletes the saved session) |
| On Startup | `startup_behavior` | string | `session` | `session`, `empty`, `open_dialog` |
| Confirm Closing Remote Tabs | `confirm_close_tab` | bool | `true` | `true`, `false` |
| Recent List Size | `max_recent_files` | int | `20` | `1`–`200` |
| Search History Size | `max_history_size` | int | `100` | `1`–`1000` |
| **Remote** | | | | |
| Connection Timeout | `ssh_connect_timeout_sec` | int | `10` | `3`–`120` seconds |
| Download Silence Timeout | `remote_stall_timeout_sec` | int | `60` | `10`–`600` seconds |
| Auto-Accept Host Key | `auto_accept_host_key` | bool | `false` | `true`, `false` |
| Remember Passwords | `remember_passwords` | bool | `true` | `true`, `false` (deletes stored passwords) |
| Failed Attempt Limit | `conn_max_attempts` | int | `20` | `1`–`100` |
| Attempt Window | `conn_attempt_window_min` | int | `5` | `1`–`120` minutes |
| Lockout Duration | `conn_lockout_min` | int | `1` | `1`–`120` minutes |
| **CLI** | | | | |
| Mouse Capture | `cli_mouse` | bool | `true` | `true`, `false`; key `M` in the viewer |
| **Not in the Settings dialog** | | | | |
| Default SSH Port | `default_ssh_port` | int | `22` | |
| Default FTP Port | `default_ftp_port` | int | `21` | |
| Window Size | `window_width`, `window_height` | int | `1280`, `800` | Saved on exit |
| Window Maximized | `window_maximized` | bool | `true` | Saved on exit |
| Results Pane Size | `search_pane_height`, `search_pane_width` | int | `0` (half) | Percent of the window, `1`–`99`; saved when you resize the pane |

The master key for stored passwords is not a setting. See
[Encryption Details](config-files.md#encryption-details).

## Default Search Presets (Built-in)

None — presets are user-created only.

## Environment Variables

| Variable | Description |
|----------|-------------|
| `GOFLE_KEYRING=off` | Keep the master key in `secret.key` instead of the OS credential store |

Settings themselves cannot be set with environment variables.

## Related Information

- [Settings UI](settings-ui.md)
- [Config Files](config-files.md)
- [Security Notes](../../../SECURITY.md#security-related-configuration)
