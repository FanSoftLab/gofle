# Таблиця налаштувань

> **Тип сторінки**: Довідка — усі налаштування в одній таблиці.
> **Для кого**: Досвідчені користувачі, адміністратори
> **Перевірено**: 2026-12-22 — за `pkg/config/config.go` і вікном налаштувань

## Призначення

Перелік усіх налаштувань із ключами, типами та значеннями за замовчуванням.

---

## Усі налаштування

Усі налаштування лежать у `settings.json`. Якщо ключа немає, береться значення за
замовчуванням. Перезапуск не потрібен, якщо не вказано інше.

| Налаштування | Ключ JSON | Тип | За замовчуванням | Можливі значення |
|---------|----------|------|---------|--------------|
| **Вигляд** | | | | |
| Тема | `theme` | string | `system` | `system`, `dark`, `light` |
| Мова інтерфейсу | `language` | string | `system` | `system`, `uk`, `en` |
| Шрифт логу | `log_font_family` | string | `monospace` | Список шрифтів CSS, наприклад `'JetBrains Mono', monospace` |
| Розмір шрифту | `log_font_size` | int | `13` | `11`–`22`; інші значення замінюються на `13` |
| Щільність рядків | `line_density` | string | `normal` | `compact`, `normal`, `comfortable` |
| Перенос довгих рядків | `word_wrap` | bool | `false` | `true`, `false` |
| Номери рядків | `show_line_numbers` | bool | `true` | `true`, `false` |
| **Перегляд** | | | | |
| Режим перегляду | `view_mode` | string | `split` | `split`, `results`, `normal` |
| Слідкувати | `default_follow` | bool | `true` | `true`, `false` |
| Враховувати регістр | `default_search_case` | bool | `false` | `true`, `false` |
| Регулярний вираз | `default_search_regex` | bool | `false` | `true`, `false` |
| Інвертувати збіг | `default_search_invert` | bool | `false` | `true`, `false` |
| Панель результатів | `search_orientation` | string | `horizontal` | `horizontal`, `vertical` |
| Розташування панелі | `search_side` | string | `bottom` | `bottom`, `top`, `left`, `right` |
| **Пошук** | | | | |
| Логіка другого поля | `default_search_combine` | string | `or` | `or`, `and` |
| Контекст: рядків до | `ctx_before` | int | `0` | `0`–`50` |
| Контекст: рядків після | `ctx_after` | int | `0` | `0`–`50` |
| Режим «Поруч» | `nearby_mode` | string | `either` | `either`, `before`, `after` |
| Вікно «Поруч» | `nearby_window` | int | `10` | від `1`; пошук використовує щонайбільше `200` |
| Виключення як регулярний вираз | `exclude_regex_default` | bool | `false` | `true`, `false` |
| Лише рядки з часовою міткою | `time_require_stamp` | bool | `false` | `true`, `false` |
| Топ: макс. унікальних рядків | `top_limit` | int | `100` | `10`–`1000` |
| Підсвітка: основний запит | `hl_primary` | bool | `true` | `true`, `false` |
| Підсвітка: AND/OR | `hl_secondary` | bool | `true` | `true`, `false` |
| Підсвітка: «Поруч» | `hl_nearby` | bool | `true` | `true`, `false` |
| Підсвітка: виключення | `hl_exclude` | bool | `false` | `true`, `false` |
| **Сесія** | | | | |
| Пам'ятати відкриті вкладки | `save_tabs_exit` | bool | `true` | `true`, `false` (видаляє збережену сесію) |
| Поведінка при запуску | `startup_behavior` | string | `session` | `session`, `empty`, `open_dialog` |
| Підтверджувати закриття SSH/FTP-вкладок | `confirm_close_tab` | bool | `true` | `true`, `false` |
| Розмір списку «Останні» | `max_recent_files` | int | `20` | `1`–`200` |
| Розмір історії пошуку | `max_history_size` | int | `100` | `1`–`1000` |
| **Віддалений доступ** | | | | |
| Таймаут з'єднання | `ssh_connect_timeout_sec` | int | `10` | `3`–`120` секунд |
| Таймаут простою завантаження | `remote_stall_timeout_sec` | int | `60` | `10`–`600` секунд |
| Приймати ключ хоста автоматично | `auto_accept_host_key` | bool | `false` | `true`, `false` |
| Запам'ятовувати паролі | `remember_passwords` | bool | `true` | `true`, `false` (видаляє збережені паролі) |
| Ліміт невдалих спроб | `conn_max_attempts` | int | `20` | `1`–`100` |
| Вікно підрахунку | `conn_attempt_window_min` | int | `5` | `1`–`120` хвилин |
| Блокування | `conn_lockout_min` | int | `1` | `1`–`120` хвилин |
| **CLI** | | | | |
| Захоплення миші | `cli_mouse` | bool | `true` | `true`, `false`; клавіша `M` у переглядачі |
| **Немає у вікні налаштувань** | | | | |
| Порт SSH за замовчуванням | `default_ssh_port` | int | `22` | |
| Порт FTP за замовчуванням | `default_ftp_port` | int | `21` | |
| Розмір вікна | `window_width`, `window_height` | int | `1280`, `800` | Зберігається під час виходу |
| Вікно розгорнуте | `window_maximized` | bool | `true` | Зберігається під час виходу |
| Розмір панелі результатів | `search_pane_height`, `search_pane_width` | int | `0` (половина) | Відсоток вікна, `1`–`99`; зберігається після зміни розміру панелі |

Головний ключ для збережених паролів не є налаштуванням. Див.
[Шифрування](config-files.md#шифрування).

---

## Вбудовані пресети пошуку

Їх немає: пресети створює користувач.

---

## Змінні середовища

| Змінна | Опис |
|----------|-------------|
| `GOFLE_KEYRING=off` | Зберігати головний ключ у `secret.key`, а не у сховищі облікових даних ОС |

Самі налаштування через змінні середовища не задаються.

---

## Пов'язані сторінки

- [Вікно налаштувань](settings-ui.md)
- [Файли конфігурації](config-files.md)
- [Нотатки про безпеку](../../../SECURITY.md#security-related-configuration)
