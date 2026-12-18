package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// legacyEncrypt produces a pre-"v2:" value exactly as older builds did:
// Argon2id(key, salt) + AES-GCM, hex without a prefix.
func legacyEncrypt(t *testing.T, key, salt, plain string) string {
	t.Helper()

	k := getOrCreateAESKey(key, salt)

	gcm, err := newGCM(k[:])
	if err != nil {
		t.Fatal(err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		t.Fatal(err)
	}

	return hex.EncodeToString(gcm.Seal(nonce, nonce, []byte(plain), nil))
}

func TestEncryptSecretWritesV2(t *testing.T) {
	cfg := &AppConfig{SecretKey: "k"}

	enc, err := cfg.EncryptSecret("pw")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(enc, secretV2Prefix) {
		t.Fatalf("ciphertext %q lacks %q prefix", enc, secretV2Prefix)
	}

	if got, err := cfg.DecryptSecret(enc); err != nil || got != "pw" {
		t.Fatalf("DecryptSecret = %q, %v", got, err)
	}
}

func TestDecryptSecretReadsLegacy(t *testing.T) {
	cfg := &AppConfig{SecretKey: "k"}
	legacy := legacyEncrypt(t, "k", "", "old-pw")

	if got, err := cfg.DecryptSecret(legacy); err != nil || got != "old-pw" {
		t.Fatalf("legacy DecryptSecret = %q, %v", got, err)
	}
}

func TestEncryptDecryptWithoutKeyFails(t *testing.T) {
	cfg := &AppConfig{}

	if _, err := cfg.EncryptSecret("x"); !errors.Is(err, errNoSecretKey) {
		t.Fatalf("EncryptSecret err = %v, want errNoSecretKey", err)
	}

	if _, err := cfg.DecryptSecret("v2:00"); !errors.Is(err, errNoSecretKey) {
		t.Fatalf("DecryptSecret err = %v, want errNoSecretKey", err)
	}
}

func TestMigrateLegacySecretsRewritesAsV2(t *testing.T) {
	dir := t.TempDir()
	cfg := &AppConfig{configDir: dir, SecretKey: "k"}
	cfg.RecentFiles = []RecentFileItem{{
		Path: "ssh://h:22/x", IsSSH: true,
		SSH: &SSHConfigSummary{
			Host: "h", Port: 22, AuthType: "password",
			Username: legacyEncrypt(t, "k", "", "u"),
			Password: legacyEncrypt(t, "k", "", "p"),
		},
	}}

	cfg.migrateLegacySecrets()

	s := cfg.RecentFiles[0].SSH
	if !strings.HasPrefix(s.Username, secretV2Prefix) || !strings.HasPrefix(s.Password, secretV2Prefix) {
		t.Fatalf("not migrated: %+v", s)
	}

	reloaded := &AppConfig{configDir: dir, SecretKey: "k"}
	reloaded.loadRecent()

	got := reloaded.GetRecentFiles()[0].SSH
	if got.Username != "u" || got.Password != "p" {
		t.Fatalf("after reload = %+v, want u/p", got)
	}
}

func TestSealKeepsStoredPasswordWhenBlank(t *testing.T) {
	cfg := &AppConfig{SecretKey: "k"}
	base := SSHConfigSummary{Host: "h", Port: 22, Username: "u", AuthType: "password"}

	withPw := base
	withPw.Password = "secret"
	prev := cfg.encryptSSHSecrets(&withPw)

	sealed := cfg.sealSSHSecrets(&base, prev)
	if got, _ := cfg.DecryptSecret(sealed.Password); got != "secret" {
		t.Fatalf("blank password did not keep the stored one: %q", got)
	}

	other := base
	other.Host = "other"

	if cfg.sealSSHSecrets(&other, prev).Password != "" {
		t.Fatal("password carried over to a different host")
	}
}

func TestDisablePasswordSavingStripsSecrets(t *testing.T) {
	cfg := &AppConfig{configDir: t.TempDir(), SecretKey: "k", DisablePasswordSaving: true}
	in := &SSHConfigSummary{Host: "h", Port: 22, Username: "u", AuthType: "password", Password: "p", KeyPassphrase: "kp"}

	if err := cfg.AddRecentFile("ssh://h:22/x", 0, true, in); err != nil {
		t.Fatal(err)
	}

	got := cfg.GetRecentFiles()[0].SSH
	if got.Password != "" || got.KeyPassphrase != "" || got.Username != "u" {
		t.Fatalf("stored %+v, want username only", got)
	}

	data, _ := os.ReadFile(filepath.Join(cfg.configDir, recentFile))
	if strings.Contains(string(data), `"password": "v2:`) {
		t.Fatal("password written to recent.json despite DisablePasswordSaving")
	}
}

func TestForgetStoredPasswords(t *testing.T) {
	cfg := &AppConfig{configDir: t.TempDir(), SecretKey: "k", SaveTabsExit: true}
	ssh := &SSHConfigSummary{Host: "h", Port: 22, Username: "u", AuthType: "password", Password: "p"}

	if err := cfg.AddRecentFile("ssh://h:22/x", 0, true, ssh); err != nil {
		t.Fatal(err)
	}

	if err := cfg.SaveSession(SavedSession{Tabs: []SavedTabItem{{ID: "t1", IsSSH: true, SSH: ssh}}}); err != nil {
		t.Fatal(err)
	}

	if err := cfg.ForgetStoredPasswords(); err != nil {
		t.Fatal(err)
	}

	if p := cfg.GetRecentFiles()[0].SSH.Password; p != "" {
		t.Fatalf("recent password = %q, want empty", p)
	}

	if p := cfg.GetSavedSession().Tabs[0].SSH.Password; p != "" {
		t.Fatalf("session password = %q, want empty", p)
	}
}

func TestWritePrivateFileTightensExisting(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f.json")
	if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := writePrivateFile(p, []byte("{}")); err != nil {
		t.Fatal(err)
	}

	if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}
}

func TestTightenConfigPermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cfg")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	f := filepath.Join(dir, recentFile)
	if err := os.WriteFile(f, []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}

	tightenConfigPermissions(dir)

	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode = %o, want 700", info.Mode().Perm())
	}

	if info, _ := os.Stat(f); info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode = %o, want 600", info.Mode().Perm())
	}
}

// fakeKeyStore is an in-memory OS credential store.
type fakeKeyStore struct {
	items       map[string]string
	unavailable bool
}

func newFakeKeyStore() *fakeKeyStore { return &fakeKeyStore{items: map[string]string{}} }

func (f *fakeKeyStore) Get(account string) (string, error) {
	if f.unavailable {
		return "", errKeyStoreUnavailable
	}

	v, ok := f.items[account]
	if !ok {
		return "", errKeyNotInStore
	}

	return v, nil
}

func (f *fakeKeyStore) Set(account, secret string) error {
	if f.unavailable {
		return errKeyStoreUnavailable
	}

	f.items[account] = secret

	return nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// A key in secret.key moves into the OS store; the file becomes the marker.
func TestInitSecretKeyMovesFileKeyToStore(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, secretKeyFile), []byte(`{"key":"abc","salt":"00"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	store := newFakeKeyStore()
	cfg := &AppConfig{configDir: dir, keyStore: store}

	if err := cfg.initSecretKey(); err != nil {
		t.Fatal(err)
	}

	if cfg.SecretKey != "abc" || store.items[cfg.keyringAccount()] != "abc" {
		t.Fatalf("key = %q, store = %v", cfg.SecretKey, store.items)
	}

	if fileExists(filepath.Join(dir, secretKeyFile)) || !fileExists(filepath.Join(dir, keyringMarkerFile)) {
		t.Fatal("secret.key not replaced by the marker")
	}

	// Next run reads it back from the store.
	next := &AppConfig{configDir: dir, keyStore: store}
	if err := next.initSecretKey(); err != nil || next.SecretKey != "abc" {
		t.Fatalf("second run key = %q, err = %v", next.SecretKey, err)
	}
}

// With the marker present and the store unreachable, no new key is made:
// that would orphan every stored password.
func TestInitSecretKeyUnreachableStoreDoesNotRegenerate(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, keyringMarkerFile), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	for name, store := range map[string]keyStore{
		"unavailable": &fakeKeyStore{unavailable: true},
		"disabled":    nil,
	} {
		cfg := &AppConfig{configDir: dir, keyStore: store}
		if err := cfg.initSecretKey(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if cfg.SecretKey != "" {
			t.Fatalf("%s: generated key %q, want none", name, cfg.SecretKey)
		}

		if fileExists(filepath.Join(dir, secretKeyFile)) {
			t.Fatalf("%s: wrote a new secret.key", name)
		}
	}
}

// Without the store, a stored password is kept on disk when a summary is
// saved again (no key = cannot re-encrypt, must not wipe).
func TestNoKeyKeepsStoredCiphertext(t *testing.T) {
	withKey := &AppConfig{configDir: t.TempDir(), SecretKey: "k"}
	ssh := &SSHConfigSummary{Host: "h", Port: 22, Username: "u", AuthType: "password", Password: "p"}

	if err := withKey.AddRecentFile("ssh://h:22/x", 0, true, ssh); err != nil {
		t.Fatal(err)
	}

	stored := withKey.RecentFiles[0].SSH.Password

	noKey := &AppConfig{configDir: withKey.configDir}
	noKey.loadRecent()

	if err := noKey.AddRecentFile("ssh://h:22/x", 0, true, ssh); err != nil {
		t.Fatal(err)
	}

	if got := noKey.RecentFiles[0].SSH.Password; got != stored {
		t.Fatalf("ciphertext changed without a key: %q -> %q", stored, got)
	}
}

// When the store and secret.key disagree, the key that decrypts the stored
// data wins and ends up in the store.
func TestResolveKeyConflictPicksDecryptingKey(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, secretKeyFile), []byte(`{"key":"file-key"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	store := newFakeKeyStore()
	cfg := &AppConfig{configDir: dir, keyStore: store}
	store.items[cfg.keyringAccount()] = "stale-key"

	if err := cfg.initSecretKey(); err != nil {
		t.Fatal(err)
	}

	enc, err := encryptV2("file-key", "p")
	if err != nil {
		t.Fatal(err)
	}

	cfg.RecentFiles = []RecentFileItem{{IsSSH: true, SSH: &SSHConfigSummary{Host: "h", Password: enc}}}
	cfg.resolveKeyConflict()

	if cfg.SecretKey != "file-key" || store.items[cfg.keyringAccount()] != "file-key" {
		t.Fatalf("key = %q, store = %q, want file-key", cfg.SecretKey, store.items[cfg.keyringAccount()])
	}

	if fileExists(filepath.Join(dir, secretKeyFile)) {
		t.Fatal("secret.key not retired after resolving")
	}
}

func TestRememberPasswordsSettingPersists(t *testing.T) {
	cfg := NewTestConfig(t)
	cfg.DisablePasswordSaving = true

	if err := cfg.persistSettings(); err != nil {
		t.Fatal(err)
	}

	reloaded := &AppConfig{configDir: cfg.configDir}
	reloaded.loadSettings()

	if !reloaded.DisablePasswordSaving {
		t.Fatal("remember_passwords=false not restored")
	}
}
