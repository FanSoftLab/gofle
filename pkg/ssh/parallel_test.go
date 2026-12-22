package ssh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// ddRemote emulates `dd if=... bs= skip= count=` and `cat` over content.
func ddRemote(content []byte, ddErr error) func(string) (io.Reader, io.Reader, func() error, func(), error) {
	return func(cmd string) (io.Reader, io.Reader, func() error, func(), error) {
		ok := func() error { return nil }

		if strings.HasPrefix(cmd, "cat ") {
			return bytes.NewReader(content), nil, ok, func() {}, nil
		}

		_, args, _ := strings.Cut(cmd, " bs=")

		var bs, skip, count int64
		if _, err := fmt.Sscanf(args, "%d skip=%d count=%d", &bs, &skip, &count); err != nil {
			return nil, nil, nil, nil, err
		}

		from := min(skip*bs, int64(len(content)))
		to := min(from+count*bs, int64(len(content)))

		data := content[from:to]
		if ddErr != nil {
			data = nil
		}

		return bytes.NewReader(data), nil, func() error { return ddErr }, func() {}, nil
	}
}

func parallelContent() []byte {
	var b bytes.Buffer
	for i := range 400_000 {
		fmt.Fprintf(&b, "line %08d\n", i)
	}

	return b.Bytes()
}

// Every range must land at its own offset: the workers used to share one file
// position (Seek + Write on the same descriptor), and a range starting inside a
// dd block was short by up to one block.
func TestInitialSyncParallelIsByteExact(t *testing.T) {
	content := parallelContent()
	s, f := newInitialSyncStreamer(t, &fakeRemote{})
	s.stallTimeout = 5 * time.Second
	s.remoteTotal = int64(len(content))
	s.newRemoteStream = ddRemote(content, nil)

	if err := s.initialSyncParallel(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(got, content) {
		t.Fatalf("parallel copy differs from the remote file (%d vs %d bytes)", len(got), len(content))
	}
}

// A remote without a usable dd must fall back to the single-stream copy.
func TestInitialSyncParallelFallsBackToSequential(t *testing.T) {
	content := parallelContent()
	s, f := newInitialSyncStreamer(t, &fakeRemote{})
	s.stallTimeout = 5 * time.Second
	s.remoteTotal = int64(len(content))
	s.newRemoteStream = ddRemote(content, errors.New("exited with status 127"))

	if err := s.initialSyncParallel(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(got, content) || s.Downloaded() != int64(len(content)) {
		t.Fatalf("fallback copy: %d bytes, Downloaded()=%d, want %d", len(got), s.Downloaded(), len(content))
	}
}
