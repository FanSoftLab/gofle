package logging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogFileRotates(t *testing.T) {
	old := maxLogSize
	maxLogSize = 100

	t.Cleanup(func() { maxLogSize = old })

	path := filepath.Join(t.TempDir(), "gofle.log")

	a, err := openRotating(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()

	// A second process with the same file.
	b, err := openRotating(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	write := func(r *rotatingFile, s string) {
		t.Helper()

		if _, err := r.Write([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}

	first := strings.Repeat("1", 80)
	write(a, first)
	write(a, strings.Repeat("2", 30)) // rotates

	// b still has the old file; it must join the new one, not rotate it away.
	b.size = maxLogSize
	write(b, "3")

	now, _ := os.ReadFile(path)
	prev, _ := os.ReadFile(path + ".1")

	if string(prev) != first || string(now) != strings.Repeat("2", 30)+"3" {
		t.Fatalf("gofle.log = %q, gofle.log.1 = %q", now, prev)
	}
}
