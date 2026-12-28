# Migration Guides

> **Content type**: Release documentation — what to do when you update GoFLE.
> **Audience**: All users
> **Verified**: 2026-12-28 — matches `CHANGELOG.md`

## Purpose

List the changes that need your attention after an update. All changes are in the
[Changelog](changelog.md).

---

## Before You Update

Settings are converted on the first start. An older version cannot read all of the new files,
so make a copy if you may want to go back:

```bash
cp -a ~/.config/gofle ~/gofle-backup
```

Then install the new version as described in the
[README](../../../README.md#install), or run `scripts/update.sh` if you build GoFLE yourself.

---

## To the Next Release

- An FTP login saved without a TLS mode opens with explicit FTPS, not plain FTP. For a server
  without TLS, select **No TLS (plain)** and enter the password again: a password saved for
  FTPS is not used for plain FTP.

---

## From 2.0 or 2.1 to 2.2

| Change | What to do |
|--------|-----------|
| Web mode (`-web`) is removed | Use the desktop app or `gofle_cli`. `GOFLE_WEB_TOKEN` has no effect |
| The master key moved to the credential store of the operating system | Nothing. Do not delete `secret.keyring` while you need the stored passwords |
| Stored passwords have a new format | Nothing. Older versions cannot read them |
| Search presets of the desktop app moved to `search_presets.json` | Nothing. If the CLI has a different preset with the same name, "(2)" is added to the name |
| The size of the results pane is reset to half | Drag the splitter once |

---

## Go Back to an Older Version

1. Close GoFLE.
2. Replace the config directory with the copy you made before the update.
3. Install the older version from the
   [releases page](https://github.com/FanSoftLab/gofle/releases).

---

## Related Information

- [Changelog](changelog.md)
- [Config Files](../configuration/config-files.md)
- [Data Recovery](../troubleshooting/data-recovery.md)
