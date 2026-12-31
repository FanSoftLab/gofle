# Пакети Go

> **Тип сторінки**: Довідка — публічні API Go у `pkg/`.
> **Для кого**: Розробники на Go, контриб'ютори
> **Перевірено**: 2026-12-22 — за `go doc ./pkg/...`

## Призначення

Опис основних типів і функцій пакетів бекенду. Повні коментарі показує
`go doc -all ./pkg/<name>`.

Модуль зі шляхом `GoFLE` не можна завантажити через проксі Go, тому імпортувати ці пакети можна
лише всередині цього репозиторію.

---

## pkg/indexer

Використовує лише стандартну бібліотеку.

### `FileIndexer`

Довільний доступ до рядків логу без завантаження його в пам'ять. Усі номери рядків рахуються
з 0.

```go
func NewFileIndexer(filePath string) (*FileIndexer, error) // відкриває та індексує файл
func (fi *FileIndexer) Close() error
func (fi *FileIndexer) UpdateIndex() (int, error)          // кількість нових рядків

func (fi *FileIndexer) FilePath() string
func (fi *FileIndexer) FileSize() int64
func (fi *FileIndexer) TotalLines() int64
func (fi *FileIndexer) Generation() uint64
func (fi *FileIndexer) TakeRebuiltFlag() bool
func (fi *FileIndexer) GetLevelCounts() []LevelCount

func (fi *FileIndexer) GetLine(lineIndex int64) (string, error)
func (fi *FileIndexer) GetLineBytes(lineIndex int64) ([]byte, error)
func (fi *FileIndexer) GetLineInto(lineIndex int64, b *strings.Builder) error
func (fi *FileIndexer) GetLines(start, count int64) ([]LineItem, error)
func (fi *FileIndexer) GetLinesBytes(start, count int64) ([][]byte, error)
func (fi *FileIndexer) ScanLines(start, count int64, fn func(idx int64, line []byte) bool) error
func (fi *FileIndexer) ScanLinesRetry(start, count int64, fn func(idx int64, line []byte) bool) error

func (fi *FileIndexer) Truncated() bool
func (fi *FileIndexer) SetTruncated(truncated bool)
```

**Поведінка**:

- Тримає таблицю зміщень рядків, приблизно 2,2 байта на рядок. Самі рядки читає з диска за потреби.
- Відкриває лише звичайні файли; інакше повертає `ErrNotRegularFile`.
- `UpdateIndex` читає лише нові байти. Якщо файл став меншим або його ім'я тепер належить
  іншому непорожньому файлу, індекс будується заново, а `Generation()` збільшується.
- Останній рядок без переведення рядка теж враховується. Коли файл росте, `UpdateIndex`
  читає цей рядок знову. `Extent().Complete` — кількість рядків, які вже не зміняться.
- `ScanLines` — швидкий спосіб прочитати багато рядків. Зріз, переданий у `fn`, дійсний лише
  під час виклику. Якщо під час читання індекс побудовано заново, повертається `ErrIndexRebuilt`.
- `GetLine` за межами файлу повертає `ErrLineOutOfRange`.
- Можна безпечно використовувати з кількох горутин.

### Стиснені логи та експорт

```go
const MaxDecompressedSize = 10 << 30 // 10 ГБ

func EnsureDecompressed(path string) (indexedPath string, truncated bool, cleanup func(), err error)
func CreateExportFile(path string, sources ...string) (*os.File, error)
```

- `EnsureDecompressed` розпаковує `.gz`, `.tgz` і `.tar.gz` у тимчасовий файл. Інші шляхи
  повертаються без змін. `truncated` дорівнює true, якщо лог довший за `MaxDecompressedSize`.
  Коли файл більше не потрібен, викличте `cleanup`.
- `CreateExportFile` повертає `ErrExportOverSource`, якщо `path` збігається з одним із `sources`.

---

## pkg/search

### `SearchEngine`

Паралельно шукає в рядках `FileIndexer`. Результат — відсортовані номери рядків, нумерація з 0.

