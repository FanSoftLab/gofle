package indexer

import (
	"errors"
	"fmt"
	"os"
)

// ErrExportOverSource is returned when an export would overwrite the log it reads.
var ErrExportOverSource = errors.New("cannot export a log over itself: choose another file")

// CreateExportFile creates or truncates path for an export of the log stored in
// sources. It compares files, not names, so links to the log are refused too.
func CreateExportFile(path string, sources ...string) (*os.File, error) {
	// No O_TRUNC: the log must still be intact when it turns out to be the target.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // the user chose the path; 0600 because exports copy log content
	if err != nil {
		return nil, fmt.Errorf("failed to create %s: %w", path, err)
	}

	info, err := f.Stat()
	if err == nil {
		for _, src := range sources {
			// Remote display paths do not exist locally and are skipped here.
			if si, serr := os.Stat(src); serr == nil && os.SameFile(info, si) {
				err = ErrExportOverSource
			}
		}
	}

	if err == nil && info.Mode().IsRegular() {
		err = f.Truncate(0)
	}

	if err != nil {
		_ = f.Close()
		return nil, err
	}

	return f, nil
}
