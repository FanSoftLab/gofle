// Package ftp streams remote log files over FTP/FTPS into a local temp file
// and tails them incrementally, mirroring the shape of pkg/ssh.
//
// Streamer opens an FTP connection, copies the remote file to a local temp file
// (which the indexer then treats as a regular local file), and polls the remote
// for appended bytes every streamProbeInterval. FTPS (explicit or implicit) pins
// the server certificate against a local trust store (ftp_certs); an unknown
// certificate surfaces as a CertUnknownError for the UI to confirm, exactly like
// ssh's HostKeyUnknownError against known_hosts.
package ftp

import (
	"GoFLE/pkg/remote"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/textproto"
	"os"
	gopath "path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jlaffaye/ftp"
)

// CertUnknownError is returned by NewStreamer/NewLister when the server's FTPS
// certificate is not present in the local trust store. The UI surfaces Host +
// Fingerprint to the user; on acceptance the caller writes Line via
// WriteCertTrust and retries the connection.
type CertUnknownError struct {
	Host        string
	Fingerprint string
	Line        string
}

// Error implements the error interface.
func (e *CertUnknownError) Error() string {
	return fmt.Sprintf("unknown FTP server certificate for %s (fingerprint %s)", e.Host, e.Fingerprint)
}

// CertMismatchError is returned when the server presents a certificate that
// differs from the one recorded in the trust store — a potential man-in-the-middle
// attack.
type CertMismatchError struct {
	Host        string
	Fingerprint string
	Expected    string
}

// Error implements the error interface.
func (e *CertMismatchError) Error() string {
	return fmt.Sprintf("FTP server certificate mismatch for %s: possible MITM", e.Host)
}

// Config holds the parameters for opening an FTP stream or browse connection.
// It mirrors ssh.Config but adds TLSMode and reuses KnownHostsPath as the FTPS
// certificate trust store path.
type Config struct {
	Host           string `json:"host"`
	Port           int    `json:"port"`
	Username       string `json:"username"`
	AuthType       string `json:"auth_type"` // "password" (only password auth is supported over FTP)
	Password       string `json:"password,omitempty"`
	KeyPath        string `json:"key_path,omitempty"`
	KeyPassphrase  string `json:"key_passphrase,omitempty"`
	RemoteFilePath string `json:"remote_file_path"`
	// TLSMode selects the FTP transport security: "" (default) = "explicit" FTPS,
	// "explicit" = FTPS with AUTH TLS on the control connection, "implicit" =
	// TLS from the first byte of the control connection, "none" = plain FTP
	// (credentials sent in cleartext; not recommended).
	TLSMode string `json:"tls_mode,omitempty"`
	// KnownHostsPath points at the FTPS certificate trust store (one
	// "host:port <sha256-fingerprint>" line per host). Defaults to
	// ~/.config/gofle/ftp_certs when empty.
	KnownHostsPath string `json:"known_hosts_path,omitempty"`
	// Progress, when set, receives open-stage updates: ("connecting",0,0) before
	// the dial and throttled ("downloading", doneBytes, totalBytes) during the
	// initial copy. total is -1 when the remote size cannot be probed.
	Progress func(stage string, done, total int64) `json:"-"`
	// StallTimeout bounds a silent initial download. Zero selects
	// streamStallTimeout.
	StallTimeout time.Duration `json:"-"`
	// ConnectTimeout bounds the FTP dial (and TLS handshake when applicable).
	// Zero selects a 15s default.
	ConnectTimeout time.Duration `json:"-"`
}

// validateRemotePath checks the path used for FTP navigation/streaming. Both
// absolute and relative paths are accepted; the only hard constraint is that
// the path contains no NUL or ASCII control characters, which can never be part
// of a real file name and must never reach the server.
func validateRemotePath(p string) error {
	for i := range p {
		b := p[i]
		if b == 0 || b < 0x20 || b == 0x7f {
			return errors.New("validation failed: remote_file_path contains invalid control characters")
		}
	}

	return nil
}

// Validate centralizes all input validation for an FTP connection config. An
// empty RemoteFilePath is VALID here (it drives the interactive directory
// browser); only NewStreamer additionally requires a concrete file path.
func (c Config) Validate() error {
	if c.Host == "" {
		return errors.New("validation failed: host is required")
	}

	if p := c.Port; p != 0 && (p < 1 || p > 65535) {
		return fmt.Errorf("validation failed: port must be between 1 and 65535, got %d", p)
	}

	if c.Username == "" {
		return errors.New("validation failed: username is required")
	}

	if err := validateRemotePath(c.RemoteFilePath); err != nil {
		return err
	}

	if c.Password == "" {
		return errors.New("validation failed: password is required")
	}

	switch c.TLSMode {
	case "", "none", "explicit", "implicit":
	default:
		return fmt.Errorf("validation failed: unsupported tls_mode %q (expected '', 'none', 'explicit' or 'implicit')", c.TLSMode)
	}

	return nil
}

