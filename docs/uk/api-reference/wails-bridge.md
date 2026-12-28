# Міст Wails

> **Тип сторінки**: Довідка — методи Go, доступні фронтенду через Wails v2.
> **Для кого**: Розробники фронтенду, контриб'ютори
> **Перевірено**: 2026-12-22 — за експортованими методами `App` (`app*.go`, `exports.go`)

## Призначення

Опис методів `App`, які фронтенд викликає через `window.go.main.App.*`, і подій, які надсилає
бекенд.

Кожен метод повертає Promise. Помилка `error` у Go відхиляє його. Нижче наведено сигнатури Go;
`int64` у TypeScript — це `number`. Після зміни методу виконайте `wails generate module`, щоб
оновити `frontend/src/wailsjs/`.

---

## Локальні файли та вкладки

| Метод | Опис |
|--------|-------------|
| `OpenFile(filePath string) (*FileStatsResponse, error)` | Відкрити локальний лог. Якщо файл уже відкрито, повертає наявну вкладку |
| `OpenFiles(paths []string) ([]*FileStatsResponse, error)` | Відкрити кілька логів. Файл із помилкою пропускається, про нього повідомляє подія `file_error` |
| `OpenFileDialog() (*FileStatsResponse, error)` | Системний вибір одного файлу |
| `OpenMultipleFilesDialog() ([]*FileStatsResponse, error)` | Системний вибір кількох файлів |
| `CloseTab(tabID string) (bool, error)` | Закрити вкладку й видалити її тимчасові файли. `false`, якщо такої вкладки немає |
| `SetActiveTab(tabID string) (bool, error)` | Позначити вкладку активною. `false`, якщо такої вкладки немає |
| `RenameTab(tabID, newName string) (bool, error)` | Змінити назву вкладки. Файл не перейменовується |
| `SetAutoScroll(tabID string, enabled bool)` | Увімкнути або вимкнути слідкування для вкладки |

Порядок вкладок і групи зберігає фронтенд і записує їх через `SaveSession`.

### `FileStatsResponse`

```typescript
interface FileStatsResponse {
  tab_id: string;
  file_path: string;      // локальний шлях або URL віддаленого логу для показу
  file_name: string;
  file_size: number;
  total_lines: number;
  matched_lines: number;
  is_ssh: boolean;        // true для вкладок SSH і FTP
  is_ftp: boolean;        // true для вкладок FTP і FTPS
  ssh?: SSHConfigSummary; // лише віддалені вкладки, без паролів
}
```

---

## Вміст логу

| Метод | Опис |
|--------|-------------|
| `GetLogLines(tabID string, start, count int64) ([]LogLineResponse, error)` | Рядки логу `[start, start+count)` |
| `GetFilteredLines(tabID string, start, count int64) ([]LogLineResponse, error)` | Такий самий діапазон результатів пошуку |
| `GetLevelStats(tabID string) (map[string]int64, error)` | Лічильники `E` (ERROR, FATAL, PANIC) і `W` (WARN) |

`start` рахується з 0. Для невідомої вкладки або діапазону за кінцем файлу повертається
порожній список.

```typescript
interface LogLineResponse {
  index: number;     // номер рядка в лозі, з 0
  content: string;
  is_match: boolean; // false для рядка контексту біля збігу
}
```

---

## Пошук

### `SearchLines`

```go
SearchLines(tabID, query string, isRegex, caseSensitive, invertMatch bool, secondaryQuery string) (int64, error)
```

Шукає у вкладці без розширених фільтрів і повертає кількість рядків у результатах.
`secondaryQuery` має збігатися в тому ж рядку (AND). Порожні запити очищують результати.
Самі рядки читайте через `GetFilteredLines`.

### `SearchLinesAdvanced`

```go
SearchLinesAdvanced(tabID, query string, isRegex, caseSensitive, invertMatch bool, secondaryQuery string, filterJSON string) (int64, error)
```

Такий самий пошук із фільтрами. `filterJSON` — об'єкт JSON, усі ключі необов'язкові:

