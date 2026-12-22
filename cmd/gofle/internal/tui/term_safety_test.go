package tui

import (
	"os"
	"strings"
	"testing"

	"GoFLE/pkg/config"
	"GoFLE/pkg/ftp"
	"GoFLE/pkg/remote"
	"GoFLE/pkg/ssh"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// A log line must not be able to drive the terminal: no ESC may survive into
// the rendered segments, whatever sequence the line carries.
func TestWrapSegmentsDropsTerminalSequences(t *testing.T) {
	cases := map[string]string{
		"osc52 bel":     "a\x1b]52;c;ZXZpbA==\x07b",
		"osc52 st":      "a\x1b]52;c;ZXZpbA==\x1b\\b",
		"osc title":     "a\x1b]0;pwned\x07b",
		"osc8 link":     "a\x1b]8;;https://evil.example\x1b\\b\x1b]8;;\x1b\\",
		"dcs":           "a\x1bP+q544e\x1b\\b",
		"unterminated":  "a\x1b]52;c;ZXZpbA==",
		"csi soft rst":  "a\x1b[!pb",
		"bare esc":      "a\x1bb",
		"c1 csi":        "a\u009b31mb",
		"csi colour ok": "a\x1b[31mb",
	}

	for name, in := range cases {
		for _, wrap := range []bool{false, true} {
			for _, seg := range wrapSegmentsOpts(in, 80, nil, wrap, 0) {
				if strings.ContainsAny(seg, "\x1b\x07\u009b") {
					t.Errorf("%s (wrap=%v): control byte survived in %q", name, wrap, seg)
				}

				if !strings.HasPrefix(seg, "a") {
					t.Errorf("%s (wrap=%v): text lost: %q", name, wrap, seg)
				}
			}
		}
	}
}

// Names in a remote listing come from the server.
func TestRemoteBrowseViewSanitizesNames(t *testing.T) {
	m := newTestModel(t, []string{"x"})
	m.remoteEntries = []remote.DirEntry{{Name: "evil\x1b]52;c;ZXZpbA==\x07.log", Path: "/evil.log"}}
	m.remoteBrowseErr = "server said \x1b]0;pwned\x07"

	out := m.remoteBrowseView()
	if strings.Contains(out, "\x1b]") || strings.Contains(out, "\x07") {
		t.Fatalf("escape sequence reached the frame: %q", out)
	}
}

func TestSafeTextAndTruncateRunes(t *testing.T) {
	if got := safeText("a\x1b[2Jb\u202Ec\td"); got != "a[2Jbc d" {
		t.Fatalf("safeText = %q", got)
	}

	if got := truncateRunes("журнал-подій-сервера-1", 8); got != "журнал-…" {
		t.Fatalf("truncateRunes = %q", got)
	}
}

// Pressing y on the host-key prompt while opening a file must pin the key;
// before, only the browse branch did, so the open re-prompted forever.
func TestHostTrustOnOpenPinsKey(t *testing.T) {
	m := newTestModel(t, []string{"x"})
	m.cfg = config.NewTestConfig(t)

	m.remoteForm = make([]textinput.Model, 8)
	for i := range m.remoteForm {
		m.remoteForm[i] = textinput.New()
	}

	line := "example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
	m.remoteHostPrompt = trustPromptFor(&ssh.HostKeyUnknownError{Host: "example.com", Fingerprint: "SHA256:x", Line: line})
	m.remoteAfterTrustOpen = true

	if _, cmd := m.remoteHostTrustKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")}); cmd == nil {
		t.Fatal("expected the open to be re-run")
	}

	data, err := os.ReadFile(m.cfg.KnownHostsPath())
	if err != nil || !strings.Contains(string(data), line) {
		t.Fatalf("known_hosts = %q, err = %v; want the trusted line", data, err)
	}
}

