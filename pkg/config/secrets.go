package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// Credential ciphertext formats:
//
//	"v2:<hex(nonce|ciphertext)>"  AES-256-GCM, key = HKDF-SHA256(master key).
//	"<hex(nonce|ciphertext)>"     legacy: key = Argon2id(master key, empty salt).
//
// The master key is 32 random bytes, so a slow password KDF adds nothing but
// startup cost (64 MiB, several hundred ms); HKDF only separates the key's
// purpose. Legacy values still decrypt and are rewritten as v2 on load
// (migrateLegacySecrets). GoFLE builds older than v2 cannot read v2 values.
const (
	secretV2Prefix = "v2:"
	secretV2Info   = "gofle stored credentials v2" //nolint:gosec // HKDF label, not a secret
)

func v2AESKey(master string) ([]byte, error) {
	return hkdf.Key(sha256.New, []byte(master), nil, secretV2Info, 32)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize GCM: %w", err)
	}

	return gcm, nil
}

func encryptV2(master, plainText string) (string, error) {
	key, err := v2AESKey(master)
	if err != nil {
		return "", fmt.Errorf("encrypt: %w", err)
	}

	gcm, err := newGCM(key)
	if err != nil {
		return "", fmt.Errorf("encrypt: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("encrypt: failed to generate nonce: %w", err)
	}

	return secretV2Prefix + hex.EncodeToString(gcm.Seal(nonce, nonce, []byte(plainText), nil)), nil
}

func decryptWithKey(key []byte, encryptedHex string) (string, error) {
	data, err := hex.DecodeString(encryptedHex)
	if err != nil {
		return "", fmt.Errorf("decrypt: failed to decode hex: %w", err)
	}

	gcm, err := newGCM(key)
	if err != nil {
		return "", fmt.Errorf("decrypt: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", errors.New("decrypt: ciphertext too short")
	}

	plaintext, err := gcm.Open(nil, data[:nonceSize], data[nonceSize:], nil)
	if err != nil {
		// Authenticated decryption: the value was tampered with or the key
		// does not match.
		return "", fmt.Errorf("decrypt: failed to authenticate ciphertext: %w", err)
	}

	return string(plaintext), nil
}

func isLegacyCiphertext(v string) bool {
	return v != "" && !strings.HasPrefix(v, secretV2Prefix)
}

// parseSecretKeyData reads secret.key contents: the JSON form {"key": ...}
// or a legacy raw key. Other JSON (no "key") yields "".
func parseSecretKeyData(data []byte) string {
	var skd secretKeyData
	if json.Unmarshal(data, &skd) == nil {
		return skd.Key
	}

	k := strings.TrimSpace(string(data))
	if strings.HasPrefix(k, "{") {
		return ""
	}

	return k
}

// writePrivateFile replaces path with data, mode 0600, through a temp file and
// a rename: a crash or a full disk leaves the old file intact, which matters
// most for secret.key. A symlinked config file keeps its link.
func writePrivateFile(path string, data []byte) error {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp") // created 0600
	if err != nil {
		return err
	}

	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}

	if cerr := tmp.Close(); err == nil {
		err = cerr
	}

	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}

	if err != nil {
		_ = os.Remove(tmp.Name())
	}

	return err
}

// tightenConfigPermissions sets the config dir to 0700 and its regular files
// to 0600. Errors are logged, not fatal: a read-only or foreign-owned file
// must not stop the app from starting.
func tightenConfigPermissions(dir string) {
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // a directory needs the x bit
		slog.Warn("could not restrict config dir permissions", "dir", dir, "err", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}

		info, err := e.Info()
		if err != nil || info.Mode().Perm()&0o077 == 0 {
			continue
		}

		p := filepath.Join(dir, e.Name())
		if err := os.Chmod(p, 0o600); err != nil {
			slog.Warn("could not restrict config file permissions", "file", p, "err", err)
		}
	}
}

