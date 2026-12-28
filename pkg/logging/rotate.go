package logging

import (
	"os"
	"sync"
)

// maxLogSize is the size at which gofle.log becomes gofle.log.1. A variable so
// that tests can lower it.
var maxLogSize int64 = 5 << 20

// rotatingFile appends to path and keeps one older file, path.1.
type rotatingFile struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int64
}

func openRotating(path string) (*rotatingFile, error) {
	r := &rotatingFile{path: path}

	return r, r.open()
}

func (r *rotatingFile) open() error {
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}

	r.f, r.size = f, 0
	if info, err := f.Stat(); err == nil {
		r.size = info.Size()
	}

	return nil
}

func (r *rotatingFile) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.size > 0 && r.size+int64(len(p)) > maxLogSize {
		r.rotate()
	}

	n, err := r.f.Write(p)
	r.size += int64(n)

	return n, err
}

// rotate starts a new file, or reopens the old one if it cannot be renamed.
func (r *rotatingFile) rotate() {
	info, err := r.f.Stat()
	if err != nil {
		return // closed
	}

	_ = r.f.Close() // first: Windows does not rename an open file

	// The other GoFLE process (GUI or CLI) may have rotated the file already.
	if now, err := os.Stat(r.path); err == nil && os.SameFile(info, now) {
		_ = os.Rename(r.path, r.path+".1")
	}

	_ = r.open()

	// The rename failed: count from zero, so that it is not retried on every line.
	if r.size >= maxLogSize {
		r.size = 0
	}
}

func (r *rotatingFile) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.f.Close()
}
