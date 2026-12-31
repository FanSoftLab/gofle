# Go Packages API Reference

> **Content type**: Reference — public Go APIs in `pkg/`.
> **Audience**: Go developers, contributors
> **Verified**: 2026-12-22 — matches `go doc ./pkg/...`

## Purpose

Document the main types and functions of the backend packages. For the full comments
run `go doc -all ./pkg/<name>`.

The module path `GoFLE` cannot be downloaded through the Go proxy, so these packages
can be imported only inside this repository.

---

## pkg/indexer

Uses only the standard library.

### `FileIndexer`

Random access to the lines of a log without loading it into memory. All line numbers
are 0-based.

```go
func NewFileIndexer(filePath string) (*FileIndexer, error) // opens and indexes the file
func (fi *FileIndexer) Close() error
func (fi *FileIndexer) UpdateIndex() (int, error)          // number of new lines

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

**Behavior**:

- Keeps a table of line offsets, about 2.2 bytes per line. Lines are read from disk on demand.
- Opens regular files only; otherwise returns `ErrNotRegularFile`.
- `UpdateIndex` reads only the new bytes. If the file shrank, or its name now belongs to
  another non-empty file, it rebuilds the index and increases `Generation()`.
- A last line without a line break counts as a line. `UpdateIndex` reads it again when the
  file grows. `Extent().Complete` is the number of lines that can no longer change.
- `ScanLines` is the fast way to read many lines. The slice given to `fn` is valid only
  during the call. If the index is rebuilt during the scan, it returns `ErrIndexRebuilt`.
- `GetLine` past the end returns `ErrLineOutOfRange`.
- Safe for concurrent use.

### Compressed logs and exports

```go
const MaxDecompressedSize = 10 << 30 // 10 GB

func EnsureDecompressed(path string) (indexedPath string, truncated bool, cleanup func(), err error)
func CreateExportFile(path string, sources ...string) (*os.File, error)
```

- `EnsureDecompressed` unpacks `.gz`, `.tgz` and `.tar.gz` to a temporary file. Other
  paths are returned unchanged. `truncated` is true if the log was longer than
  `MaxDecompressedSize`. Call `cleanup` when the file is no longer needed.
- `CreateExportFile` returns `ErrExportOverSource` if `path` is one of `sources`.

---

## pkg/search

### `SearchEngine`

Searches the lines of a `FileIndexer` in parallel. Results are sorted 0-based line numbers.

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

- `FilterLines` keeps the lines that match `SecondaryQuery`.
- `ApplyAdvancedFilters` applies the exclude, level, time and nearby filters.
- `ExpandMatchesWithContext` adds the neighboring lines of each match.

### `SearchOptions`

```go
type SearchOptions struct {
    Query          string
    SecondaryQuery string
    SecondaryMode  string // "and" (default) | "or"
    IsRegex        bool   // Go RE2 syntax, applies to both queries
    CaseSensitive  bool
    InvertMatch    bool

    ExcludePatterns []string
    ExcludeIsRegex  bool

    NearbyQuery  string
    NearbyMode   string // "before" | "after" | "either" (default)
    NearbyWindow int    // lines, at most 200

    Levels []string // ERROR, WARN, INFO, DEBUG, OTHER

    LineStart, LineEnd int64 // [LineStart, LineEnd); LineEnd 0 = end of file

    TimeFrom, TimeTo string // RFC 3339 or "2006-01-02 15:04:05", inclusive
    TimeRequireStamp bool   // drop lines without a timestamp

    MatchAll bool // return every line in the range

    ContextBefore, ContextAfter int // at most 50
}

type SearchResult struct {
    Matches               []int64
    ErrorCount, WarnCount int64
}
```

`Options` is an alias of `SearchOptions`.

---

## pkg/config

`AppConfig` holds the settings, recent files, session, input history and stored
credentials. The files are described in [Config Files](../configuration/config-files.md).

```go
func DefaultDir() string // <user config dir>/gofle
func LoadConfig() (*AppConfig, error)

