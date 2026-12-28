# Linux Package Install

> **Content type**: Task — install GoFLE system-wide or per-user on Linux.
> **Audience**: Linux end users
> **Prerequisites**: Built binary from [Docker Build](install-docker.md) or [Local Build](install-local.md)
> **Verified**: 2026-10-29 — tested on Ubuntu 22.04, Fedora 39

## Purpose

Install the GoFLE binary, icon, and desktop entry so GoFLE appears in the application menu and can be set as default handler for `.log`/`.txt` files.

## Prerequisites

- The `gofle` binary in `dist/`, in the repository root or next to the script
- A desktop environment (GNOME, KDE, XFCE and others)
- `sudo` for system-wide install (optional)

## Procedure

### System-wide Install (requires sudo)

```bash
sudo ./scripts/install.sh --system
```

Installs to:
- Binary: `/usr/local/bin/gofle`
- Icon: `/usr/share/icons/hicolor/512x512/apps/gofle.png`
- Desktop entry: `/usr/share/applications/gofle.desktop`

### Per-user Install (no sudo)

```bash
./scripts/install.sh --user
```

Installs to:
- Binary: `~/.local/bin/gofle`
- Icon: `~/.local/share/icons/hicolor/512x512/apps/gofle.png`
- Desktop entry: `~/.local/share/applications/gofle.desktop`

Add `--install-cli` to either command to install `gofle_cli` too.

**Note**: Ensure `~/.local/bin` is in your `PATH`.

## Expected Result

- GoFLE appears in the application menu
- `.log` and `.txt` files can be associated with GoFLE via "Open With"
- Command `gofle` works from terminal (if install directory in PATH)

## Verification

```bash
# Check binary in PATH
which gofle

# Check desktop entry
ls ~/.local/share/applications/gofle.desktop  # or /usr/share/applications/

# Launch from menu or terminal
gofle
```

## Troubleshooting

| Symptom | Cause | Resolution |
|---------|-------|------------|
| `gofle: command not found` | Install dir not in PATH | Add `~/.local/bin` to PATH in `~/.bashrc` or `~/.zshrc` |
| Icon not showing in menu | Icon cache stale | Run `gtk-update-icon-cache -f ~/.local/share/icons/hicolor` |
| Desktop entry not appearing | Desktop database stale | Run `update-desktop-database ~/.local/share/applications` |
| "No such file" for binary | Binary not at expected location | Run `./build.sh` first (writes `dist/gofle`) |

## Uninstall

```bash
# System-wide
sudo ./scripts/uninstall.sh --system

# Per-user
./scripts/uninstall.sh --user
```

## Related Information

- [Docker Build](install-docker.md)
- [Local Build](install-local.md)
- [First Run](first-run.md)
- [Configuration Directory](../configuration/config-files.md)