const (
	streamProbeInterval = 30 * time.Second
	streamCloseTimeout  = 8 * time.Second
	streamStallTimeout  = 60 * time.Second
	// streamProbeTimeout bounds a SIZE round-trip; no answer within it means
	// the control connection is dead.
	streamProbeTimeout = 30 * time.Second
	// streamMaxBackoff caps the delay between retries.
	streamMaxBackoff = 5 * time.Minute
	// parallelSyncThreshold is the file size above which parallel range downloads
	// are used for the initial sync (100 MB).
	parallelSyncThreshold = 100 * 1024 * 1024
	// parallelSyncWorkers is the number of concurrent range downloads.
	parallelSyncWorkers = 4
)

// resolveCertStore returns the trust store path to use: cfg.KnownHostsPath when
// set, otherwise ~/.config/gofle/ftp_certs (architecture-agnostic app dir).
func resolveCertStore(cfg Config) string {
	if cfg.KnownHostsPath != "" {
		return cfg.KnownHostsPath
	}

	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "gofle", "ftp_certs")
	}

	return filepath.Join(os.TempDir(), "gofle", "ftp_certs")
}

// certStoreKey returns the store line key ("host:port") for an address.
func certStoreKey(host string, port int) string {
	return remote.HostPort(host, port)
}

// readCertStore parses the trust store file into a host->fingerprint map. A
// missing file yields an empty map (every host starts out unknown). Comment and
// blank lines are ignored.
func readCertStore(path string) (map[string]string, error) {
	m := map[string]string{}

	data, err := os.ReadFile(path) //nolint:gosec // user-provided path is intended
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return m, nil
		}

		return nil, fmt.Errorf("failed to read cert trust store: %w", err)
	}

	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		m[fields[0]] = fields[1]
	}

	return m, nil
}

// pinnedConnVerifier adapts a raw-certificate verifier to
// tls.Config.VerifyConnection, which also runs on resumed sessions (whose
// PeerCertificates are restored from the session state).
func pinnedConnVerifier(verify func([][]byte, [][]*x509.Certificate) error) func(tls.ConnectionState) error {
	return func(cs tls.ConnectionState) error {
		raw := make([][]byte, len(cs.PeerCertificates))
		for i, c := range cs.PeerCertificates {
			raw[i] = c.Raw
		}

		return verify(raw, nil)
	}
}

// newCertVerifier returns a verifier that pins the
// server leaf certificate against the trust store at storePath for the given
// host. With InsecureSkipVerify=true the standard chain verification is skipped,
// but the verifier still runs: a matching fingerprint passes, an absent
// host returns *CertUnknownError, and a differing fingerprint returns
// *CertMismatchError (potential MITM).
func newCertVerifier(storePath, host string) func(rawCerts [][]byte, verifiedChains [][]*x509.Certificate) error {
	return func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
		if len(rawCerts) == 0 {
			return errors.New("ftp: server presented no certificate")
		}

		leaf, err := x509.ParseCertificate(rawCerts[0])
		if err != nil {
			return fmt.Errorf("ftp: failed to parse server certificate: %w", err)
		}

		fp := sha256.Sum256(leaf.Raw)
		hexFP := hex.EncodeToString(fp[:])

		store, err := readCertStore(storePath)
		if err != nil {
			return err
		}

		want, ok := store[host]
		if !ok {
			return &CertUnknownError{
				Host:        host,
				Fingerprint: hexFP,
				Line:        fmt.Sprintf("%s %s", host, hexFP),
			}
		}

		if !strings.EqualFold(want, hexFP) {
			return &CertMismatchError{Host: host, Fingerprint: hexFP, Expected: want}
		}

		return nil
	}
}

// WriteCertTrust appends a trust store line (as produced by
// CertUnknownError.Line) to the file at path, creating the file and its
// directory if necessary.
func WriteCertTrust(path, line string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("failed to create cert trust store dir: %w", err)
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // user-provided path is intended
	if err != nil {
		return fmt.Errorf("failed to open cert trust store: %w", err)
	}

	defer func() {
		if cerr := f.Close(); cerr != nil {
			slog.Warn("ftp: failed to close cert trust store", "err", cerr)
		}
	}()

	if _, err := f.WriteString(line + "\n"); err != nil {
		return fmt.Errorf("failed to write cert trust store: %w", err)
	}

	return nil
}

