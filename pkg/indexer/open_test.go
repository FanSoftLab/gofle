package indexer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, s string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func appendTo(t *testing.T, path, s string) {
	t.Helper()

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}

func TestOpensFilesOutsideHome(t *testing.T) {
	const path = "/etc/hosts" // outside home, cwd, temp and /var/log
	if _, err := os.Stat(path); err != nil {
		t.Skip("no " + path)
	}

	idx, err := NewFileIndexer(path)
	if err != nil {
		t.Fatal(err)
	}

	_ = idx.Close()
}

func TestRefusesNonRegularFiles(t *testing.T) {
	for _, path := range []string{t.TempDir(), os.DevNull} {
		if _, err := NewFileIndexer(path); !errors.Is(err, ErrNotRegularFile) {
			t.Errorf("NewFileIndexer(%s) = %v, want ErrNotRegularFile", path, err)
		}

		if _, _, _, err := EnsureDecompressed(path); !errors.Is(err, ErrNotRegularFile) {
			t.Errorf("EnsureDecompressed(%s) = %v, want ErrNotRegularFile", path, err)
		}
	}
}

// logrotate renames the log and creates a new one under the same name.
func TestFollowsRenamedLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	write(t, path, "old 1\n")

	idx, err := NewFileIndexer(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = idx.Close() }()

	check := func(step string, rebuilt bool, want ...string) {
		t.Helper()

		if _, err := idx.UpdateIndex(); err != nil {
			t.Fatalf("%s: %v", step, err)
		}

		if got := idx.TakeRebuiltFlag(); got != rebuilt {
			t.Errorf("%s: rebuilt = %v, want %v", step, got, rebuilt)
		}

		items, err := idx.GetLines(0, 100)
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}

		got := make([]string, 0, len(items))
		for _, it := range items {
			got = append(got, it.Content)
		}

		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s: lines %q, want %q", step, got, want)
		}
	}

	if err := os.Rename(path, path+".1"); err != nil {
		t.Fatal(err)
	}

	check("name missing", false, "old 1")

	write(t, path, "")
	appendTo(t, path+".1", "old 2\n")
	check("new file empty, writer still on the old one", false, "old 1", "old 2")

	// Longer than the old file: the size alone would look like growth.
	appendTo(t, path, "new 1\nnew 2\nnew 3\n")
	check("new file in use", true, "new 1", "new 2", "new 3")

	appendTo(t, path, "new 4\n")
	check("append to the new file", false, "new 1", "new 2", "new 3", "new 4")
}

func TestReportsTruncatedDecompression(t *testing.T) {
	defer func(old int64) { maxDecompressed = old }(maxDecompressed)

	const content = "0123456789\nabcdefghij\n"

	for name, path := range map[string]string{
		"gz":     writeGzFixture(t, content),
		"tar.gz": writeTarGzFixture(t, map[string]string{"app.log": content}, "a.tar.gz"),
	} {
		for limit, want := range map[int64]bool{int64(len(content)): false, int64(len(content)) - 1: true} {
			maxDecompressed = limit

			out, truncated, cleanup, err := EnsureDecompressed(path)
			if err != nil {
				t.Fatal(err)
			}

			info, err := os.Stat(out)
			if err != nil {
				t.Fatal(err)
			}

			if truncated != want || info.Size() != limit {
				t.Errorf("%s, limit %d: truncated=%v size=%d", name, limit, truncated, info.Size())
			}

			cleanup()
		}
	}
}
