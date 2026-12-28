# Data Recovery Troubleshooting

> **Content type**: Troubleshooting — lost tabs, settings and passwords.
> **Audience**: All users
> **Verified**: 2026-12-28 — matches `pkg/config`

## Purpose

Restore tabs, settings, recent logs and saved passwords. The files are in the
[config directory](../configuration/config-files.md#config-directory). Close the desktop
app and the CLI before you change them, and make a copy first:

```bash
cp -a ~/.config/gofle ~/gofle-backup
```

---

## Tabs Not Restored

1. Check **Settings → Session**: **Remember open tabs** must be on, and **Startup behavior**
   must be **Restore session**.
2. If GoFLE was started with a file, it opens this file. Start it without arguments.
3. The desktop app and the CLI share one saved session. The last one to save it wins. To see
   what is saved, run `gofle_cli session show`.
4. A local file that was moved or deleted cannot be restored. For an SSH or FTP tab, open the
   log again and enter the login.

---

## Config Corrupted

If a file is not valid JSON, GoFLE uses the defaults and writes a warning to `gofle.log`.
The next change of the settings overwrites `settings.json`.

1. Close GoFLE.
2. Find the error: `jq . ~/.config/gofle/settings.json`.
3. Correct the file, or delete it to get the defaults.

A damaged `search_presets.json` is an exception: GoFLE reports an error and does not
overwrite it.

---

## Lost SSH Credentials

This applies to FTP passwords too. They are encrypted in `recent.json` and
`saved_session.json` with a master key. The key is in the credential store of the operating
system or, when there is none, in `secret.key`.

| Cause | What to do |
|-------|------------|
| **Remember passwords** is off | Turn it on in **Settings → Remote**. Turning it off deleted the stored passwords |
| The credential store is locked or not available, for example in an SSH session | Unlock it, or start GoFLE in the desktop session. The passwords stay in the files |
| The store no longer has the key: the system was reinstalled or the files were copied to another computer | The stored passwords cannot be decrypted. Delete `secret.keyring`, start GoFLE and enter the passwords again |
| `secret.key` was deleted | The stored passwords cannot be decrypted. Enter them again |

> Do not delete `secret.keyring` or `secret.key` while the stored passwords are still needed.

---

## Recent Files Missing

1. Check **Settings → Session → Recent list size**. The default is 20.
2. Check that `recent.json` is valid JSON, as above.

---

## Search Presets Lost

Presets are in `search_presets.json`. To move them to another computer, use the CLI:

```bash
gofle_cli presets export my-presets.json
gofle_cli presets import my-presets.json
```

---

## Reset All Settings

Rename the config directory. GoFLE creates a new one at the next start.

```bash
mv ~/.config/gofle ~/gofle-old
```

This also resets the trusted servers, the recent list and the stored passwords. You can copy
`search_presets.json` and `known_hosts` back. `recent.json` keeps its passwords only together
with the same master key.

---

## Related Information

- [Session Restore](../user-guide/session-restore.md)
- [Config Files](../configuration/config-files.md)
- [Security Notes](../../../SECURITY.md)