// loginTimeout bounds everything between the TCP connect and the end of the
// login: greeting, TLS handshake, USER and PASS. A variable so that tests can
// lower it.
var loginTimeout = 30 * time.Second

// dialClient connects to the FTP server per cfg: plain, explicit FTPS, or
// implicit FTPS. For FTPS the control connection uses InsecureSkipVerify with a
// VerifyConnection that pins the server certificate (newCertVerifier).
// Empty TLSMode defaults to "explicit" (FTPS) for security; use "none" to
// explicitly opt in to plaintext FTP. onControl gets the TCP connection of the
// control channel before anything is read from it.
func dialClient(ctx context.Context, cfg Config, onControl func(net.Conn)) (*ftp.ServerConn, error) {
	port := cfg.Port
	if port == 0 {
		port = 21
	}

	dialer := net.Dialer{Timeout: cfg.ConnectTimeout}
	if dialer.Timeout <= 0 {
		dialer.Timeout = 30 * time.Second
	}

	var (
		tlsCfg *tls.Config
		opts   []ftp.DialOption
	)

	switch cfg.TLSMode {
	case "none":
		slog.Warn("ftp: using plaintext FTP (no TLS); credentials sent in cleartext",
			"host", cfg.Host, "port", port)
	case "", "explicit", "implicit":
		// The pin check runs in VerifyConnection, not VerifyPeerCertificate:
		// Go skips VerifyPeerCertificate on resumed sessions, and resumption
		// must stay on because many FTPS servers (vsftpd require_ssl_reuse)
		// refuse a data connection that does not reuse the control session.
		// NewLRUClientSessionCache(0) is a cache of the default size, not a
		// disabled one.
		tlsCfg = &tls.Config{
			InsecureSkipVerify: true, //nolint:gosec // TLS verification is delegated to the VerifyConnection cert pin
			VerifyConnection:   pinnedConnVerifier(newCertVerifier(resolveCertStore(cfg), certStoreKey(cfg.Host, port))),
			ServerName:         remote.BareHost(cfg.Host),
			ClientSessionCache: tls.NewLRUClientSessionCache(0),
		}

		if cfg.TLSMode == "implicit" {
			opts = append(opts, ftp.DialWithTLS(tlsCfg))
		} else {
			opts = append(opts, ftp.DialWithExplicitTLS(tlsCfg))
		}
	default:
		return nil, fmt.Errorf("unsupported tls_mode %q", cfg.TLSMode)
	}

	// The library calls this for the control connection first and then for every
	// data connection, and leaves TLS to it, except for AUTH TLS on the control
	// connection.
	control := true

	opts = append(opts, ftp.DialWithDialFunc(func(network, address string) (net.Conn, error) {
		if !control {
			conn, err := dialer.Dial(network, address)
			if err != nil || tlsCfg == nil {
				return conn, err
			}

			return tls.Client(conn, tlsCfg), nil
		}

		control = false

		conn, err := dialer.DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}

		onControl(conn)

		if cfg.TLSMode == "implicit" {
			return tls.Client(conn, tlsCfg), nil
		}

		return conn, nil
	}))

	return ftp.Dial(remote.HostPort(cfg.Host, port), opts...)
}

// connect dials and logs in. Cancelling ctx or a server that stays silent for
// loginTimeout ends it; ctx has no effect on the returned connection. An
// unknown FTPS certificate is returned as a bare *CertUnknownError.
func connect(ctx context.Context, cfg Config) (*ftp.ServerConn, error) {
	var (
		control net.Conn
		stop    = func() bool { return true }
	)

	client, err := dialClient(ctx, cfg, func(c net.Conn) {
		control = c
		_ = c.SetDeadline(time.Now().Add(loginTimeout))
		stop = context.AfterFunc(ctx, func() { _ = c.Close() })
	})
	if err != nil {
		err = fmt.Errorf("failed to connect to %s: %w", remote.HostPort(cfg.Host, cfg.Port), err)
	} else if err = client.Login(cfg.Username, cfg.Password); err != nil {
		err = fmt.Errorf("ftp: login failed: %w", err)
	}

	// From here on cancelling ctx must not close the connection.
	if !stop() {
		err = fmt.Errorf("ftp: connect cancelled: %w", ctx.Err())
	}

	if err == nil {
		err = control.SetDeadline(time.Time{})
	}

	if err == nil {
		return client, nil
	}

	if client != nil {
		_ = client.Quit()
	}

	if ce, ok := errors.AsType[*CertUnknownError](err); ok {
		return nil, ce
	}

	return nil, err
}

