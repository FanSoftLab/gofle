package indexer

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// MaxDecompressedSize limits what one compressed log may unpack to, against zip
// bombs. A longer log is cut there and reported as truncated.
const MaxDecompressedSize = 10 << 30

// maxDecompressed is MaxDecompressedSize; tests lower it.
var maxDecompressed int64 = MaxDecompressedSize

// copyLimited copies up to maxDecompressed bytes and reports whether src has more.
func copyLimited(dst io.Writer, src io.Reader) (truncated bool, err error) {
	if _, err := io.CopyBuffer(dst, io.LimitReader(src, maxDecompressed), make([]byte, 1024*1024)); err != nil {
		return false, err
	}

	_, err = io.ReadFull(src, make([]byte, 1))
	if errors.Is(err, io.EOF) {
		return false, nil
	}

	return err == nil, err
}

// isGzipMagic reports whether the file starts with the gzip magic bytes
// (0x1f 0x8b).
func isGzipMagic(path string) (bool, error) {
	f, _, err := openRegular(path)
	if err != nil {
		return false, err
	}

	defer func() { _ = f.Close() }()

	var magic [2]byte
	if _, err := io.ReadFull(f, magic[:]); err != nil {
		return false, nil // empty or 1-byte file: definitely not gzip
	}

	return magic[0] == 0x1f && magic[1] == 0x8b, nil
}

// isLikelyTarByExtension reports whether the path suggests a tar archive.
func isLikelyTarByExtension(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".tar") ||
		strings.HasSuffix(lower, ".tar.gz") ||
		strings.HasSuffix(lower, ".tgz")
}

// tarHeaderEntry is one regular-file member seen during the tar header walk.
type tarHeaderEntry struct {
	name string
	size int64
}

// selectTarLog applies the log-file preference order over walked headers:
// the first .log member, else the largest member, else the first member.
// Returns nil when there are no regular-file members.
func selectTarLog(entries []tarHeaderEntry) *tarHeaderEntry {
	if len(entries) == 0 {
		return nil
	}

	for i := range entries {
		if strings.HasSuffix(strings.ToLower(entries[i].name), ".log") {
			return &entries[i]
		}
	}

	best := &entries[0]
	for i := 1; i < len(entries); i++ {
		if entries[i].size > best.size {
			best = &entries[i]
		}
	}

	return best
}

// extractTarFile writes the current tar member (already positioned at its
// payload) into destDir under its sanitized name and returns the written path and
// whether the member was cut at the size limit.
func extractTarFile(tr *tar.Reader, hdr *tar.Header, destDir string) (path string, truncated bool, err error) {
	safeName := filepath.Clean(hdr.Name)
	if strings.HasPrefix(safeName, "..") || filepath.IsAbs(safeName) {
		return "", false, fmt.Errorf("refusing to extract unsafe tar member %q", hdr.Name)
	}

	targetPath := filepath.Join(destDir, safeName)

	// Ensure target directory exists
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o750); err != nil {
		return "", false, fmt.Errorf("failed to create directory for %s: %w", targetPath, err)
	}

	// Create the file
	//nolint:gosec // G304: the member path is derived from the sanitized header name inside the caller-chosen temp dir
	outFile, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", false, fmt.Errorf("failed to create file %s: %w", targetPath, err)
	}

	if truncated, err = copyLimited(outFile, tr); err != nil {
		_ = outFile.Close()
		return "", false, fmt.Errorf("failed to extract %s: %w", hdr.Name, err)
	}

	if err := outFile.Close(); err != nil {
		return "", false, fmt.Errorf("failed to close extracted file %s: %w", targetPath, err)
	}

	return targetPath, truncated, nil
}

