package config

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

// The master key that encrypts stored SSH/FTP credentials lives in the OS
// credential store when one is available (Secret Service / KWallet on Linux,
// Keychain on macOS, Credential Manager on Windows). secret.key on disk is the
// fallback for systems without one. Keeping the key out of the config
// directory means a copy of that directory (backup, sync, stolen disk) no
// longer carries everything needed to decrypt the passwords.
//
// Once the key has moved to the OS store, secret.key is replaced by the
// marker file secret.keyring. The marker tells a later run where the key is:
// if the OS store is then unreachable (e.g. the CLI over SSH, no D-Bus
// session), the run must NOT generate a new key, which would orphan every
// stored credential. It runs without a key instead: stored passwords are
// unavailable and are kept on disk untouched.

const (
	keyringService    = "gofle"
	keyringMarkerFile = "secret.keyring"
	// keyringEnv disables the OS credential store ("off", "0", "false", "no").
	keyringEnv = "GOFLE_KEYRING"
	// keyringTimeout bounds one OS store call: a locked store may show an
	// unlock prompt, and a broken D-Bus setup can hang.
	keyringTimeout = 10 * time.Second
)

var (
	errKeyStoreUnavailable = errors.New("OS credential store unavailable")
	errKeyNotInStore       = errors.New("key not found in OS credential store")
	// errNoSecretKey is returned by EncryptSecret/DecryptSecret when the
	// master key could not be loaded this run.
	errNoSecretKey = errors.New("credential encryption key is not available")
)

// keyStore is the OS credential store seen by the config layer.
type keyStore interface {
	Get(account string) (string, error)
	Set(account, secret string) error
}

// osKeyStore talks to the platform store through go-keyring, with a timeout.
type osKeyStore struct{}

func (osKeyStore) Get(account string) (string, error) {
	v, err := withKeyringTimeout(func() (string, error) { return keyring.Get(keyringService, account) })
	if errors.Is(err, keyring.ErrNotFound) {
		return "", errKeyNotInStore
	}

	return v, err
}

func (osKeyStore) Set(account, secret string) error {
	_, err := withKeyringTimeout(func() (string, error) { return "", keyring.Set(keyringService, account, secret) })
	return err
}

func withKeyringTimeout(call func() (string, error)) (string, error) {
	type result struct {
		v   string
		err error
	}

	ch := make(chan result, 1)

	go func() {
		v, err := call()
		ch <- result{v, err}
	}()

	select {
	case r := <-ch:
		if r.err != nil && !errors.Is(r.err, keyring.ErrNotFound) {
			return "", fmt.Errorf("%w: %w", errKeyStoreUnavailable, r.err)
		}

		return r.v, r.err
	case <-time.After(keyringTimeout):
		return "", fmt.Errorf("%w: timed out after %s", errKeyStoreUnavailable, keyringTimeout)
	}
}

// defaultKeyStore returns the OS store, or nil when it is disabled, absent, or
// the process is a test binary (tests must never touch the real store).
func defaultKeyStore() keyStore {
	if testing.Testing() {
		return nil
	}

	switch strings.ToLower(strings.TrimSpace(os.Getenv(keyringEnv))) {
	case "off", "0", "false", "no":
		return nil
	}

	if !sessionBusLikely() {
		return nil
	}

	return osKeyStore{}
}

// sessionBusLikely reports whether a D-Bus session bus can be reached without
// autolaunching one: godbus would otherwise run dbus-launch, which on a
// headless host spawns a stray daemon or hangs. macOS and Windows do not use
// D-Bus for their stores.
func sessionBusLikely() bool {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return true
	}

	if addr := os.Getenv("DBUS_SESSION_BUS_ADDRESS"); addr != "" && addr != "autolaunch:" {
		return true
	}

	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		if _, err := os.Stat(filepath.Join(dir, "bus")); err == nil { //nolint:gosec // the user's own XDG_RUNTIME_DIR
			return true
		}
	}

	return false
}

// keyringAccount names this config directory's key in the OS store, so two
// config directories (e.g. a portable copy) never share or clobber a key.
func (c *AppConfig) keyringAccount() string {
	dir := c.configDir
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}

	return "master-key:" + dir
}

func (c *AppConfig) keyringMarkerPath() string {
	return filepath.Join(c.configDir, keyringMarkerFile)
}

func (c *AppConfig) hasKeyringMarker() bool {
	_, err := os.Stat(c.keyringMarkerPath())
	return err == nil
}

// readSecretKeyFile returns the key stored in secret.key, or "" if the file is
// absent or empty. Read errors other than "not exist" are returned.
func (c *AppConfig) readSecretKeyFile() (string, error) {
	data, err := os.ReadFile(filepath.Join(c.configDir, secretKeyFile))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", secretKeyFile, err)
	}

	return parseSecretKeyData(data), nil
}