// withCancel runs fn in a goroutine and races its result against ctx cancellation
// and stopCh. jlaffaye/ftp does not take a context, so this is the best-effort
// cancellation seam that mirrors ssh's openRemoteStream containment.
func withCancel[T any](ctx context.Context, stopCh <-chan struct{}, fn func() (T, error)) (T, error) {
	var zero T

	resCh := make(chan struct {
		v  T
		ok bool
		e  error
	}, 1)

	go func() {
		v, e := fn()
		resCh <- struct {
			v  T
			ok bool
			e  error
		}{v, e == nil, e}
	}()
	// drain consumes the in-flight result so a late response or connection is released. It
	// runs in the background: on a dead connection fn may not return until the
	// caller closes the client.
	drain := func() {
		r := <-resCh
		if !r.ok {
			return
		}

		switch c := any(r.v).(type) {
		case *ftp.ServerConn:
			_ = c.Quit()
		case io.Closer:
			_ = c.Close()
		}
	}

	select {
	case r := <-resCh:
		if r.ok {
			return r.v, nil
		}

		return zero, r.e
	case <-ctx.Done():
		go drain()
		return zero, fmt.Errorf("ftp: operation cancelled: %w", ctx.Err())
	case <-stopCh:
		go drain()
		return zero, errors.New("ftp: streamer closed before operation completed")
	}
}

// Streamer copies a remote log file over FTP into a local temp file and keeps it
// appended as the remote file grows, so the UI can index and tail it like a
// regular local file.
type Streamer struct {
	cfg           Config
	client        *ftp.ServerConn
	tmpFile       *os.File
	localPath     string
	stopCh        chan struct{}
	closed        bool
	mu            sync.Mutex
	downloaded    atomic.Int64
	remoteTotal   int64
	keepTempFile  bool
	probeInterval time.Duration
	closeTimeout  time.Duration
	stallTimeout  time.Duration
	// failures counts consecutive failed polls and drives the backoff in
	// pollSleep. Only the supervisor goroutine uses it.
	failures int
	supDone  chan struct{}
}

var _ remote.Streamer = (*Streamer)(nil)

// NewStreamer validates the config, connects to the FTP server, performs the
// initial full-file sync into a local temp file, and starts a background
// goroutine that tails the remote file for appended bytes. The streamed local
// path is exposed via LocalPath and can be handed to a FileIndexer.
//
// Parameters:
//   - ctx: Context for the open phase. Cancelled to abort dial, login, and initial sync.
//   - cfg: Config containing host, port, username, password, TLS mode, and remote file path.
//
// Returns a *Streamer and nil error on success, or a *CertUnknownError for
// explicit/implicit FTPS when the server certificate is not yet trusted (caller
// should call WriteCertTrust with the error's Line and retry). Any other error
// means the connection or sync failed.
//
// Play: https://go.dev/play/p/FTP_NEWSTREAMER
func NewStreamer(ctx context.Context, cfg Config) (*Streamer, error) { //nolint:gocyclo // streamer lifecycle is inherently branchy
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("ftp: open cancelled before connecting: %w", err)
	}

	if cfg.Port == 0 {
		cfg.Port = 21
	}

	if cfg.RemoteFilePath == "" {
		return nil, errors.New("validation failed: remote_file_path required to stream a remote log")
	}

	client, err := connect(ctx, cfg)
	if err != nil {
		return nil, err
	}

	tmpFile, err := os.CreateTemp("", "glogg-ftp-*.log")
	if err != nil {
		_ = client.Quit()
		return nil, fmt.Errorf("failed to create temp file for FTP stream: %w", err)
	}

	stall := cfg.StallTimeout
	if stall <= 0 {
		stall = streamStallTimeout
	}

	s := &Streamer{
		cfg:           cfg,
		client:        client,
		tmpFile:       tmpFile,
		localPath:     tmpFile.Name(),
		stopCh:        make(chan struct{}),
		supDone:       make(chan struct{}),
		remoteTotal:   -1,
		probeInterval: streamProbeInterval,
		closeTimeout:  streamCloseTimeout,
		stallTimeout:  stall,
	}

	if s.cfg.Progress != nil {
		s.cfg.Progress("connecting", 0, 0)
	}

	total, err := s.probe(ctx)
	if err == nil {
		s.remoteTotal = total
	}

	// A server without SIZE is fine, but an unanswered probe still owns the
	// control connection, so nothing else may be sent on it.
	if !errors.Is(err, context.DeadlineExceeded) {
		err = s.initialSync(ctx)
	}

	if err != nil {
		close(s.supDone) // no supervisor was started: Close must not wait for it

		if cerr := s.Close(); cerr != nil {
			slog.Warn("ftp: failed to close streamer after initial sync failure", "err", cerr)
		}

		return nil, err
	}

	go s.startSupervisor()

	return s, nil
}

