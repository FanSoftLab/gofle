# CLI Usage Examples

> **Content type**: Task — examples for common tasks.
> **Audience**: Terminal users, automation
> **Verified**: 2026-12-28 — commands and flags match `gofle_cli --help`

## Purpose

Show how to use `gofle_cli` for common tasks. All flags are in
[CLI Commands](cli-commands.md).

---

## Local Files

```bash
gofle_cli /var/log/syslog
gofle_cli /var/log/app.log.1.gz
```

---

## SSH

```bash
# Ask for a password, then browse the server
gofle_cli ssh user@10.0.0.5

# Open one file
gofle_cli ssh deploy@10.0.0.5 --remote /var/log/app.log

# Another port and a private key
gofle_cli ssh deploy@10.0.0.5 -p 2222 -k ~/.ssh/id_ed25519 --remote /var/log/nginx/access.log
```

---

## FTP and FTPS

```bash
# Explicit FTPS (default)
gofle_cli ftp user@ftp.example.com --remote /logs/app.log

# Implicit FTPS
gofle_cli ftp user@ftp.example.com --port 990 --remote /logs/app.log --tls implicit

# Plain FTP, no encryption
gofle_cli ftp user@ftp.example.com --remote /logs/app.log --tls none
```

---

## Print to Stdout

```bash
# Filter
gofle_cli ssh user@host --remote /var/log/app.log --dump | grep ERROR

# Count lines
gofle_cli ssh user@host --remote /var/log/app.log --dump | wc -l

# Save a copy
gofle_cli ssh user@host --remote /var/log/app.log --dump > app.log
```

`--dump` prints the file once and exits. It does not follow new lines.

---

## Recent Logs, Presets, Session

```bash
# Open recent entry 3
gofle_cli recent open 3

# Copy presets to another computer
gofle_cli presets export my-presets.json
gofle_cli presets import my-presets.json

# Open the tabs of the last session
gofle_cli session restore
```

---

## Scripts

A script cannot answer a password prompt, so use a private key without a passphrase. The
host must already be in `known_hosts` of GoFLE: connect once by hand first.

### Daily Error Check

```bash
#!/bin/bash
# /etc/cron.daily/check-errors
KEY=/root/.ssh/logs_ed25519
errors=$(gofle_cli ssh logs@prod-server -k "$KEY" --remote /var/log/app.log --dump | grep -c ERROR)
if [ "$errors" -gt 0 ]; then
    echo "Found $errors errors" | mail -s "Production errors" ops@example.com
fi
```

### Archive Yesterday's Log

```bash
#!/bin/bash
day=$(date -d yesterday +%F)
gofle_cli ssh logs@log-server -k ~/.ssh/logs_ed25519 \
    --remote "/var/log/app-$day.log" --dump | gzip > "app-$day.log.gz"
```

---

## Related Information

- [CLI Overview](cli-overview.md)
- [CLI Commands](cli-commands.md)
- [CLI Viewer Keys](cli-viewer-keys.md)
- [SSH Connection](../troubleshooting/ssh-connection.md)
