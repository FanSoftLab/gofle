package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"GoFLE/pkg/config"
	"GoFLE/pkg/remote"
)

func secretsTestApp(t *testing.T) *App {
	t.Helper()

	return &App{cfg: config.NewTestConfig(t), tabs: make(map[string]*TabState), hub: NewEventHub()}
}

func storedLogin() *config.SSHConfigSummary {
	return &config.SSHConfigSummary{
		Host: "example.com", Port: 22, Username: "alice", AuthType: "password",
		Password: "s3cret", RemoteFilePath: "/var/log/app.log", Protocol: "ssh",
	}
}

func TestRedactSummaryKeepsOriginal(t *testing.T) {
	orig := storedLogin()
	red := redactSummary(orig)

	if red.Password != "" || !red.HasPassword {
		t.Fatalf("redacted = %+v", red)
	}

	if orig.Password != "s3cret" {
		t.Fatal("redactSummary modified the live summary")
	}
}

// A connect request with a blank password gets the stored one server-side.
func TestFillRemoteConfigFromRecent(t *testing.T) {
	app := secretsTestApp(t)
	if err := app.cfg.AddRecentFile("ssh://example.com:22/var/log/app.log", 0, true, storedLogin()); err != nil {
		t.Fatal(err)
	}

	cfg := remote.Config{Protocol: "ssh", Host: "example.com", Port: 22, Username: "alice", AuthType: "password"}
	app.fillRemoteConfigSecrets(&cfg)

	if cfg.Password != "s3cret" {
		t.Fatalf("Password = %q, want stored one", cfg.Password)
	}

	other := remote.Config{Protocol: "ssh", Host: "example.com", Port: 22, Username: "mallory", AuthType: "password"}
	app.fillRemoteConfigSecrets(&other)

	if other.Password != "" {
		t.Fatal("password filled for a different user")
	}

	typed := remote.Config{Protocol: "ssh", Host: "example.com", Port: 22, Username: "alice", AuthType: "password", Password: "typed"}
	app.fillRemoteConfigSecrets(&typed)

	if typed.Password != "typed" {
		t.Fatal("a password the user typed was overwritten")
	}
}

// The frontend pushes redacted tabs; the live tab's password is what gets saved.
func TestSaveSessionFillsFromLiveTab(t *testing.T) {
	app := secretsTestApp(t)
	app.tabs["tab_1"] = &TabState{ID: "tab_1", IsSSH: true, SSHConfigSummary: storedLogin()}

	pushed := config.SavedSession{Tabs: []config.SavedTabItem{{
		ID: "tab_1", IsSSH: true, SSH: redactSummary(storedLogin()),
	}}}

	if err := app.SaveSession(pushed); err != nil {
		t.Fatal(err)
	}

	if got := app.cfg.GetSavedSession().Tabs[0].SSH.Password; got != "s3cret" {
		t.Fatalf("saved password = %q, want s3cret", got)
	}

	resp, err := app.GetSavedSession()
	if err != nil {
		t.Fatal(err)
	}

	if s := resp.Tabs[0].SSH; s.Password != "" || !s.HasPassword {
		t.Fatalf("GetSavedSession leaked or lost the password flag: %+v", s)
	}
}

func TestRememberPasswordsOffForgetsStored(t *testing.T) {
	app := secretsTestApp(t)
	if err := app.cfg.AddRecentFile("ssh://example.com:22/var/log/app.log", 0, true, storedLogin()); err != nil {
		t.Fatal(err)
	}

	if err := app.SaveAppSettings(map[string]any{"remember_passwords": false}); err != nil {
		t.Fatal(err)
	}

	if p := app.cfg.GetRecentFiles()[0].SSH.Password; p != "" {
		t.Fatalf("stored password survived remember_passwords=false: %q", p)
	}

	if v, _ := app.GetSettings(); v["remember_passwords"] != false {
		t.Fatalf("GetSettings remember_passwords = %v, want false", v["remember_passwords"])
	}
}

func TestCloseTabRemovesUpload(t *testing.T) {
	path, err := saveUpload(strings.NewReader("2026-01-01 INFO x\n"), "up.log")
	if err != nil {
		t.Fatal(err)
	}

	dir := filepath.Dir(path)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	app := secretsTestApp(t)

	stats, err := app.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := app.CloseTab(stats.TabID); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("upload dir still present after CloseTab: %v", err)
	}
}

func TestUploadDirOfIgnoresOtherPaths(t *testing.T) {
	for _, p := range []string{
		"/var/log/app.log",
		filepath.Join(t.TempDir(), "gofle-upload-x", "a.log"),
	} {
		if _, ok := uploadDirOf(p); ok {
			t.Errorf("uploadDirOf(%q) = true, want false", p)
		}
	}
}