// initSecretKey loads the master key from the OS store or secret.key, and
// moves a file key into the OS store when one is available. It never
// generates a new key while the marker says the real one is in the OS store.
func (c *AppConfig) initSecretKey() error {
	store := c.keyStore
	marker := c.hasKeyringMarker()

	fileKey, err := c.readSecretKeyFile()
	if err != nil {
		return err
	}

	if store == nil {
		if fileKey == "" && marker {
			slog.Warn("credential key is in the OS credential store, which is disabled or unreachable; stored passwords are unavailable this run",
				"env", keyringEnv)

			return nil
		}

		return c.loadOrCreateSecretKey()
	}

	account := c.keyringAccount()

	ringKey, err := store.Get(account)

	switch {
	case err == nil && ringKey != "":
		c.SecretKey = ringKey
		if fileKey != "" && fileKey != ringKey {
			// Both exist and differ (a restored backup, or an older GoFLE
			// that wrote a new secret.key). Decide after the stored data is
			// loaded: whichever key decrypts it wins (resolveKeyConflict).
			c.altSecretKey = fileKey
			return nil
		}

		if fileKey != "" {
			c.retireSecretKeyFile()
		}

		return nil

	case errors.Is(err, errKeyNotInStore) && fileKey == "" && marker:
		// The key is in another store (say, KWallet instead of GNOME Keyring) or
		// was deleted. A new one would orphan the passwords stored with it.
		slog.Warn("credential key is missing from the OS credential store; stored passwords are unavailable this run. "+
			"If the key is lost, delete the marker file to start with a new one", "marker", c.keyringMarkerPath())

		return nil

	case errors.Is(err, errKeyNotInStore):
		if err := c.loadOrCreateSecretKey(); err != nil {
			return err
		}

		c.moveKeyToStore(store, account)

		return nil

	default:
		slog.Warn("OS credential store is unreachable; using secret.key", "err", err)

		if fileKey == "" && marker {
			slog.Warn("credential key is in the OS credential store; stored passwords are unavailable this run")
			return nil
		}

		return c.loadOrCreateSecretKey()
	}
}

// moveKeyToStore copies c.SecretKey into the OS store and, once it reads back
// intact, replaces secret.key with the marker. Any failure keeps the file.
func (c *AppConfig) moveKeyToStore(store keyStore, account string) {
	if err := store.Set(account, c.SecretKey); err != nil {
		slog.Warn("could not store credential key in the OS credential store; keeping secret.key", "err", err)
		return
	}

	if got, err := store.Get(account); err != nil || got != c.SecretKey {
		slog.Warn("OS credential store did not return the stored key; keeping secret.key", "err", err)
		return
	}

	c.retireSecretKeyFile()
}

// retireSecretKeyFile writes the marker, then removes secret.key. The order
// matters: a crash in between leaves both, which initSecretKey handles.
func (c *AppConfig) retireSecretKeyFile() {
	note := []byte("The key that encrypts stored GoFLE passwords is in the OS credential store\n" +
		"(service \"" + keyringService + "\", account \"" + c.keyringAccount() + "\").\n" +
		"Do not delete this file while passwords are stored.\n")

	if err := writePrivateFile(c.keyringMarkerPath(), note); err != nil {
		slog.Warn("could not write credential store marker; keeping secret.key", "err", err)
		return
	}

	if err := os.Remove(filepath.Join(c.configDir, secretKeyFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("could not remove secret.key after moving the key to the OS credential store", "err", err)
	}
}

// resolveKeyConflict runs after the stored data is loaded when the OS store
// and secret.key held different keys. The key that decrypts a stored secret
// wins; with nothing to test, the OS store key stays. The winner is written to
// the OS store and secret.key is retired.
func (c *AppConfig) resolveKeyConflict() {
	alt := c.altSecretKey
	if alt == "" {
		return
	}

	c.altSecretKey = ""

	sample := c.firstStoredSecret()
	if sample != "" {
		if _, err := c.DecryptSecret(sample); err != nil {
			current := c.SecretKey
			c.SecretKey = alt

			if _, altErr := c.DecryptSecret(sample); altErr != nil {
				c.SecretKey = current
				slog.Warn("neither the OS credential store key nor secret.key decrypts the stored passwords; keeping secret.key untouched")

				return
			}

			slog.Info("secret.key decrypts the stored passwords; replacing the key in the OS credential store")
		}
	}

	if c.keyStore != nil {
		c.moveKeyToStore(c.keyStore, c.keyringAccount())
	}
}

// firstStoredSecret returns any encrypted credential field on record.
func (c *AppConfig) firstStoredSecret() string {
	pick := func(s *SSHConfigSummary) string {
		if s == nil {
			return ""
		}

		for _, v := range []string{s.Password, s.KeyPassphrase, s.Username} {
			if v != "" {
				return v
			}
		}

		return ""
	}

	for i := range c.RecentFiles {
		if v := pick(c.RecentFiles[i].SSH); v != "" {
			return v
		}
	}

	if c.SavedSession != nil {
		for i := range c.SavedSession.Tabs {
			if v := pick(c.SavedSession.Tabs[i].SSH); v != "" {
				return v
			}
		}
	}

	return ""
}