```go
func NewSearchEngine(idx *indexer.FileIndexer) *SearchEngine

func (se *SearchEngine) Search(opts SearchOptions) ([]int64, error)
func (se *SearchEngine) SearchWithContext(ctx context.Context, opts SearchOptions) ([]int64, error)
func (se *SearchEngine) SearchWithProgress(ctx context.Context, opts SearchOptions, onProgress func(int64)) ([]int64, error)
func (se *SearchEngine) SearchRange(ctx context.Context, opts SearchOptions, start, end int64) ([]int64, error)
func (se *SearchEngine) SearchRangeWithProgress(ctx context.Context, opts SearchOptions, start, end int64, onProgress func(int64)) ([]int64, error)
func (se *SearchEngine) SearchWithLevelCounts(ctx context.Context, opts SearchOptions) (SearchResult, error)

func (se *SearchEngine) FilterLines(ctx context.Context, opts SearchOptions, lines []int64) ([]int64, error)
func (se *SearchEngine) ApplyAdvancedFilters(ctx context.Context, opts SearchOptions, lines []int64) ([]int64, error)

func ExpandMatchesWithContext(matches []int64, before, after int, totalLines int64) []int64
```

- `FilterLines` залишає рядки, що відповідають `SecondaryQuery`.
- `ApplyAdvancedFilters` застосовує фільтри виключення, рівнів, часу та «Поруч».
- `ExpandMatchesWithContext` додає сусідні рядки для кожного збігу.

### `SearchOptions`

```go
type SearchOptions struct {
    Query          string
    SecondaryQuery string
    SecondaryMode  string // "and" (за замовчуванням) | "or"
    IsRegex        bool   // синтаксис Go RE2, діє для обох запитів
    CaseSensitive  bool
    InvertMatch    bool

    ExcludePatterns []string
    ExcludeIsRegex  bool

    NearbyQuery  string
    NearbyMode   string // "before" | "after" | "either" (за замовчуванням)
    NearbyWindow int    // рядки, щонайбільше 200

    Levels []string // ERROR, WARN, INFO, DEBUG, OTHER

    LineStart, LineEnd int64 // [LineStart, LineEnd); LineEnd 0 = кінець файлу

    TimeFrom, TimeTo string // RFC 3339 або "2006-01-02 15:04:05", включно
    TimeRequireStamp bool   // відкинути рядки без часової мітки

    MatchAll bool // повернути всі рядки діапазону

    ContextBefore, ContextAfter int // щонайбільше 50
}

type SearchResult struct {
    Matches               []int64
    ErrorCount, WarnCount int64
}
```

`Options` — псевдонім `SearchOptions`.

---

## pkg/config

`AppConfig` містить налаштування, нещодавні файли, сесію, історію введення та збережені паролі.
Файли описано на сторінці [Файли конфігурації](../configuration/config-files.md).

```go
func DefaultDir() string // <каталог налаштувань користувача>/gofle
func LoadConfig() (*AppConfig, error)

func (c *AppConfig) Save() error
func (c *AppConfig) SaveDebounced()
func (c *AppConfig) FlushSave() error
```

`Save` записує лише `settings.json` і зберігає налаштування, змінені іншим процесом. Методи для
нещодавніх файлів, сесії та історії записують власні файли.

| Розділ | Методи |
|------|---------|
| Нещодавні файли | `GetRecentFiles`, `AddRecentFile`, `RemoveRecentFile`, `ClearRecentFiles` |
| Сесія | `GetSavedSession`, `SaveSession`, `ClearSavedSession` |
| Історія введення | `GetInputHistory`, `AddInputHistory`, `RemoveInputHistoryItem`, `ClearInputHistory`, `SetMaxHistorySize` |
| Пресети пошуку | `LoadSearchPresets`, `GetSearchPresets`, `AddSearchPreset`, `RemoveSearchPreset`, `ImportGUIPresets`, `MergeGUIPresets` |
| Паролі | `EncryptSecret`, `DecryptSecret`, `ForgetStoredPasswords` |
| Сховища довіри | `KnownHostsPath`, `FTPCertsPath` |

Налаштування — це експортовані поля `AppConfig`. Читаючи або змінюючи їх напряму, тримайте
`Mu`; методи блокують його самі.

`GetRecentFiles` і `GetSavedSession` повертають розшифровані паролі. `App` прибирає їх, перш ніж
надіслати дані у фронтенд.

---

## pkg/remote

Контракт, спільний для `pkg/ssh` і `pkg/ftp`. Ці два пакети ніколи не імпортують один одного.