// conn returns the current control connection (reconnect may replace it).
func (s *Streamer) conn() *ftp.ServerConn {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.client
}

// probe asks the server for the current size of the remote file.
func (s *Streamer) probe(ctx context.Context) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, streamProbeTimeout)
	defer cancel()

	client := s.conn()

	return withCancel(ctx, s.stopCh, func() (int64, error) {
		return client.FileSize(s.cfg.RemoteFilePath)
	})
}

// retr opens a transfer of the remote file from offset. No answer within
// streamProbeTimeout means the control connection is dead.
func (s *Streamer) retr(ctx context.Context, client *ftp.ServerConn, offset int64) (*ftp.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, streamProbeTimeout)
	defer cancel()

	return withCancel(ctx, s.stopCh, func() (*ftp.Response, error) {
		return client.RetrFrom(s.cfg.RemoteFilePath, uint64(offset)) //nolint:gosec // offset >= 0
	})
}

// copyGuarded copies resp to w and counts the bytes in s.downloaded. The copy
// fails when ctx is cancelled, Close fires, or nothing arrives for
// stallTimeout: a data connection has no read deadline of its own.
func (s *Streamer) copyGuarded(ctx context.Context, w io.Writer, resp *ftp.Response, limit int64) (int64, error) {
	var got atomic.Int64

	done := make(chan struct{})
	reason := make(chan error, 1)

	go func() {
		stop := func(err error) {
			reason <- err

			_ = resp.SetDeadline(time.Now())
		}

		ticker := time.NewTicker(s.stallTimeout)
		defer ticker.Stop()

		last := int64(0)

		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				stop(fmt.Errorf("ftp: transfer cancelled: %w", ctx.Err()))
				return
			case <-s.stopCh:
				stop(errors.New("ftp: streamer closed during transfer"))
				return
			case <-ticker.C:
				now := got.Load()
				if now == last {
					stop(fmt.Errorf("ftp: transfer stalled: no data for %s", s.stallTimeout))
					return
				}

				last = now
			}
		}
	}()

	src := io.Reader(resp)
	if limit >= 0 {
		src = io.LimitReader(resp, limit)
	}

	n, err := io.Copy(countingWriter{w: w, counters: [2]*atomic.Int64{&got, &s.downloaded}}, src)

	close(done)

	select {
	case rerr := <-reason:
		return n, rerr // the cause; err is only the read deadline it set
	default:
	}

	return n, err
}

const progressThrottle = 200 * time.Millisecond

// countingWriter adds the bytes written through it to its counters.
type countingWriter struct {
	w        io.Writer
	counters [2]*atomic.Int64
}

func (cw countingWriter) Write(p []byte) (int, error) {
	n, err := cw.w.Write(p)
	for _, c := range cw.counters {
		c.Add(int64(n))
	}

	return n, err
}

// reportProgress emits download progress every progressThrottle until the
// returned function is called, which emits the final state.
func (s *Streamer) reportProgress() func() {
	if s.cfg.Progress == nil {
		return func() {}
	}

	emit := func() { s.cfg.Progress("downloading", s.downloaded.Load(), s.remoteTotal) }
	emit()

	done := make(chan struct{})

	go func() {
		ticker := time.NewTicker(progressThrottle)
		defer ticker.Stop()

		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				emit()
			}
		}
	}()

	return func() {
		close(done)
		emit()
	}
}

// initialSync performs the one-time full copy of the remote file into the local
// temp file via Retr so the indexer has the complete contents before tailing.
//
// For files larger than parallelSyncThreshold (100 MB), uses parallel range
// downloads via multiple FTP connections (REST + RETR) to saturate bandwidth.
func (s *Streamer) initialSync(ctx context.Context) error {
	// Use parallel sync for large files when we know the total size
	if s.remoteTotal >= parallelSyncThreshold {
		return s.initialSyncParallel(ctx)
	}

	return s.initialSyncSequential(ctx)
}

