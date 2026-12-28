package main

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"GoFLE/pkg/config"
	"GoFLE/pkg/remote"
)

func TestHighlightRegex(t *testing.T) {
	a := &App{}

	got, err := a.HighlightRegex("timeout|refused", []string{"db REFUSED", "ok", "їжа 😀 timeout"})
	if err != nil {
		t.Fatal(err)
	}

	// The emoji takes two UTF-16 units.
	if want := [][]int{{3, 10}, {}, {7, 14}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	if got, err = a.HighlightRegex("z*", []string{"abc"}); err != nil || len(got[0]) != 0 {
		t.Fatalf("empty matches: %v, %v", got, err)
	}

	if _, err = a.HighlightRegex("(", nil); err == nil {
		t.Fatal("invalid pattern accepted")
	}

	start := time.Now()
	if _, err = a.HighlightRegex("(a+)+$", []string{strings.Repeat("a", 60_000) + "!"}); err != nil {
		t.Fatal(err)
	}

	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("backtracking pattern took %s", d)
	}
}

func TestStoredFTPSPasswordIsNotUsedWithoutTLS(t *testing.T) {
	app := &App{cfg: config.NewTestConfig(t), tabs: map[string]*TabState{}}

	login := &config.SSHConfigSummary{Host: "h", Port: 21, Username: "u", AuthType: "password", Password: "pw", Protocol: "ftp"}
	if err := app.cfg.AddRecentFile("ftp://h:21/a", 0, true, login); err != nil {
		t.Fatal(err)
	}

	for mode, want := range map[string]string{"": "pw", "explicit": "pw", "none": ""} {
		c := remote.Config{Protocol: "ftp", Host: "h", Port: 21, Username: "u", AuthType: "password", TLSMode: mode}
		app.fillRemoteConfigSecrets(&c)

		if c.Password != want {
			t.Errorf("tls_mode %q: password = %q, want %q", mode, c.Password, want)
		}
	}
}

// One slow tab must not keep the others from being polled.
func TestSlowPollDoesNotBlockOtherTabs(t *testing.T) {
	app, slow, _ := searchApp(t, "a\n")
	app.tabs[slow].mu.Lock() // the poll of this tab waits here

	first := app.startPolls()

	_, _, fast := newTestTab(t, "x\n")

	app.mu.Lock()
	app.tabs["fast"] = fast
	app.mu.Unlock()

	done := make(chan struct{})

	go func() {
		app.startPolls().Wait() // skips the busy tab
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("the second poll waited for the busy tab")
	}

	app.tabs[slow].mu.Unlock()
	first.Wait()
}
