package ssh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// fakeSSHD serves one growing file through the commands the streamer uses.
type fakeSSHD struct {
	ln  net.Listener
	cfg *ssh.ServerConfig

	mu       sync.Mutex
	content  string
	conns    []net.Conn
	password string
	logins   int
}

func newHostKey(t *testing.T) ssh.Signer {
	t.Helper()

	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}

	return signer
}

func newFakeSSHD(t *testing.T, content string) *fakeSSHD {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // test listener
	if err != nil {
		t.Fatal(err)
	}

	d := &fakeSSHD{ln: ln, content: content, password: "p"}
	d.setHostKey(newHostKey(t))

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}

			d.mu.Lock()
			d.conns = append(d.conns, c)
			cfg := d.cfg
			d.mu.Unlock()

			go d.serve(c, cfg)
		}
	}()

	t.Cleanup(func() {
		_ = ln.Close()

		d.dropConns()
	})

	return d
}

func (d *fakeSSHD) setHostKey(k ssh.Signer) {
	cfg := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
		d.mu.Lock()
		defer d.mu.Unlock()

		d.logins++

		if string(pw) != d.password {
			return nil, errors.New("denied")
		}

		return &ssh.Permissions{}, nil
	}}
	cfg.AddHostKey(k)

	d.mu.Lock()
	d.cfg = cfg
	d.mu.Unlock()
}

func (d *fakeSSHD) dropConns() {
	d.mu.Lock()
	defer d.mu.Unlock()

	for _, c := range d.conns {
		_ = c.Close()
	}

	d.conns = nil
}

func (d *fakeSSHD) update(f func(d *fakeSSHD)) {
	d.mu.Lock()
	defer d.mu.Unlock()

	f(d)
}

func (d *fakeSSHD) read() (string, int) {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.content, d.logins
}

func (d *fakeSSHD) serve(c net.Conn, cfg *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(c, cfg)
	if err != nil {
		return
	}

	go ssh.DiscardRequests(reqs)

	for nc := range chans {
		ch, creqs, err := nc.Accept()
		if err != nil {
			return
		}

		go func() {
			for r := range creqs {
				_ = r.Reply(true, nil)

				if r.Type == "exec" {
					go d.exec(ch, string(r.Payload[4:]))
				}
			}
		}()
	}
}

func (d *fakeSSHD) exec(ch ssh.Channel, cmd string) {
	defer func() { _ = ch.Close() }()

	content, _ := d.read()

	switch {
	case strings.HasPrefix(cmd, "wc -c"):
		_, _ = fmt.Fprintln(ch, len(content))
	case strings.HasPrefix(cmd, "cat "):
		_, _ = io.WriteString(ch, content)
	default:
		var from int
		if _, err := fmt.Sscanf(cmd, "tail -c +%d", &from); err != nil {
			return
		}

		for pos := from - 1; ; time.Sleep(5 * time.Millisecond) {
			content, _ = d.read()
			if pos < len(content) {
				n, err := io.WriteString(ch, content[pos:])
				if err != nil {
					return
				}

				pos += n
			} else if _, err := ch.Write(nil); err != nil {
				return
			}
		}
	}

	_, _ = ch.SendRequest("exit-status", false, []byte{0, 0, 0, 0})
}

// openTail connects to d, trusts its key, and shortens the retry delays.
func openTail(t *testing.T, d *fakeSSHD) *Streamer {
	t.Helper()

	addr, _ := d.ln.Addr().(*net.TCPAddr)
	cfg := Config{
		Host: "127.0.0.1", Port: addr.Port, Username: "u", AuthType: "password", Password: "p",
		RemoteFilePath: "/log", KnownHostsPath: filepath.Join(t.TempDir(), "known_hosts"),
	}

	_, err := NewStreamerContext(context.Background(), cfg)

	unknown, ok := errors.AsType[*HostKeyUnknownError](err)
	if !ok {
		t.Fatalf("first connect: %v, want an unknown host key", err)
	}

	if err := WriteKnownHost(cfg.KnownHostsPath, unknown.Line); err != nil {
		t.Fatal(err)
	}

	s, err := NewStreamerContext(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = s.Close() })

	return s
}

func mirrorIs(s *Streamer, want string) func() bool {
	return func() bool {
		b, _ := os.ReadFile(s.LocalPath())
		return string(b) == want
	}
}

// A dropped connection must be replaced, not just the session on it.
func TestTailSurvivesDroppedConnection(t *testing.T) {
	d := newFakeSSHD(t, "one\n")
	s := openTail(t, d)

	d.update(func(d *fakeSSHD) { d.content += "two\n" })
	waitUntil(t, 5*time.Second, mirrorIs(s, "one\ntwo\n"), "append was not mirrored")

	d.dropConns()
	d.update(func(d *fakeSSHD) { d.content += "three\n" })
	waitUntil(t, 15*time.Second, mirrorIs(s, "one\ntwo\nthree\n"), "tail did not continue after the drop")
}

// A reconnect must not talk to a server whose host key changed, and must not
// repeat a rejected login.
func TestReconnectStopsOnRejection(t *testing.T) {
	for name, breakIt := range map[string]func(d *fakeSSHD, k ssh.Signer){
		"host key changed": func(d *fakeSSHD, k ssh.Signer) { d.setHostKey(k) },
		"password changed": func(d *fakeSSHD, _ ssh.Signer) { d.update(func(d *fakeSSHD) { d.password = "new" }) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			d := newFakeSSHD(t, "one\n")
			s := openTail(t, d)

			breakIt(d, newHostKey(t))
			d.dropConns()

			select {
			case <-s.supDone:
			case <-time.After(15 * time.Second):
				t.Fatal("the supervisor keeps retrying")
			}
		})
	}
}