```go
const (
    ProtocolSSH = "ssh"
    ProtocolFTP = "ftp"
)

type Streamer interface {
    LocalPath() string  // локальна копія, яку читає індексатор
    Downloaded() int64
    RemoteTotal() int64
    KeepTempFile()      // не видаляти копію в Close
    Close() error
}

type Lister interface {
    ListDir(ctx context.Context, path string) ([]DirEntry, error)
    HomeDir(ctx context.Context) (string, error)
    Close() error
}

type DirEntry struct {
    Name    string
    Path    string
    Kind    string // "dir" | "file" | "symlink"
    Size    int64
    ModTime int64  // секунди Unix
}

type Config struct {
    Protocol       string
    Host           string
    Port           int
    Username       string
    AuthType       string // "password" | "key"
    Password       string
    KeyPath        string
    KeyPassphrase  string
    RemoteFilePath string
    TLSMode        string // лише FTP
    KnownHostsPath string // сховище довіри; порожнє = розташування за замовчуванням
    Progress       func(stage string, done, total int64)
    StallTimeout   time.Duration
}

func HostPort(host string, port int) string // "[::1]:22"
func URLHost(host string, port int) string  // те саме; порт 0 пропускається
func BareHost(host string) string           // без дужок IPv6
```

---

## pkg/ssh

```go
func NewStreamer(cfg Config) (*Streamer, error)
func NewStreamerContext(ctx context.Context, cfg Config) (*Streamer, error)
func (s *Streamer) CleanupTempFile() error

func NewLister(cfg Config) (*Lister, error)
func WriteKnownHost(path, line string) error
```

`ssh.Config` має поля `remote.Config` без `Protocol` і `TLSMode`, а також `ConnectTimeout`.

**Поведінка**:

- Перше копіювання: `cat`. Файли понад 100 МБ копіюються паралельними частинами через `dd`; якщо
  якась частина неповна, файл копіюється знову одним потоком.
- Слідкування: сеанс `tail -c +N -f`. Після розриву з'єднання підключається знову з дедалі
  більшою затримкою.
- Keepalive надсилається кожні 30 с. Кожні 30 с також перевіряється розмір файлу на сервері, щоб
  помітити ротацію.
- `Lister` виконує GNU `find -printf`, тому переглядати каталоги на серверах із BusyBox, BSD чи
  macOS не можна. Отримання списку припиняється після 60 с або 64 МБ.
- Невідомий ключ хоста дає `HostKeyUnknownError`: після згоди користувача передайте його `Line` у
  `WriteKnownHost`. Змінений ключ дає `HostKeyMismatchError`.

---

## pkg/ftp

```go
func NewStreamer(ctx context.Context, cfg Config) (*Streamer, error)
func NewLister(cfg Config) (*Lister, error)
func WriteCertTrust(path, line string) error
```

`ftp.Config` має поля `ssh.Config` і ще `TLSMode`: порожнє значення або `explicit`, `implicit` чи
`none` (без шифрування). Підтримується лише вхід за паролем.

**Поведінка**:

- Перше копіювання: `RETR`. Файли понад 100 МБ копіюються кількома з'єднаннями, з тим самим
  запасним варіантом, що й для SSH.
- Слідкування: кожні 30 с перевіряє розмір і завантажує нові байти через `REST` і `RETR`. Після
  помилки підключається знову.
- Привітання сервера, встановлення TLS і вхід разом тривають щонайбільше 30 с; скасування `ctx`
  перериває їх. Отримання списку припиняється після 60 с.
- Невідомий сертифікат дає `CertUnknownError`: після згоди користувача передайте його `Line` у
  `WriteCertTrust`. Змінений сертифікат дає `CertMismatchError`.

---

## pkg/logging

```go
func Setup(dir string) func()
```

Задає логер `slog` за замовчуванням: текст, рівень INFO, у stderr і в `gofle.log` у каталозі
`dir`. Після 5 МБ файл стає `gofle.log.1`. Якщо `dir` порожній, записує лише в stderr. Повернута
функція закриває файл.

---

## pkg/version

```go
var (
    Version     = "dev"
    BuildTime   = ""
    BuildCommit = ""
    BuildSource = "local"
)

func Get() Info
func ParseSemVer(v string) (major, minor, patch int, prerelease, build string, ok bool)
func FormatBuildTime() string
```

Змінні задаються під час збірки через `-ldflags` у `build.sh` і `.goreleaser.yaml`.

## Пов'язані сторінки

- [Міст Wails](wails-bridge.md)
- [Модулі фронтенду](frontend-modules.md)
- [Вихідний код](https://github.com/FanSoftLab/gofle/tree/main/pkg)