// A desktop preset has no search text and may have a relative range.
func TestApplyDesktopPreset(t *testing.T) {
	m := newTestModel(t, []string{"a", "b", "c", "d", "e"})
	m.query, m.secondaryQuery = "keep", "too"
	m.searchOpts.IsRegex = true

	m.applyPreset(config.SearchPreset{Name: "p", Levels: []string{"ERROR"}, RangeMode: "last_n", LastN: 2})

	if m.query != "keep" || m.secondaryQuery != "too" || !m.searchOpts.IsRegex {
		t.Errorf("search changed: %q, %q, regex %v", m.query, m.secondaryQuery, m.searchOpts.IsRegex)
	}
	if m.advLineStart != 3 || m.advLineEnd != 0 || len(m.advLevels) != 1 {
		t.Errorf("range = %d-%d, levels = %v; want 3-0, [ERROR]", m.advLineStart, m.advLineEnd, m.advLevels)
	}

	m.top = 1
	m.applyPreset(config.SearchPreset{Name: "p", RangeMode: "from_cursor"})
	if m.advLineStart != 1 {
		t.Errorf("from_cursor start = %d, want 1", m.advLineStart)
	}
}

// Preset names can come from `gofle presets import`.
func TestPresetListSanitizesNames(t *testing.T) {
	m := newTestModel(t, []string{"x"})
	m.presetList = []config.SearchPreset{{Name: "p\x1b]0;pwned\x07"}}

	if out := m.presetView(); strings.Contains(out, "\x1b]") || strings.Contains(out, "\x07") {
		t.Fatalf("escape sequence reached the frame: %q", out)
	}
}

// An unknown FTPS certificate gets the same prompt; y pins it in ftp_certs,
// never in known_hosts (an FTPS line there breaks every SSH connection).
func TestFTPCertTrustPinsInFTPCerts(t *testing.T) {
	m := newTestModel(t, []string{"x"})
	m.cfg = config.NewTestConfig(t)

	m.remoteForm = make([]textinput.Model, 8)
	for i := range m.remoteForm {
		m.remoteForm[i] = textinput.New()
	}

	fp := strings.Repeat("ab", 32)
	line := "[ftp.example]:21 " + fp
	m.applyRemoteListed(remoteListedMsg{err: &ftp.CertUnknownError{Host: "[ftp.example]:21", Fingerprint: fp, Line: line}})

	if m.remoteHostPrompt == nil || !m.remoteHostPrompt.FTP {
		t.Fatalf("prompt = %+v, want an FTPS trust prompt", m.remoteHostPrompt)
	}

	if !strings.Contains(m.remoteFormView(), "FTPS certificate") {
		t.Fatal("prompt is not shown on the form")
	}

	if !strings.Contains(m.remoteBrowseView(), "FTPS certificate") {
		t.Fatal("prompt is not shown in the browser")
	}

	if _, cmd := m.remoteHostTrustKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")}); cmd == nil {
		t.Fatal("expected the listing to be re-run")
	}

	data, err := os.ReadFile(m.cfg.FTPCertsPath())
	if err != nil || !strings.Contains(string(data), line) {
		t.Fatalf("ftp_certs = %q, err = %v; want the pinned line", data, err)
	}

	if _, err := os.Stat(m.cfg.KnownHostsPath()); err == nil {
		t.Fatal("known_hosts must not be written for FTPS")
	}
}

// "Remember passwords: n" in the TUI settings stops saving passwords and
// deletes the stored ones, as the GUI setting does.
func TestSettingsRememberPasswordsOffForgets(t *testing.T) {
	m := newTestModel(t, []string{"x"})
	m.cfg = config.NewTestConfig(t)

	sum := &config.SSHConfigSummary{Host: "h", Port: 22, Username: "u", AuthType: "password", Password: "p"}
	if err := m.cfg.AddRecentFile("ssh://h:22/x", 0, true, sum); err != nil {
		t.Fatal(err)
	}

	m.fillSettingsForm()
	if got := m.settingsForm[setFieldRememberPw].Value(); got != "y" {
		t.Fatalf("remember passwords = %q, want y", got)
	}

	m.settingsForm[setFieldRememberPw].SetValue("n")
	if err := m.applySettingsForm(); err != nil {
		t.Fatal(err)
	}

	if !m.cfg.DisablePasswordSaving {
		t.Fatal("DisablePasswordSaving not set")
	}

	if p := m.cfg.GetRecentFiles()[0].SSH.Password; p != "" {
		t.Fatalf("stored password = %q, want it deleted", p)
	}
}
