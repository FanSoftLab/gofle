package ssh

import (
	"context"
	"crypto/ed25519"
	"errors"
	"io"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestListingSizeIsLimited(t *testing.T) {
	old := maxListingBytes
	maxListingBytes = 100

	t.Cleanup(func() { maxListingBytes = old })

	noWait := func() error { t.Error("wait() would block: the command still writes"); return nil }

	if _, err := drainRemoteCommand(strings.NewReader(strings.Repeat("x", 101)), nil, noWait); !errors.Is(err, errListingTooLarge) {
		t.Fatalf("err = %v, want errListingTooLarge", err)
	}

	if out, err := drainRemoteCommand(strings.NewReader(strings.Repeat("x", 100)), nil, func() error { return nil }); err != nil || len(out) != 100 {
		t.Fatalf("listing at the limit: %d bytes, err = %v", len(out), err)
	}
}

func TestListingTimesOutOnDeadConnection(t *testing.T) {
	old := listTimeout
	listTimeout = 20 * time.Millisecond

	t.Cleanup(func() { listTimeout = old })

	r, w := io.Pipe()
	l := &Lister{stopCh: make(chan struct{})}
	l.newRemoteCommand = func(string) (io.Reader, io.Reader, func() error, func(), error) {
		return r, nil, func() error { return nil }, func() { _ = w.Close() }, nil
	}

	if _, err := l.ListDir(context.Background(), "/var/log"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
}

// The first truncate after a rotation can fail before any other failure.
func TestBackoffSleepWithoutFailures(t *testing.T) {
	s := &Streamer{reconnectBase: time.Millisecond, reconnectMax: time.Millisecond, stopCh: make(chan struct{})}

	fails := 0
	if !s.backoffSleep(&fails) {
		t.Fatal("backoffSleep reported a closed streamer")
	}
}

// A key accepted for an IPv6 server must be found again.
func TestKnownHostIPv6RoundTrip(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "known_hosts")

	check, err := newHostKeyCallback(path)
	if err != nil {
		t.Fatal(err)
	}

	for _, port := range []int{22, 2222} {
		addr := &net.TCPAddr{IP: net.IPv6loopback, Port: port}

		unknown, ok := errors.AsType[*HostKeyUnknownError](check(addr.String(), addr, key))
		if !ok {
			t.Fatalf("port %d: want HostKeyUnknownError", port)
		}

		if err := WriteKnownHost(path, unknown.Line); err != nil {
			t.Fatal(err)
		}

		if err := check(addr.String(), addr, key); err != nil {
			t.Fatalf("port %d: accepted key is rejected: %v", port, err)
		}
	}
}
