package config

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ftpCertsFile is the FTPS certificate trust store (lines "host sha256hex"),
// shared by the GUI (app_remote.go resolveFTPCertStore) and the CLI.
const ftpCertsFile = "ftp_certs"

// FTPCertsPath returns the path to the FTPS certificate trust store. It must
// stay separate from KnownHostsPath: an FTPS line in known_hosts makes the SSH
// parser reject the whole file.
func (c *AppConfig) FTPCertsPath() string {
	return filepath.Join(c.configDir, ftpCertsFile)
}

// ftpCertLineRe matches a trust store line written by ftp.WriteCertTrust.
// OpenSSH known_hosts lines always have at least three fields.
var ftpCertLineRe = regexp.MustCompile(`^\S+\s+[0-9a-fA-F]{64}$`)

// moveFTPCertsOutOfKnownHosts repairs config dirs where older CLI builds
// pinned FTPS certificates in known_hosts: those lines move to ftp_certs
// (unless the host is already there) and known_hosts keeps only SSH lines.
func (c *AppConfig) moveFTPCertsOutOfKnownHosts() {
	khPath := c.KnownHostsPath()

	data, err := os.ReadFile(khPath) //nolint:gosec // path inside the config dir
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("cannot read known_hosts", "err", err)
		}

		return
	}

	var keep, moved []string

	for line := range strings.SplitSeq(strings.TrimRight(string(data), "\n"), "\n") {
		if ftpCertLineRe.MatchString(strings.TrimSpace(line)) {
			moved = append(moved, strings.TrimSpace(line))
			continue
		}

		keep = append(keep, line)
	}

	if len(moved) == 0 {
		return
	}

	certsPath := c.FTPCertsPath()
	existing, err := os.ReadFile(certsPath) //nolint:gosec // path inside the config dir
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("cannot read ftp_certs", "err", err)
		return
	}

	known := map[string]bool{}
	for line := range strings.SplitSeq(string(existing), "\n") {
		if f := strings.Fields(line); len(f) >= 2 {
			known[f[0]] = true
		}
	}

	out := strings.TrimRight(string(existing), "\n")
	for _, line := range moved {
		host := strings.Fields(line)[0]
		if known[host] {
			continue
		}

		known[host] = true
		if out != "" {
			out += "\n"
		}

		out += line
	}

	// Write ftp_certs first: if the known_hosts rewrite then fails, the pins
	// are in both files, never in neither.
	if err := writePrivateFile(certsPath, []byte(out+"\n")); err != nil {
		slog.Warn("cannot write ftp_certs", "err", err)
		return
	}

	rest := strings.Join(keep, "\n")
	if rest != "" {
		rest += "\n"
	}

	if err := writePrivateFile(khPath, []byte(rest)); err != nil {
		slog.Warn("cannot rewrite known_hosts", "err", err)
		return
	}

	slog.Info("moved FTPS certificate pins from known_hosts to ftp_certs", "count", len(moved))
}
