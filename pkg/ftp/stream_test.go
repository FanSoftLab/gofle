package ftp

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeFTP is a minimal passive-mode FTP server that serves one file. Like a
// real server it handles one command at a time per control connection.
type fakeFTP struct {
	ln net.Listener

	mu      sync.Mutex
	content []byte
	conns   []net.Conn
	logins  int
}

func newFakeFTP(t *testing.T, content []byte) *fakeFTP {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // test listener
	if err != nil {
		t.Fatal(err)
	}

	f := &fakeFTP{ln: ln, content: content}

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}

			f.mu.Lock()
			f.conns = append(f.conns, c)
			f.mu.Unlock()

			go f.serve(c)
		}
	}()

	t.Cleanup(func() {
		_ = ln.Close()

		f.dropConns()
	})

	return f
}

func (f *fakeFTP) dropConns() {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, c := range f.conns {
		_ = c.Close()
	}

	f.conns = nil
}

func (f *fakeFTP) set(content []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.content = content
}

func (f *fakeFTP) get() []byte {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.content
}

func (f *fakeFTP) loginCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.logins
}

func (f *fakeFTP) serve(c net.Conn) {
	defer func() { _ = c.Close() }()

	reply := func(s string) { _, _ = fmt.Fprintf(c, "%s\r\n", s) }

	reply("220 ready")

	var (
		data net.Listener
		rest int
	)

	sc := bufio.NewScanner(c)
	for sc.Scan() {
		verb, arg, _ := strings.Cut(sc.Text(), " ")
		switch strings.ToUpper(verb) {
		case "USER":
			reply("331 password")
		case "PASS":
			f.mu.Lock()
			f.logins++
			f.mu.Unlock()
			reply("230 ok")
		case "TYPE", "OPTS":
			reply("200 ok")
		case "SIZE":
			reply("213 " + strconv.Itoa(len(f.get())))
		case "EPSV":
			var err error
			if data, err = net.Listen("tcp", "127.0.0.1:0"); err != nil { //nolint:noctx // test listener
				return
			}

			_, port, _ := net.SplitHostPort(data.Addr().String())
			reply("229 Entering Extended Passive Mode (|||" + port + "|)")
		case "REST":
			rest, _ = strconv.Atoi(arg)
			reply("350 ok")
		case "RETR":
			d, err := data.Accept()
			if err != nil {
				return
			}

			reply("150 opening")

			_, _ = d.Write(f.get()[rest:])
			_ = d.Close()
			_ = data.Close()
			rest = 0

			reply("226 done")
		case "QUIT":
			return
		default:
			reply("502 not implemented")
		}
	}
}

func (f *fakeFTP) config() Config {
	addr, _ := f.ln.Addr().(*net.TCPAddr)

	return Config{
		Host: "127.0.0.1", Port: addr.Port, Username: "u", Password: "p",
		RemoteFilePath: "/log", TLSMode: "none", ConnectTimeout: 2 * time.Second,
	}
}

func numberedLines(n int) []byte {
	var b bytes.Buffer
	for i := range n {
		fmt.Fprintf(&b, "line %08d\n", i)
	}

	return b.Bytes()
}

func readLocal(t *testing.T, s *Streamer) []byte {
	t.Helper()

	got, err := os.ReadFile(s.LocalPath())
	if err != nil {
		t.Fatal(err)
	}

	return got
}

// The tail must continue from the end of the initial copy. Starting at offset
// 0 downloaded the whole file a second time and appended it to the mirror.
func TestStreamerTailDoesNotDuplicateInitialCopy(t *testing.T) {
	content := numberedLines(100)
	srv := newFakeFTP(t, content)

	s, err := NewStreamer(context.Background(), srv.config())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()

	time.Sleep(300 * time.Millisecond) // let the supervisor do its first poll

	if got := readLocal(t, s); !bytes.Equal(got, content) {
		t.Fatalf("mirror holds %d bytes, want %d", len(got), len(content))
	}
}

// Every range must land at its own offset with its own content.
func TestInitialSyncParallelIsByteExact(t *testing.T) {
	content := numberedLines(400_000)
	srv := newFakeFTP(t, content[:0])

	s, err := NewStreamer(context.Background(), srv.config())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()

	time.Sleep(100 * time.Millisecond) // supervisor is idle in its poll sleep now
	srv.set(content)

	s.remoteTotal = int64(len(content))
	if err := s.initialSyncParallel(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := readLocal(t, s); !bytes.Equal(got, content) {
		t.Fatalf("parallel copy differs from the remote file (%d vs %d bytes)", len(got), len(content))
	}
}

// waitMirror waits until the local copy equals want.
func waitMirror(t *testing.T, s *Streamer, want []byte) {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		got := readLocal(t, s)
		if bytes.Equal(got, want) {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("mirror holds %d bytes, want %d", len(got), len(want))
		}
	}
}

// startTail opens a streamer whose supervisor polls fast.
func startTail(t *testing.T, srv *fakeFTP) *Streamer {
	t.Helper()

	client, err := connect(context.Background(), srv.config())
	if err != nil {
		t.Fatal(err)
	}

	tmp, err := os.CreateTemp(t.TempDir(), "tail-*.log")
	if err != nil {
		t.Fatal(err)
	}

	s := &Streamer{
		cfg: srv.config(), client: client, tmpFile: tmp, localPath: tmp.Name(),
		stopCh: make(chan struct{}), supDone: make(chan struct{}),
		probeInterval: 10 * time.Millisecond, closeTimeout: 2 * time.Second, stallTimeout: 2 * time.Second,
	}
	if err := s.initialSync(context.Background()); err != nil {
		t.Fatal(err)
	}

	go s.startSupervisor()

	t.Cleanup(func() { _ = s.Close() })

	return s
}

func TestTailAppendRotateReconnect(t *testing.T) {
	content := numberedLines(50)
	srv := newFakeFTP(t, content)
	s := startTail(t, srv)

	content = append(bytes.Clone(content), "appended\n"...)
	srv.set(content)
	waitMirror(t, s, content)

	srv.set([]byte("rotated\n"))
	waitMirror(t, s, []byte("rotated\n"))

	logins := srv.loginCount()

	srv.dropConns()
	srv.set([]byte("rotated\nafter reconnect\n"))
	waitMirror(t, s, []byte("rotated\nafter reconnect\n"))

	if srv.loginCount() == logins {
		t.Fatal("the streamer did not log in again")
	}
}