// EnsureDecompressed returns a path the byte-offset indexer can read.
//
// The index is a table of pread offsets, which is meaningless over a
// compressed stream — so a gzip file is transparently decompressed into a temp
// file and THAT path is returned. If the gzip file contains a tar archive,
// the archive is extracted and the path to the primary log file is returned.
// Non-gzip files pass through unchanged with a no-op cleanup. The caller owns
// cleanup and must invoke it when the indexed view is closed; it removes the
// temp file only for decompressed inputs. truncated reports that the log was
// longer than MaxDecompressedSize and its end is missing.
func EnsureDecompressed(path string) (indexedPath string, truncated bool, cleanup func(), err error) {
	gz, err := isGzipMagic(path)
	if err != nil {
		return "", false, nil, fmt.Errorf("failed to probe %s: %w", path, err)
	}

	if !gz {
		return path, false, func() {}, nil
	}

	// Open the gzip file
	src, err := os.Open(path) //nolint:gosec // user-provided path is intended
	if err != nil {
		return "", false, nil, fmt.Errorf("failed to open %s: %w", path, err)
	}

	defer func() { _ = src.Close() }()

	zr, err := gzip.NewReader(src)
	if err != nil {
		return "", false, nil, fmt.Errorf("failed to read gzip header of %s: %w", path, err)
	}

	// Check if this is a tar.gz by extension or by trying to read as tar
	isTar := isLikelyTarByExtension(path)

	if isTar {
		// Extract the primary log file to a temp directory
		tmpDir, err := os.MkdirTemp("", "gofle-tar-*")
		if err != nil {
			return "", false, nil, fmt.Errorf("failed to create temp directory for tar extraction: %w", err)
		}

		logFile, truncated, err := extractPrimaryTarLog(zr, path, tmpDir)
		if err != nil {
			_ = os.RemoveAll(tmpDir)
			return "", false, nil, err
		}

		return logFile, truncated, func() { _ = os.RemoveAll(tmpDir) }, nil
	}

	// Regular gzip file (not tar) - decompress to a single temp file
	tmp, err := os.CreateTemp("", "gofle-gz-*.log")
	if err != nil {
		return "", false, nil, fmt.Errorf("failed to create temp file for decompression: %w", err)
	}

	truncated, err = copyLimited(tmp, zr)
	if err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())

		return "", false, nil, fmt.Errorf("failed to decompress %s: %w", path, err)
	}

	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return "", false, nil, fmt.Errorf("failed to finalize decompressed file: %w", err)
	}

	return tmp.Name(), truncated, func() { _ = os.Remove(tmp.Name()) }, nil
}

// extractPrimaryTarLog picks and extracts the ONE log file to index from a
// tar.gz stream (G1). The old shape extracted EVERY regular member to disk and
// only then picked the best candidate — paying disk writes for members it
// would never read.
//
// The walk is single-inflate when it can be: under the same preference rule
// as before (first .log, else largest, else first), the first .log member is
// an unconditional winner, so it is extracted on the spot and the rest of the
// archive is never inflated. Only when no .log exists does the largest rule
// need all header sizes: the walk collects them (payloads discarded), and the
// chosen member is extracted from a fresh pass over the archive file — one
// extra inflate, still exactly one member written to disk.
func extractPrimaryTarLog(zr *gzip.Reader, srcPath, destDir string) (path string, truncated bool, err error) {
	tr := tar.NewReader(zr)

	var entries []tarHeaderEntry

	for {
		hdr, err := tr.Next()

		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return "", false, fmt.Errorf("failed to read tar entry: %w", err)
		}

		// Only regular files
		if hdr.Typeflag != tar.TypeReg {
			continue
		}

		safeName := filepath.Clean(hdr.Name)
		if strings.HasPrefix(safeName, "..") || filepath.IsAbs(safeName) {
			continue // Skip potentially dangerous paths (payload is skipped)
		}

		if strings.HasSuffix(strings.ToLower(safeName), ".log") {
			return extractTarFile(tr, hdr, destDir)
		}

		entries = append(entries, tarHeaderEntry{name: safeName, size: hdr.Size})
	}

	best := selectTarLog(entries)
	if best == nil {
		return "", false, errors.New("no regular files found in tar archive")
	}

	// Re-open and re-inflate the archive; extract only the chosen member.
	return extractNamedMember(srcPath, best.name, destDir)
}

// extractNamedMember re-opens the archive, inflates it, and extracts only the
// member whose sanitized name matches wantName.
func extractNamedMember(srcPath, wantName, destDir string) (path string, truncated bool, err error) {
	src, err := os.Open(srcPath) //nolint:gosec // user-provided path is intended
	if err != nil {
		return "", false, fmt.Errorf("failed to reopen %s for extraction: %w", srcPath, err)
	}
	defer func() { _ = src.Close() }()

	zr, err := gzip.NewReader(src)
	if err != nil {
		return "", false, fmt.Errorf("failed to re-read gzip header of %s: %w", srcPath, err)
	}

	tr := tar.NewReader(zr)

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return "", false, fmt.Errorf("tar member %q vanished between passes", wantName)
		}
		if err != nil {
			return "", false, fmt.Errorf("failed to read tar entry: %w", err)
		}

		if hdr.Typeflag != tar.TypeReg {
			continue
		}

		safeName := filepath.Clean(hdr.Name)
		if strings.HasPrefix(safeName, "..") || filepath.IsAbs(safeName) {
			continue
		}

		if safeName == wantName {
			return extractTarFile(tr, hdr, destDir)
		}
	}
}