| Ключ | Тип | Опис |
|-----|------|-------------|
| `secondary_mode` | string | `and` (за замовчуванням) або `or` |
| `exclude_patterns` | string[] | Відкинути рядки, де є будь-який із цих патернів |
| `exclude_is_regex` | bool | Вважати патерни виключення регулярними виразами |
| `nearby_query` | string | Патерн, який має бути поруч зі збігом |
| `nearby_mode` | string | `either` (за замовчуванням), `before`, `after` |
| `nearby_window` | int | Відстань у рядках, за замовчуванням 10, щонайбільше 200 |
| `levels` | string[] | `ERROR`, `WARN`, `INFO`, `DEBUG`, `OTHER` |
| `line_start`, `line_end` | int | Діапазон `[line_start, line_end)`, нумерація з 0. `line_end` 0 означає кінець файлу |
| `time_from`, `time_to` | string | Межі включно: RFC 3339 або `2006-01-02 15:04:05` |
| `time_require_stamp` | bool | Відкинути рядки без розпізнаної часової мітки |
| `context_before`, `context_after` | int | Рядки контексту навколо збігу, щонайбільше 50 |

Якщо задано контекст, повернута кількість враховує і його рядки.

```typescript
const rows = await window.go.main.App.SearchLinesAdvanced(
  tabId, 'timeout', false, false, false, '',
  JSON.stringify({ levels: ['ERROR'], exclude_patterns: ['healthcheck'] }),
);
```

Новий пошук у тій самій вкладці скасовує попередній. Нові рядки логу під час слідкування
проходять через той самий запит і фільтри. Регулярний вираз може мати щонайбільше 256
символів.

### `HighlightRegex`

```go
HighlightRegex(pattern string, lines []string) ([][]int, error)
```

Повертає збіги в кожному рядку плоским списком початкових і кінцевих позицій в одиницях
UTF-16, щоб позначити їх у лозі. Регістр не враховується.

### `ValidateRegex`

```go
ValidateRegex(pattern string) (RegexValidationResult, error)
```

Повертає `{ is_valid: boolean, error_message: string }`. Синтаксис — Go RE2.

---

## Експорт

| Метод | Опис |
|--------|-------------|
| `SaveSearchResults(tabID string) (string, error)` | Зберегти результати пошуку; кожен рядок має номер, нумерація з 1 |
| `SaveFullLogAs(tabID string) (string, error)` | Зберегти весь лог |

Обидва методи показують системний діалог збереження й повертають шлях до файлу або порожній
рядок, якщо користувач скасував дію. Записати файл поверх відкритого логу вони відмовляються.

---

## Віддалені логи

| Метод | Опис |
|--------|-------------|
| `OpenRemoteFile(cfg remote.Config) (*FileStatsResponse, error)` | Відкрити лог через SSH або FTP, залежно від `cfg.protocol` |
| `ListRemoteFiles(cfg remote.Config, path string) ([]remote.DirEntry, error)` | Показати каталог сервера. Порожній шлях або `~` — домашній каталог |
| `AckFTPCert(host string) error` | Довіряти сертифікату FTPS, про який повідомлено для цього хоста |
| `AckSSHHost(host string) error` | Довіряти ключу SSH, про який повідомлено для цього хоста |
| `AcceptSSHHost(host string) (*FileStatsResponse, error)` | Довіряти ключу SSH і повторити відкриття |
| `OpenSSHFile(sshCfg SSHConfig) (*FileStatsResponse, error)` | Варіант `OpenRemoteFile` лише для SSH |
| `ListSSHFiles(sshCfg SSHConfig, path string) ([]ssh.DirEntry, error)` | Варіант `ListRemoteFiles` лише для SSH |

```typescript
interface RemoteConfig {
  protocol: string;         // "ssh" | "ftp"
  host: string;
  port: number;
  username: string;
  auth_type: string;        // "password" | "key" (key: лише SSH)
  password?: string;
  key_path?: string;
  key_passphrase?: string;
  remote_file_path: string;
  tls_mode?: string;        // FTP: "" або "explicit", "implicit", "none"
}

interface DirEntry {
  name: string;
  path: string;
  kind: string;             // "dir" | "file" | "symlink"
  size: number;
  mod_time: number;         // секунди Unix
}
```

**Довіра.** Якщо ключ хоста або сертифікат невідомий, відкриття чи перегляд каталогу
завершується помилкою. Покажіть відбиток із помилки, після згоди користувача викличте
`AckSSHHost` або `AckFTPCert` і повторіть виклик. Змінений ключ або сертифікат завжди
відхиляється.

**Паролі.** Бекенд ніколи не повертає збережені паролі. Замість них у відомостях про
підключення є `has_password` і `has_key_passphrase`, а збережені значення бекенд підставляє
сам під час підключення.

---

## Сесія та останні файли

