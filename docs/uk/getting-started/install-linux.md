# Встановлення в Linux

> **Тип сторінки**: Інструкція — встановити GoFLE для всієї системи або для одного користувача.
> **Для кого**: Користувачі Linux
> **Що потрібно**: Готовий файл програми зі [збірки в Docker](install-docker.md) або [локальної збірки](install-local.md)
> **Перевірено**: 2026-10-29 — на Ubuntu 22.04, Fedora 39

## Призначення

Встановити програму, іконку та ярлик, щоб GoFLE з'явився в меню застосунків і міг бути
програмою за замовчуванням для файлів `.log` і `.txt`.

---

## Вимоги

- Файл `gofle` у `dist/`, у корені репозиторію або поруч зі скриптом
- Графічне середовище (GNOME, KDE, XFCE чи інше)
- `sudo` для встановлення на всю систему (необов'язково)

---

## Порядок дій

### Для всієї системи (потрібен sudo)

```bash
sudo ./scripts/install.sh --system
```

Куди встановлюється:
- Програма: `/usr/local/bin/gofle`
- Іконка: `/usr/share/icons/hicolor/512x512/apps/gofle.png`
- Ярлик: `/usr/share/applications/gofle.desktop`

### Для одного користувача (без sudo)

```bash
./scripts/install.sh --user
```

Куди встановлюється:
- Програма: `~/.local/bin/gofle`
- Іконка: `~/.local/share/icons/hicolor/512x512/apps/gofle.png`
- Ярлик: `~/.local/share/applications/gofle.desktop`

Щоб встановити й `gofle_cli`, додайте до будь-якої з команд `--install-cli`.

**Примітка**: `~/.local/bin` має бути у вашому `PATH`.

---

## Очікуваний результат

- GoFLE є в меню застосунків
- Файли `.log` і `.txt` можна відкривати в GoFLE через «Відкрити за допомогою»
- Команда `gofle` працює в терміналі (якщо каталог встановлення є в `PATH`)

---

## Перевірка

```bash
# Перевірити, що програма є в PATH
which gofle

# Перевірити ярлик
ls ~/.local/share/applications/gofle.desktop  # або /usr/share/applications/

# Запустити з меню або термінала
gofle
```

---

## Усунення проблем

| Симптом | Причина | Рішення |
|---------|-------|------------|
| `gofle: command not found` | Каталогу встановлення немає в `PATH` | Додайте `~/.local/bin` до `PATH` у `~/.bashrc` або `~/.zshrc` |
| У меню немає іконки | Застарів кеш іконок | Виконайте `gtk-update-icon-cache -f ~/.local/share/icons/hicolor` |
| У меню немає ярлика | Застаріла база ярликів | Виконайте `update-desktop-database ~/.local/share/applications` |
| «No such file» для файлу програми | Файлу немає в очікуваному місці | Спершу виконайте `./build.sh` (створює `dist/gofle`) |

---

## Видалення

```bash
# Для всієї системи
sudo ./scripts/uninstall.sh --system

# Для одного користувача
./scripts/uninstall.sh --user
```

---

## Пов'язані сторінки

- [Збірка в Docker](install-docker.md)
- [Локальна збірка](install-local.md)
- [Перший запуск](first-run.md)
- [Директорія конфігурації](../configuration/config-files.md)