// initialSyncSequential is the single-stream initial sync using RETR.
func (s *Streamer) initialSyncSequential(ctx context.Context) error {
	r, err := s.retr(ctx, s.conn(), 0)
	if err != nil {
		return fmt.Errorf("failed to retrieve remote file %s: %w", s.cfg.RemoteFilePath, err)
	}

	defer func() { _ = r.Close() }()

	if _, err := s.tmpFile.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("failed to seek temp file: %w", err)
	}

	defer s.reportProgress()()

	if _, err := s.copyGuarded(ctx, s.tmpFile, r, -1); err != nil {
		return fmt.Errorf("failed to copy remote file %s: %w", s.cfg.RemoteFilePath, err)
	}

	return nil
}

// initialSyncParallel performs the initial sync using concurrent range
// downloads (REST + RETR). If any range fails or comes up short (a connection
// limit, no REST support, a file truncated meanwhile) the copy starts over as
// one sequential stream: a mirror with a hole in it must never be served.
func (s *Streamer) initialSyncParallel(ctx context.Context) error {
	if s.remoteTotal <= 0 {
		// Unknown size, fall back to sequential
		return s.initialSyncSequential(ctx)
	}

	err := s.downloadRanges(ctx)
	if err == nil {
		return nil
	}

	if ctx.Err() != nil {
		return err
	}

	slog.Warn("ftp: parallel sync failed, falling back to sequential",
		"remote", s.cfg.RemoteFilePath, "err", err)

	if err := s.tmpFile.Truncate(0); err != nil {
		return fmt.Errorf("failed to reset temp file: %w", err)
	}

	s.downloaded.Store(0)

	return s.initialSyncSequential(ctx)
}

// downloadRanges fills the temp file with parallelSyncWorkers concurrent range
// downloads and returns the first failure.
func (s *Streamer) downloadRanges(ctx context.Context) error {
	if err := s.tmpFile.Truncate(s.remoteTotal); err != nil {
		return fmt.Errorf("failed to pre-allocate temp file: %w", err)
	}

	ctx, cancel := context.WithCancel(ctx) // the first failure stops the others
	defer cancel()

	defer s.reportProgress()()

	rangeSize := max(s.remoteTotal/parallelSyncWorkers, 1)
	errs := make(chan error, parallelSyncWorkers)
	workers := 0

	for i := range int64(parallelSyncWorkers) {
		start, end := i*rangeSize, (i+1)*rangeSize
		if i == parallelSyncWorkers-1 {
			end = s.remoteTotal // Last worker gets the remainder
		}

		if start >= end {
			continue
		}

		workers++

		go func() { errs <- s.downloadRange(ctx, start, end) }()
	}

	var firstErr error

	for range workers {
		if err := <-errs; err != nil && firstErr == nil {
			firstErr = err

			cancel()
		}
	}

	return firstErr
}

// downloadRange downloads the byte range [start, end) of the remote file and
// writes it at the same offset of the temp file. It uses its own connection:
// an FTP control connection runs one transfer at a time.
func (s *Streamer) downloadRange(ctx context.Context, start, end int64) error {
	client, err := withCancel(ctx, s.stopCh, func() (*ftp.ServerConn, error) { return connect(ctx, s.cfg) })
	if err != nil {
		return err
	}
	defer func() { _ = client.Quit() }()

	r, err := s.retr(ctx, client, start)
	if err != nil {
		return err
	}

	// No r.Close(): it waits for the server's reply to a transfer that is cut
	// short on purpose. An expired deadline and Quit release the connections.
	defer func() { _ = r.SetDeadline(time.Now()) }()

	want := end - start

	n, err := s.copyGuarded(ctx, io.NewOffsetWriter(s.tmpFile, start), r, want)
	if err == nil && n != want {
		err = io.ErrUnexpectedEOF
	}

	if err != nil {
		return fmt.Errorf("range %d-%d: got %d of %d bytes: %w", start, end, n, want, err)
	}

	return nil
}

// reconnect replaces the control connection unless cause is a plain server
// reply (e.g. "550 no such file"), which proves that the connection works. 421
// is the server closing it. It returns false when retrying is pointless or
// harmful: the certificate no longer matches the pin, or the server rejects
// the login (repeating it can lock the account).
func (s *Streamer) reconnect(cause error) bool {
	if te, ok := errors.AsType[*textproto.Error](cause); ok && te.Code != ftp.StatusNotAvailable {
		return true
	}

	client, err := withCancel(context.Background(), s.stopCh, func() (*ftp.ServerConn, error) { return connect(context.Background(), s.cfg) })
	if err != nil {
		_, unknown := errors.AsType[*CertUnknownError](err)
		_, mismatch := errors.AsType[*CertMismatchError](err)
		te, isReply := errors.AsType[*textproto.Error](err)

		if unknown || mismatch || (isReply && te.Code == ftp.StatusNotLoggedIn) {
			slog.Error("ftp: reconnect rejected; live tail stopped", "remote", s.cfg.RemoteFilePath, "err", err)
			return false
		}

		return true
	}

	s.mu.Lock()
	old := s.client
	s.client = client
	s.mu.Unlock()

	_ = old.Quit()

	slog.Info("ftp: reconnected", "remote", s.cfg.RemoteFilePath)

	return true
}