| Метод | Опис |
|--------|-------------|
| `SaveSession(s config.SavedSession) error` | Зберегти вкладки, групи, порядок і активну вкладку |
| `GetSavedSession() (config.SavedSession, error)` | Прочитати збережену сесію, без паролів |
| `ClearSavedSession() error` | Видалити збережену сесію |
| `RestoreTab(item config.SavedTabItem) (*FileStatsResponse, error)` | Знову відкрити збережену вкладку під її попереднім id |
| `GetRecentFiles() ([]config.RecentFileItem, error)` | Нещодавні локальні, SSH- і FTP-логи, без паролів |
| `RemoveRecentFile(path string) (bool, error)` | Видалити один запис |
| `ClearRecentFiles() (bool, error)` | Видалити всі записи |

Поля описано на сторінці [Файли конфігурації](../configuration/config-files.md).

---

## Пресети пошуку

| Метод | Опис |
|--------|-------------|
| `GetSearchPresets() ([]config.SearchPreset, error)` | Усі пресети, спільні з CLI |
| `SaveSearchPreset(p config.SearchPreset) error` | Додати пресет або замінити пресет із такою самою назвою |
| `RemoveSearchPreset(name string) error` | Видалити пресет |
| `MigrateSearchPresets(raw string) error` | Додати пресети старіших версій із `localStorage`; наявні не замінюються |

---

## Історія введення

| Метод | Опис |
|--------|-------------|
| `GetInputHistory(namespace string) ([]string, error)` | Записи, найновіші на початку |
| `AddInputHistory(namespace, value string) error` | Додати запис; повторний переходить на початок |
| `RemoveInputHistoryItem(namespace, value string) error` | Видалити один запис |
| `ClearInputHistory(namespace string) error` | Видалити всі записи |
| `SetMaxHistorySize(size int) error` | Задати ліміт для кожного простору імен |

Поле пошуку використовує простір імен `search`.

---

## Налаштування та розташування панелей

| Метод | Опис |
|--------|-------------|
| `GetSettings() (map[string]any, error)` | Усі налаштування, а також `startup_args` (файли з командного рядка) |
| `SaveAppSettings(settings map[string]any) error` | Зберегти передані налаштування; для відсутніх ключів значення не змінюється |
| `SaveSettings(theme, language string, saveTabs bool) error` | Зберегти лише ці три |
| `SaveLogFontSize(px int) error` | Зберегти розмір шрифту логу, у межах 11–22 |
| `GetSearchPaneHeight() (int, error)`, `SaveSearchPaneHeight(height int) error` | Розмір панелі результатів у відсотках, горизонтальне розташування |
| `GetSearchPaneWidth() (int, error)`, `SaveSearchPaneWidth(width int) error` | Розмір панелі результатів у відсотках, вертикальне розташування |
| `GetSearchPaneLayout() (map[string]string, error)` | `orientation` і `side` панелі результатів |
| `SaveSearchPaneLayout(orientation, side string) error` | Зберегти їх |

Ключі та значення за замовчуванням наведено в
[Таблиці налаштувань](../configuration/settings-reference.md).

---

## Застосунок

| Метод | Опис |
|--------|-------------|
| `GetVersion() string` | Версія застосунку |
| `GetWindowGeometry() (int, int, bool)` | Використовує `main.go` під час запуску |
| `Startup`, `Shutdown`, `SaveCurrentWindowGeometry` | Обробники життєвого циклу Wails; не викликайте їх із фронтенду |

---

## Події

Бекенд надсилає такі події. Підписатися можна через
`window.runtime.EventsOn(name, callback)`.

| Подія | Дані | Коли |
|-------|---------|------|
| `file_updated` | `{tab_id, total_lines, file_size, added_lines, match_count}` | Лог під час слідкування виріс або пройшов ротацію чи пошук у ньому наздогнав нові рядки |
| `file_error` | `{path, error}` або `{tab_id, error}` | Один із кількох файлів не відкрився або вкладку більше не вдається прочитати |
| `file_truncated` | `{path, limit_gb}` | Стиснений лог обрізано на межі розпакування |
| `search_progress` | `{tabId, gen, count, done}` | Кількість збігів на цей момент, щонайбільше десять разів на секунду |
| `ssh:progress` | `{stage, done, total, host}` | Відкриття логу через SSH або FTP. `total` дорівнює -1, якщо розмір невідомий |
| `app:open-files` | `{paths, files}` | Другий запуск GoFLE передав свої файли цьому вікну |
| `app:before-close` | немає | Вікно закривається; час зберегти сесію |

## Пов'язані сторінки

- [Пакети Go](go-packages.md)
- [Модулі фронтенду](frontend-modules.md)
