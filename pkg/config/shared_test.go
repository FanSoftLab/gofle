package config

import (
	"os"
	"path/filepath"
	"testing"
)

// twoProcesses returns two configs on one directory, like the GUI and the CLI.
func twoProcesses(t *testing.T) (gui, cli *AppConfig, reload func() *AppConfig) {
	t.Helper()

	home := t.TempDir()
	for _, v := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(v, home)
	}

	reload = func() *AppConfig {
		c, err := LoadConfig()
		if err != nil {
			t.Fatal(err)
		}

		return c
	}

	return reload(), reload(), reload
}

func TestTwoProcessesKeepEachOthersRecentAndHistory(t *testing.T) {
	gui, cli, reload := twoProcesses(t)

	must := func(err error) {
		t.Helper()

		if err != nil {
			t.Fatal(err)
		}
	}

	must(cli.AddRecentFile("/cli.log", 1, false, nil))
	must(cli.AddInputHistory("search", "from cli"))
	must(gui.Save())
	must(gui.AddRecentFile("/gui.log", 1, false, nil))
	must(gui.AddInputHistory("search", "from gui"))
	must(cli.Save())

	c := reload()
	if len(c.RecentFiles) != 2 || c.RecentFiles[0].Path != "/gui.log" || c.RecentFiles[1].Path != "/cli.log" {
		t.Errorf("recent = %+v", c.RecentFiles)
	}

	if h := c.GetInputHistory("search"); len(h) != 2 || h[0] != "from gui" || h[1] != "from cli" {
		t.Errorf("history = %q", h)
	}
}

func TestTwoProcessesKeepEachOthersSettings(t *testing.T) {
	gui, cli, reload := twoProcesses(t)

	cli.CLIMouse = false
	if err := cli.Save(); err != nil {
		t.Fatal(err)
	}

	gui.LogFontSize = 18
	// Twice: the second save must not take the stale value for a change.
	for range 2 {
		if err := gui.Save(); err != nil {
			t.Fatal(err)
		}
	}

	if c := reload(); c.CLIMouse || c.LogFontSize != 18 {
		t.Fatalf("cli_mouse = %v, log_font_size = %d; want false, 18", c.CLIMouse, c.LogFontSize)
	}
}

func TestInitSecretKeyMissingFromStoreDoesNotRegenerate(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, keyringMarkerFile), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	store := newFakeKeyStore()

	cfg := &AppConfig{configDir: dir, keyStore: store}
	if err := cfg.initSecretKey(); err != nil {
		t.Fatal(err)
	}

	if cfg.SecretKey != "" || len(store.items) != 0 || fileExists(filepath.Join(dir, secretKeyFile)) {
		t.Fatalf("a new key was made: %q, store = %v", cfg.SecretKey, store.items)
	}
}

func TestStoredPasswordIsNotCarriedToPlainFTP(t *testing.T) {
	c := &AppConfig{configDir: t.TempDir(), SecretKey: "k"}
	stored := SSHConfigSummary{Host: "h", Port: 21, Username: "u", Password: "p", Protocol: "ftp", TLSMode: "explicit"}
	prev := c.sealSSHSecrets(&stored, nil)

	next := stored
	next.Password = ""

	if got := c.sealSSHSecrets(&next, prev); got.Password == "" {
		t.Error("the password was lost with the same TLS mode")
	}

	next.TLSMode = "none"
	if got := c.sealSSHSecrets(&next, prev); got.Password != "" {
		t.Error("the FTPS password was stored for plain FTP")
	}
}
