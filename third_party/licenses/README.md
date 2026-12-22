# Hand-kept license texts

License texts of the parts of GoFLE that do not come from a Go module with a
license file. `scripts/collect-licenses.sh` joins them with the texts of the Go
modules in `frontend/src/assets/third-party-licenses.txt`, which the desktop app
shows in **Help → Licenses**.

| File | Content |
|------|---------|
| `assets/fonts/` | SIL Open Font License 1.1 texts of the fonts in `frontend/src/assets/fonts/`, with each font's copyright notice |
| `assets/icons/` | Feather Icons (MIT) and Font Awesome Free (license summary; the icon is CC BY 4.0) |
| `assets/linux-system-libraries.txt` | Notice and LGPL 2.1 text for the libraries that the Linux desktop app takes from the system (GTK, WebKitGTK and others) |
| `assets/go-localereader.txt` | License of a Go module that states it only in its README |

## Font Awesome attribution

The warning icon next to **Settings → Auto-accept host key** is the
"triangle-exclamation" icon from Font Awesome Free 6 by Fonticons, Inc.
(https://fontawesome.com), licensed under CC BY 4.0
(https://creativecommons.org/licenses/by/4.0/). It is used unchanged, inlined
as SVG.
