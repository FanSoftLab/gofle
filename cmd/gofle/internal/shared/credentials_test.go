package shared

import (
	"testing"

	"GoFLE/pkg/config"
)

func TestFindRecentRemoteMatchesTheLogin(t *testing.T) {
	home := t.TempDir()
	for _, v := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(v, home)
	}

	c, err := config.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}

	add := func(path, host, user string) {
		t.Helper()

		s := &config.SSHConfigSummary{Host: host, Port: 22, Username: user, AuthType: "password", Password: "pw", RemoteFilePath: "/a.log"}
		if err := c.AddRecentFile(path, 0, true, s); err != nil {
			t.Fatal(err)
		}
	}

	add("ssh://h:22/a.log", "h", "alice")
	add("ssh://[::1]:22/a.log", "::1", "alice")

	for target, want := range map[string]bool{
		"ssh://h:22/a.log":        true,
		"ssh://h/a.log":           true,
		"ssh://alice@h/a.log":     true,
		"ssh://bob@h:22/a.log":    false,
		"ssh://hh:22/a.log":       false,
		"ssh://[::1]/a.log":       true,
		"ssh://alice@[::1]/a.log": true,
	} {
		if got := FindRecentRemote(c, target) != nil; got != want {
			t.Errorf("%s: found = %v, want %v", target, got, want)
		}
	}
}