// migrateLegacySecrets rewrites legacy (Argon2id, pre-"v2:") credential
// ciphertext as v2 and persists the files that changed. Values that do not
// decrypt are left as they are.
func (c *AppConfig) migrateLegacySecrets() {
	if c.SecretKey == "" {
		return
	}

	upgrade := func(s *SSHConfigSummary) bool {
		if s == nil {
			return false
		}

		changed := false

		for _, f := range []*string{&s.Username, &s.Password, &s.KeyPassphrase} {
			if !isLegacyCiphertext(*f) {
				continue
			}

			plain, err := c.DecryptSecret(*f)
			if err != nil {
				continue
			}

			enc, err := c.EncryptSecret(plain)
			if err != nil {
				continue
			}

			*f = enc
			changed = true
		}

		return changed
	}

	recentChanged := false

	for i := range c.RecentFiles {
		if upgrade(c.RecentFiles[i].SSH) {
			recentChanged = true
		}
	}

	if recentChanged {
		c.recentFileCacheValid = false
		if err := c.persistRecent(); err != nil {
			slog.Warn("failed to persist re-encrypted recent list", "err", err)
		}
	}

	sessionChanged := false

	if c.SavedSession != nil {
		for i := range c.SavedSession.Tabs {
			if upgrade(c.SavedSession.Tabs[i].SSH) {
				sessionChanged = true
			}
		}
	}

	if sessionChanged {
		if err := c.persistSavedSession(); err != nil {
			slog.Warn("failed to persist re-encrypted session", "err", err)
		}
	}
}

// IsTLSDowngrade reports whether an FTP login stored for an encrypted connection
// is about to be used without TLS, which would send the password in clear text.
func IsTLSDowngrade(protocol, storedMode, wantedMode string) bool {
	return normProtocol(protocol) == "ftp" && wantedMode == "none" && storedMode != "none"
}

// sameEndpoint reports whether the stored secrets of b may stand in for the
// missing ones of a. Usernames are compared by
// the caller when it can decrypt them.
func sameEndpoint(a, b *SSHConfigSummary) bool {
	if a == nil || b == nil {
		return false
	}

	return strings.EqualFold(a.Host, b.Host) &&
		a.Port == b.Port &&
		normProtocol(a.Protocol) == normProtocol(b.Protocol) &&
		a.AuthType == b.AuthType &&
		a.KeyPath == b.KeyPath &&
		!IsTLSDowngrade(a.Protocol, b.TLSMode, a.TLSMode)
}

func normProtocol(p string) string {
	if p == "" {
		return "ssh"
	}

	return strings.ToLower(p)
}

// sealSSHSecrets turns a plaintext summary into its at-rest form: passwords
// are dropped when saving is disabled, the rest is encrypted, and a field that
// ends up blank (no plaintext, or no key this run) keeps the ciphertext of
// prev when prev is the same endpoint. That carry-over is what keeps a stored
// password when the frontend sends a summary without it.
func (c *AppConfig) sealSSHSecrets(s, prev *SSHConfigSummary) *SSHConfigSummary {
	if s == nil {
		return nil
	}

	plain := *s
	if c.DisablePasswordSaving {
		plain.Password = ""
		plain.KeyPassphrase = ""
	}

	enc := c.encryptSSHSecrets(&plain)
	if !sameEndpoint(s, prev) {
		return enc
	}

	if enc.Username == "" {
		enc.Username = prev.Username
	}

	if !c.DisablePasswordSaving {
		if enc.Password == "" {
			enc.Password = prev.Password
		}

		if enc.KeyPassphrase == "" {
			enc.KeyPassphrase = prev.KeyPassphrase
		}
	}

	return enc
}

// ForgetStoredPasswords removes every stored password and key passphrase from
// the recent list and the saved session (usernames and hosts stay) and
// persists both.
func (c *AppConfig) ForgetStoredPasswords() error {
	c.Mu.Lock()
	defer c.Mu.Unlock()

	c.syncRecent()

	strip := func(s *SSHConfigSummary) {
		if s != nil {
			s.Password = ""
			s.KeyPassphrase = ""
		}
	}

	for i := range c.RecentFiles {
		strip(c.RecentFiles[i].SSH)
	}

	c.recentFileCacheValid = false

	var errs []error
	if err := c.persistRecent(); err != nil {
		errs = append(errs, err)
	}

	if c.SavedSession != nil {
		for i := range c.SavedSession.Tabs {
			strip(c.SavedSession.Tabs[i].SSH)
		}

		if err := c.persistSavedSession(); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}
