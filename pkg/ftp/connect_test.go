package ftp

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

// silentServer accepts connections and never says anything.
func silentServer(t *testing.T, addr string) int {
	t.Helper()

	l, err := net.Listen("tcp", addr) //nolint:noctx // test listener
	if err != nil {
		t.Skipf("cannot listen on %s: %v", addr, err)
	}

	t.Cleanup(func() { _ = l.Close() })

	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}

			t.Cleanup(func() { _ = c.Close() })
		}
	}()

	return l.Addr().(*net.TCPAddr).Port
}

func silentConfig(host string, port int, tlsMode string) Config {
	return Config{Host: host, Port: port, Username: "u", Password: "p", TLSMode: tlsMode, RemoteFilePath: "/x"}
}

func shortLoginTimeout(t *testing.T, d time.Duration) {
	t.Helper()

	old := loginTimeout
	loginTimeout = d

	t.Cleanup(func() { loginTimeout = old })
}

func TestConnectSilentServerTimesOut(t *testing.T) {
	shortLoginTimeout(t, 100*time.Millisecond)

	for _, mode := range []string{"none", "explicit", "implicit"} {
		port := silentServer(t, "127.0.0.1:0")

		if _, err := NewLister(silentConfig("127.0.0.1", port, mode)); !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("%s: err = %v, want a timeout", mode, err)
		}
	}
}

func TestNewStreamerCancelledWhileServerIsSilent(t *testing.T) {
	port := silentServer(t, "127.0.0.1:0")

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()

	if _, err := NewStreamer(ctx, silentConfig("127.0.0.1", port, "none")); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}

	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("cancelling took %s", d)
	}
}

func TestConnectIPv6(t *testing.T) {
	shortLoginTimeout(t, 100*time.Millisecond)

	port := silentServer(t, "[::1]:0")

	for _, host := range []string{"::1", "[::1]"} {
		// The timeout proves that the address was accepted and dialed.
		if _, err := NewLister(silentConfig(host, port, "none")); !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("%s: err = %v, want a timeout", host, err)
		}
	}
}

// Cancelling the context of the open must not close a connection that is open.
func TestConnectContextEndsWithTheLogin(t *testing.T) {
	shortLoginTimeout(t, 200*time.Millisecond)

	srv := newFakeFTP(t, []byte("line\n"))
	ctx, cancel := context.WithCancel(context.Background())

	client, err := connect(ctx, srv.config())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Quit() }()

	cancel()
	time.Sleep(300 * time.Millisecond) // past the login deadline too

	if _, err := client.FileSize(srv.config().RemoteFilePath); err != nil {
		t.Fatalf("connection is dead after the login: %v", err)
	}
}
