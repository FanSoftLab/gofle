package main

import (
	"strings"

	"GoFLE/pkg/config"
	"GoFLE/pkg/remote"
)

// Stored passwords and key passphrases never leave the backend. Every summary
// sent to the frontend (tab stats, recent list, saved session) goes through
// redactSummary, which blanks them and sets HasPassword / HasKeyPassphrase.
// When the frontend later connects with a blank secret, fillStoredSecrets
// looks it up server-side: in the live tabs, the saved session and the recent
// list. A page that is compromised, or a web client, can then use a stored
// login but cannot read it.

// redactSummary returns a copy of s without its secrets. s is not modified:
// the live tab keeps the plaintext it needs for reconnects.
func redactSummary(s *config.SSHConfigSummary) *config.SSHConfigSummary {
	if s == nil {
		return nil
	}

	cp := *s
	cp.HasPassword = s.Password != "" || s.HasPassword
	cp.HasKeyPassphrase = s.KeyPassphrase != "" || s.HasKeyPassphrase
	cp.Password = ""
	cp.KeyPassphrase = ""

	return &cp
}

// secretTarget is the part of a connection request that identifies a login,
// with pointers to the secrets to fill.
type secretTarget struct {
	protocol, host, username, authType, keyPath, tlsMode string
	port                                                 int
	password, keyPassphrase                              *string
}

func (t secretTarget) needs() (pw, pp bool) {
	pw = *t.password == "" && t.authType != "key"
	pp = *t.keyPassphrase == "" && t.authType == "key"

	return pw, pp
}

func (t secretTarget) matches(s *config.SSHConfigSummary) bool {
	if s == nil {
		return false
	}

	return strings.EqualFold(s.Host, t.host) &&
		s.Port == t.port &&
		protoOrSSH(s.Protocol) == protoOrSSH(t.protocol) &&
		s.Username == t.username &&
		s.AuthType == t.authType &&
		s.KeyPath == t.keyPath &&
		!config.IsTLSDowngrade(t.protocol, s.TLSMode, t.tlsMode)
}

func protoOrSSH(p string) string {
	if p == "" {
		return remote.ProtocolSSH
	}

	return strings.ToLower(p)
}

// take copies the missing secrets from s and reports whether none is missing.
func (t secretTarget) take(s *config.SSHConfigSummary) bool {
	if pw, _ := t.needs(); pw && s.Password != "" {
		*t.password = s.Password
	}

	if _, pp := t.needs(); pp && s.KeyPassphrase != "" {
		*t.keyPassphrase = s.KeyPassphrase
	}

	pw, pp := t.needs()

	return !pw && !pp
}

// fillStoredSecrets fills blank secrets of t from the stored logins. tabID,
// when set, is tried first (restore and session save know their tab).
func (a *App) fillStoredSecrets(t secretTarget, tabID string) {
	if pw, pp := t.needs(); !pw && !pp {
		return
	}

	var candidates []*config.SSHConfigSummary

	a.mu.RLock()
	if tab, ok := a.tabs[tabID]; ok && tabID != "" {
		candidates = append(candidates, tab.SSHConfigSummary)
	}

	for _, tab := range a.tabs {
		candidates = append(candidates, tab.SSHConfigSummary)
	}
	a.mu.RUnlock()

	session := a.cfg.GetSavedSession()
	for _, item := range session.Tabs {
		if item.ID == tabID && tabID != "" {
			candidates = append([]*config.SSHConfigSummary{item.SSH}, candidates...)
		} else {
			candidates = append(candidates, item.SSH)
		}
	}

	for _, item := range a.cfg.GetRecentFiles() {
		candidates = append(candidates, item.SSH)
	}

	for _, c := range candidates {
		if t.matches(c) && t.take(c) {
			return
		}
	}
}

func (a *App) fillSSHConfigSecrets(c *SSHConfig) {
	a.fillStoredSecrets(secretTarget{
		protocol: remote.ProtocolSSH, host: c.Host, port: c.Port, username: c.Username,
		authType: c.AuthType, keyPath: c.KeyPath, password: &c.Password, keyPassphrase: &c.KeyPassphrase,
	}, "")
}

func (a *App) fillRemoteConfigSecrets(c *remote.Config) {
	a.fillStoredSecrets(secretTarget{
		protocol: c.Protocol, tlsMode: c.TLSMode, host: c.Host, port: c.Port, username: c.Username,
		authType: c.AuthType, keyPath: c.KeyPath, password: &c.Password, keyPassphrase: &c.KeyPassphrase,
	}, "")
}

func (a *App) fillSummarySecrets(s *config.SSHConfigSummary, tabID string) {
	if s == nil {
		return
	}

	a.fillStoredSecrets(secretTarget{
		protocol: s.Protocol, tlsMode: s.TLSMode, host: s.Host, port: s.Port, username: s.Username,
		authType: s.AuthType, keyPath: s.KeyPath, password: &s.Password, keyPassphrase: &s.KeyPassphrase,
	}, tabID)
	s.HasPassword, s.HasKeyPassphrase = false, false
}
