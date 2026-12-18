package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMoveFTPCertsOutOfKnownHosts(t *testing.T) {
	dir := t.TempDir()
	c := &AppConfig{configDir: dir}

	sshLine := "[ssh.example]:22 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
	ftpA := "[ftp.example]:21 " + strings.Repeat("ab", 32)
	ftpB := "[old.example]:21 " + strings.Repeat("cd", 32)
	pinned := "[old.example]:21 " + strings.Repeat("ef", 32)

	writeFile(t, filepath.Join(dir, "known_hosts"), sshLine+"\n"+ftpA+"\n"+ftpB+"\n")
	writeFile(t, filepath.Join(dir, ftpCertsFile), pinned+"\n")

	c.moveFTPCertsOutOfKnownHosts()

	if got := readFile(t, c.KnownHostsPath()); got != sshLine+"\n" {
		t.Fatalf("known_hosts = %q, want only the ssh line", got)
	}

	// The existing pin for old.example wins over the stray line.
	if got := readFile(t, c.FTPCertsPath()); got != pinned+"\n"+ftpA+"\n" {
		t.Fatalf("ftp_certs = %q", got)
	}

	// Nothing to move: files stay as they are.
	c.moveFTPCertsOutOfKnownHosts()
	if got := readFile(t, c.KnownHostsPath()); got != sshLine+"\n" {
		t.Fatalf("second run changed known_hosts: %q", got)
	}
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
