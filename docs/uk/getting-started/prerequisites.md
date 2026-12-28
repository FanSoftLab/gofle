# Вимоги

> **Тип сторінки**: Довідка — системні вимоги для збірки та запуску GoFLE.
> **Для кого**: Усі, хто запускає або збирає GoFLE
> **Перевірено**: 2026-10-29 — за скриптами збірки та документацією Wails

## Призначення

Перелік того, що потрібно для збірки та запуску GoFLE на кожній платформі.

---

## Усі платформи

| Вимога | Версія | Примітка |
|-------------|---------|-------|
| Go | 1.27+ | Для збірки бекенду |
| Node.js | 18+ | Для збірки фронтенду |
| npm | 9+ | Входить до складу Node.js |
| Wails CLI v2 | остання | `go install github.com/wailsapp/wails/v2/cmd/wails@latest` |
| Git | будь-яка | Для клонування репозиторію |

---

## Linux (збірка без Docker)

### Системні бібліотеки

Для вебкомпонента WebKitGTK потрібні такі пакети розробки:

**Debian / Ubuntu**

```bash
sudo apt-get update
sudo apt-get install -y build-essential pkg-config \
    libgtk-3-dev libwebkit2gtk-4.1-dev
```

**Fedora**

```bash
sudo dnf install gtk3-devel webkit2gtk4.1-devel gcc pkgconf-pkg-config
```

**Arch Linux**

```bash
sudo pacman -S gtk3 webkit2gtk-4.1 base-devel pkgconf
```

### CGO

CGO має бути ввімкнено (у Linux так за замовчуванням). Скрипт `build.sh` робить це сам.

---

## macOS

| Вимога | Команда |
|-------------|---------|
| Xcode Command Line Tools | `xcode-select --install` |

Інші системні бібліотеки не потрібні. Вебкомпонент надає macOS.

---

## Windows

| Вимога | Де взяти |
|-------------|--------|
| Компілятор C (MSVC або MinGW) | [Visual Studio Build Tools](https://visualstudio.microsoft.com/downloads/#build-tools-for-visual-studio-2022) або [MinGW-w64](https://www.mingw-w64.org/) |
| WebView2 Runtime | [Microsoft Edge WebView2](https://developer.microsoft.com/en-us/microsoft-edge/webview2/) |

Wails v2 використовує у Windows компонент WebView2. Windows 11 уже має його; у Windows 10 його
встановлюють окремо.

---

## Збірка в Docker (усі платформи)

Скрипт `./build.sh` використовує образ Docker, у якому вже є всі залежності.

| Вимога | Версія |
|-------------|---------|
| Docker | 20.10+ |
| Docker BuildKit | увімкнено |

Go, Node.js і системні бібліотеки на вашому комп'ютері для цього не потрібні.

---

## Перевірка

Перевірте своє середовище такими командами:

```bash
go version        # Має бути 1.27+
node --version    # Має бути v18+
npm --version     # Має бути 9+
wails version     # Має бути v2.x
docker --version  # Для збірки в Docker
```

---

## Пов'язані сторінки

- [Збірка в Docker](install-docker.md)
- [Локальна збірка](install-local.md)
- [Встановлення в Linux](install-linux.md)
- [Перший запуск](first-run.md)