// startSupervisor polls the remote size every probeInterval and appends newly
// written bytes (RetrFrom) or restarts from zero on rotation (Truncate). It
// exits promptly on Close.
func (s *Streamer) startSupervisor() {
	defer close(s.supDone)

	// The initial copy already mirrored the file up to here.
	info, err := s.tmpFile.Stat()
	if err != nil {
		slog.Error("ftp: cannot stat temp file; live tail disabled", "remote", s.cfg.RemoteFilePath, "err", err)
		return
	}

	offset := info.Size()

	for {
		offset, err = s.pollOnce(offset)

		select {
		case <-s.stopCh:
			return
		default:
		}

		if err == nil {
			s.failures = 0
		} else {
			s.failures++

			if s.failures == 1 || s.failures%20 == 0 {
				slog.Warn("ftp: tail poll failed; retrying", "remote", s.cfg.RemoteFilePath,
					"consecutive_failures", s.failures, "err", err)
			}
		}

		if !s.pollSleep() {
			return
		}

		if err != nil && !s.reconnect(err) {
			return
		}
	}
}

// pollOnce brings the mirror, which holds offset bytes, up to date and returns
// its new length.
func (s *Streamer) pollOnce(offset int64) (int64, error) {
	size, err := s.probe(context.Background())
	if err != nil {
		return offset, fmt.Errorf("size probe: %w", err)
	}

	if size == offset {
		return offset, nil
	}

	if size < offset {
		// Rotation: restart the mirror from byte 0 of the new file.
		if err := s.tmpFile.Truncate(0); err != nil {
			return offset, fmt.Errorf("truncate temp file after rotation: %w", err)
		}

		offset = 0
	}

	if _, err := s.tmpFile.Seek(offset, io.SeekStart); err != nil {
		return offset, fmt.Errorf("seek temp file: %w", err)
	}

	resp, err := s.retr(context.Background(), s.conn(), offset)
	if err != nil {
		return offset, fmt.Errorf("retrieve: %w", err)
	}
	defer func() { _ = resp.Close() }()

	n, err := s.copyGuarded(context.Background(), s.tmpFile, resp, -1)

	return offset + n, err
}

// pollSleep waits probeInterval, doubled for every consecutive failure up to
// streamMaxBackoff. It returns false if Close fired meanwhile.
func (s *Streamer) pollSleep() bool {
	delay := s.probeInterval
	if s.failures > 0 {
		// The exponent is capped: an overflowing shift gives a zero delay.
		delay = min(delay<<min(s.failures-1, 10), streamMaxBackoff)
	}

	t := time.NewTimer(delay)
	defer t.Stop()

	select {
	case <-t.C:
		return true
	case <-s.stopCh:
		return false
	}
}

// LocalPath returns the path of the local temp file holding the streamed remote log.
//
// Returns the absolute path to the local temp file.
//
// Example:
//
//	streamer, _ := ftp.NewStreamer(ctx, cfg)
//	idx, _ := indexer.NewFileIndexer(streamer.LocalPath())
func (s *Streamer) LocalPath() string { return s.localPath }

// Downloaded returns the number of bytes copied into the local temp file so far.
//
// Returns the total bytes downloaded since the streamer was created.
func (s *Streamer) Downloaded() int64 { return s.downloaded.Load() }

// RemoteTotal returns the probed remote size at open time, or -1 when unknown.
//
// Returns the remote file size in bytes, or -1 if the size could not be probed.
func (s *Streamer) RemoteTotal() int64 { return s.remoteTotal }

// KeepTempFile opts a Streamer out of the automatic temp-file cleanup performed by Close.
func (s *Streamer) KeepTempFile() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.keepTempFile = true
}