func (c *AppConfig) Save() error
func (c *AppConfig) SaveDebounced()
func (c *AppConfig) FlushSave() error
```

`Save` writes `settings.json` only, and keeps settings that another process changed.
The methods for recent files, session and history write their own files.

| Area | Methods |
|------|---------|
| Recent files | `GetRecentFiles`, `AddRecentFile`, `RemoveRecentFile`, `ClearRecentFiles` |
| Session | `GetSavedSession`, `SaveSession`, `ClearSavedSession` |
| Input history | `GetInputHistory`, `AddInputHistory`, `RemoveInputHistoryItem`, `ClearInputHistory`, `SetMaxHistorySize` |
| Search presets | `LoadSearchPresets`, `GetSearchPresets`, `AddSearchPreset`, `RemoveSearchPreset`, `ImportGUIPresets`, `MergeGUIPresets` |
| Credentials | `EncryptSecret`, `DecryptSecret`, `ForgetStoredPasswords` |
| Trust stores | `KnownHostsPath`, `FTPCertsPath` |

Settings are exported fields of `AppConfig`. Hold `Mu` when you read or change them
directly; the methods lock it themselves.

`GetRecentFiles` and `GetSavedSession` return decrypted passwords. `App` removes them
before it sends the data to the frontend.

---

## pkg/remote

The contract that `pkg/ssh` and `pkg/ftp` share. Those two packages never import each other.

```go
const (
    ProtocolSSH = "ssh"
    ProtocolFTP = "ftp"
)

type Streamer interface {
    LocalPath() string  // local copy that the indexer reads
    Downloaded() int64
    RemoteTotal() int64
    KeepTempFile()      // do not delete the copy on Close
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
    ModTime int64  // unix seconds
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
    TLSMode        string // FTP only
    KnownHostsPath string // trust store; empty = default location
    Progress       func(stage string, done, total int64)
    StallTimeout   time.Duration
}

func HostPort(host string, port int) string // "[::1]:22"
func URLHost(host string, port int) string  // the same; port 0 is left out
func BareHost(host string) string           // without IPv6 brackets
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

`ssh.Config` has the fields of `remote.Config` without `Protocol` and `TLSMode`, plus
`ConnectTimeout`.

**Behavior**:

- First copy: `cat`. Files over 100 MB are copied in parallel parts with `dd`; if a part
  is incomplete, the file is copied again in one stream.
- Follow: a `tail -c +N -f` session. After a dropped connection it reconnects with a growing delay.
- Keepalive every 30 s. The remote size is checked every 30 s to detect a rotation.
- `Lister` runs GNU `find -printf`, so BusyBox, BSD and macOS servers cannot be browsed.
  A listing stops after 60 s or 64 MB.
- An unknown host key gives `HostKeyUnknownError`: pass its `Line` to `WriteKnownHost`
  after the user agrees. A changed key gives `HostKeyMismatchError`.

---

## pkg/ftp

```go
func NewStreamer(ctx context.Context, cfg Config) (*Streamer, error)
func NewLister(cfg Config) (*Lister, error)
func WriteCertTrust(path, line string) error
```

`ftp.Config` has the fields of `ssh.Config` plus `TLSMode`: empty or `explicit`,
`implicit`, or `none` (unencrypted). Only password login is supported.

**Behavior**:

- First copy: `RETR`. Files over 100 MB are copied over several connections, with the
  same fallback as SSH.
- Follow: checks the size every 30 s and downloads the new bytes with `REST` and `RETR`.
  After an error it reconnects.
- Greeting, TLS handshake and login together take at most 30 s; cancelling `ctx` stops
  them. A listing stops after 60 s.
- An unknown certificate gives `CertUnknownError`: pass its `Line` to `WriteCertTrust`
  after the user agrees. A changed certificate gives `CertMismatchError`.

---

## pkg/logging

```go
func Setup(dir string) func()
```

Sets the default `slog` logger: text, level INFO, to stderr and `gofle.log` in `dir`. At 5 MB the file becomes `gofle.log.1`.
With an empty `dir` it writes only to stderr. The returned function closes the file.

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

The variables are set at build time with `-ldflags` in `build.sh` and `.goreleaser.yaml`.

## Related Information

- [Wails Bridge](wails-bridge.md)
- [Frontend Modules](frontend-modules.md)
- [Source Code](https://github.com/FanSoftLab/gofle/tree/main/pkg)
