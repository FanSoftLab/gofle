# Troubleshooting Index

> **Content type**: Reference — find a topic by symptom.
> **Audience**: All users
> **Verified**: 2026-12-28

## Purpose

Find the page that matches your symptom.

---

## By Symptom

| Symptom | Topic |
|---------|-------|
| Cannot connect to an SSH server | [SSH Connection](ssh-connection.md) |
| SSH host key changed | [Host key](ssh-connection.md#host-key-verification-failed) |
| SSH login rejected | [Authentication](ssh-connection.md#authentication-failed) |
| Cannot connect to an FTP server | [FTP Connection](ftp-connection.md) |
| FTPS certificate changed | [Certificate](ftp-connection.md#certificate-trust-failed) |
| TLS error over FTP | [TLS handshake](ftp-connection.md#tls-handshake-failed) |
| New remote lines do not appear | [SSH](ssh-connection.md#follow-not-updating), [FTP](ftp-connection.md#follow-not-updating) |
| A file opens slowly | [Slow indexing](performance.md#slow-indexing) |
| High memory usage | [Memory](performance.md#high-memory-usage) |
| A file looks empty or unreadable | [Empty file](performance.md#file-opens-empty) |
| Search finds nothing | [No results](search-issues.md#no-results) |
| The search field shows a regex error | [Regex error](search-issues.md#regex-error) |
| Filters give an unexpected result | [Advanced filters](search-issues.md#advanced-filters-not-working) |
| Shortcuts do not work | [Shortcuts](ui-issues.md#shortcuts-not-working) |
| The window looks wrong or closes | [UI Issues](ui-issues.md) |
| Tabs were not restored | [Tabs](data-recovery.md#tabs-not-restored) |
| Settings were reset | [Damaged files](data-recovery.md#config-corrupted) |
| Saved passwords disappeared | [Passwords](data-recovery.md#lost-ssh-credentials) |

---

## Log Locations

GoFLE writes warnings and errors to `gofle.log`. The file is limited to 5 MB; the previous
part is `gofle.log.1`.

| Platform | Log File |
|----------|----------|
| Linux | `~/.config/gofle/gofle.log` |
| macOS | `~/Library/Application Support/gofle/gofle.log` |
| Windows | `%APPDATA%\gofle\gofle.log` |

---

## Reporting Issues

Open an issue at <https://github.com/FanSoftLab/gofle/issues> with:

- the version (**Help** in the app, or `gofle_cli version`) and the operating system
- the steps, what you expected and what happened
- the related lines of `gofle.log`. Remove host names and user names first

Report a vulnerability as described in [Security Notes](../../../SECURITY.md).

---

## Related Information

- [Prerequisites](../getting-started/prerequisites.md)
- [Config Files](../configuration/config-files.md)