// Close stops the tailing goroutine, closes the FTP client, closes the local temp
// file handle, and — unless KeepTempFile was called — removes the local temp file.
// Safe to call multiple times (idempotent). It does not block on the caller beyond
// a bounded wait for the supervisor.
//
// Returns an error if any cleanup step fails, or nil on success.
func (s *Streamer) Close() error { //nolint:gocyclo // streamer lifecycle is inherently branchy
	s.mu.Lock()

	if s.closed {
		s.mu.Unlock()
		return nil
	}

	s.closed = true
	close(s.stopCh)

	s.mu.Unlock()

	select {
	case <-s.supDone:
	case <-time.After(s.closeTimeout):
		slog.Error("ftp: timed out waiting for tail supervisor; proceeding with teardown",
			"remote", s.cfg.RemoteFilePath)
	}

	s.mu.Lock()

	var closeErr error

	if s.tmpFile != nil {
		if err := s.tmpFile.Close(); err != nil {
			closeErr = errors.Join(closeErr, fmt.Errorf("temp file: %w", err))
		}
	}

	if s.client != nil {
		if err := s.client.Quit(); err != nil && !errors.Is(err, net.ErrClosed) {
			closeErr = errors.Join(closeErr, fmt.Errorf("client: %w", err))
		}
	}

	if !s.keepTempFile && s.localPath != "" {
		if err := os.Remove(s.localPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			closeErr = errors.Join(closeErr, fmt.Errorf("temp file remove: %w", err))
		}
	}

	s.mu.Unlock()

	return closeErr
}

// listTimeout ends a browse command that a silent server never answers. A
// variable so that tests can lower it.
var listTimeout = 60 * time.Second

// Lister is a browse-only FTP connection (no file streaming).
type Lister struct {
	cfg    Config
	client *ftp.ServerConn
	stopCh chan struct{}
}

var _ remote.Lister = (*Lister)(nil)

// NewLister connects to the FTP server for directory navigation only. It returns
// a *CertUnknownError for explicit/implicit FTPS when the server certificate is
// not yet trusted.
func NewLister(cfg Config) (*Lister, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	if cfg.Port == 0 {
		cfg.Port = 21
	}

	client, err := connect(context.Background(), cfg)
	if err != nil {
		return nil, err
	}

	return &Lister{cfg: cfg, client: client, stopCh: make(chan struct{})}, nil
}

// ListDir lists the entries of a remote directory. An empty or "~" path resolves
// to the user's home directory via HomeDir.
func (l *Lister) ListDir(ctx context.Context, path string) ([]remote.DirEntry, error) {
	if path == "" || path == "~" {
		home, err := l.HomeDir(ctx)
		if err != nil {
			return nil, err
		}

		path = home
	}

	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()

	entries, err := withCancel(ctx, l.stopCh, func() ([]*ftp.Entry, error) {
		return l.client.List(path)
	})
	if err != nil {
		return nil, fmt.Errorf("ftp: list %s: %w", path, err)
	}

	out := make([]remote.DirEntry, 0, len(entries))
	for _, e := range entries {
		if e.Name == "." || e.Name == ".." {
			continue
		}

		kind := "file"

		switch e.Type {
		case ftp.EntryTypeFolder:
			kind = "dir"
		case ftp.EntryTypeLink:
			kind = "symlink"
		case ftp.EntryTypeFile: // regular files keep the default kind "file"
		}

		full := gopath.Join(path, e.Name) // remote paths use "/" on every OS
		out = append(out, remote.DirEntry{
			Name:    e.Name,
			Path:    full,
			Kind:    kind,
			Size:    int64(e.Size), //nolint:gosec // remote file size fits in int64
			ModTime: e.Time.Unix(),
		})
	}

	sortFTPDirEntries(out)

	return out, nil
}

// sortFTPDirEntries orders directories first, then symlinks, then files, each
// group alphabetical (case-insensitive), using sort.SliceStable. This mirrors the
// TUI-side sort that is being removed so both the TUI and GUI receive stable,
// navigable listings.
func sortFTPDirEntries(entries []remote.DirEntry) {
	rank := func(kind string) int {
		switch kind {
		case "dir":
			return 0
		case "symlink":
			return 1
		default:
			return 2
		}
	}

	sort.SliceStable(entries, func(i, j int) bool {
		if ri, rj := rank(entries[i].Kind), rank(entries[j].Kind); ri != rj {
			return ri < rj
		}

		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
}

// HomeDir returns the server's current (login) directory.
func (l *Lister) HomeDir(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()

	return withCancel(ctx, l.stopCh, func() (string, error) {
		return l.client.CurrentDir()
	})
}

// Close quits the FTP client.
func (l *Lister) Close() error {
	l.muClose()

	var closeErr error

	if l.client != nil {
		if err := l.client.Quit(); err != nil && !errors.Is(err, net.ErrClosed) {
			closeErr = fmt.Errorf("client: %w", err)
		}
	}

	return closeErr
}

func (l *Lister) muClose() {
	// Idempotent close of stopCh without a mutex on Lister (single owner).
	select {
	case <-l.stopCh:
	default:
		close(l.stopCh)
	}
}
