# UI Issues Troubleshooting

> **Content type**: Troubleshooting — window, display and input problems.
> **Audience**: Users of the desktop app
> **Verified**: 2026-12-28 — matches source code

## Purpose

Solve problems with the window, the display and the keyboard.

---

## Shortcuts Not Working

- `F`, `R`, `/`, `n`, `p` and other single keys do not work while the cursor is in a text
  field or a dialog is open. Press `Esc` or click the log.
- The window manager can take a shortcut such as `Ctrl+Tab` for itself. Check the system
  shortcuts, or use the toolbar.
- The keyboard layout does not matter: shortcuts also work with a Cyrillic layout.

---

## Theme Not Applying

The theme changes at once, without a restart. With **System**, the app follows the theme of
the operating system. If the system does not report it, choose **Dark** or **Light** in
**Settings → Appearance**.

---

## Window Geometry Not Saved

GoFLE saves the size of the window and the maximized state when it closes. They are not
saved if the process was killed or the config directory is read-only:

```bash
ls -ld ~/.config/gofle
```

---

## Panes Not Resizing

- The splitter exists only when both panes are visible. Press `R` to leave "Results only",
  or choose **Settings → Viewer → View mode → Log and results**.
- In a small window (up to 800 px wide, or 560 px high with panes one above the other), the
  results open as a panel over the log. Open and close it with `R`.

---

## Drag-and-Drop Not Working

Some file managers do not pass files to other programs in a Wayland session. Use `Ctrl+O`,
or start GoFLE with the file: `gofle /var/log/syslog`.

---

## High DPI Issues

- Change the size of the log text in **Settings → Appearance → Font size**.
- On Linux, GTK scales the window by whole numbers. Try `GDK_SCALE=2 gofle` on a
  high-density display.

---

## Window Is Blank or Closes

The interface runs in the web view of the operating system. Install or update it:

| Platform | Component |
|----------|-----------|
| Debian, Ubuntu | `sudo apt install libwebkit2gtk-4.1-0` |
| Fedora | `sudo dnf install webkit2gtk4.1` |
| Windows | [WebView2 runtime](https://developer.microsoft.com/microsoft-edge/webview2/) |

If this does not help, start `gofle` from a terminal and look at the messages there and in
[`gofle.log`](index.md#log-locations).

---

## Related Information

- [Settings UI](../configuration/settings-ui.md)
- [Keyboard Shortcuts](../user-guide/keyboard-shortcuts.md)
- [Performance](performance.md)
