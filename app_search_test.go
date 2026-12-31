package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"GoFLE/pkg/config"
	"GoFLE/pkg/remote"
)

func searchApp(t *testing.T, content string) (app *App, tabID, path string) {
	t.Helper()

	path = filepath.Join(t.TempDir(), "app.log")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	app = &App{
		cfg:          config.NewTestConfig(t),
		tabs:         map[string]*TabState{},
		connAttempts: map[string]*connAttemptInfo{},
	}

	st, err := app.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _, _ = app.CloseTab(st.TabID) })

	return app, st.TabID, path
}

func appendLog(t *testing.T, path, s string) {
	t.Helper()

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}

// filtered returns the result-pane rows as "index" (hit) or "~index" (context).
func filtered(t *testing.T, app *App, id string) string {
	t.Helper()

	rows, err := app.GetFilteredLines(id, 0, 1000)
	if err != nil {
		t.Fatal(err)
	}

	out := make([]string, 0, len(rows))

	for _, r := range rows {
		s := strconv.FormatInt(r.Index, 10)
		if !r.IsMatch {
			s = "~" + s
		}

		out = append(out, s)
	}

	return strings.Join(out, " ")
}

func advSearch(t *testing.T, app *App, id, q string, regex bool, sec, filter string) string {
	t.Helper()

	if _, err := app.SearchLinesAdvanced(id, q, regex, false, false, sec, filter); err != nil {
		t.Fatalf("search %q/%q: %v", q, sec, err)
	}

	return filtered(t, app, id)
}

func TestSearchSecondaryModes(t *testing.T) {
	app, id, _ := searchApp(t, "foo\nbar\nfoo bar\nother\nb1r\n")

	for _, tc := range []struct {
		name, q, sec, mode string
		regex              bool
		want               string
	}{
		{"or", "foo", "bar", "or", false, "0 1 2"},
		{"and", "foo", "bar", "and", false, "2"},
		{"or, regex secondary", "foo", "b.r", "or", true, "0 1 2 4"},
		{"and, regex secondary", "foo", "b.r", "and", true, "2"},
		{"secondary only", "", "bar", "or", false, "1 2"},
	} {
		if got := advSearch(t, app, id, tc.q, tc.regex, tc.sec, `{"secondary_mode":"`+tc.mode+`"}`); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Appended lines go through the same filters as the search itself and are
// reported as hits.
func TestTailAppliesFullSearch(t *testing.T) {
	app, id, path := searchApp(t, "foo a\nfoo skip\nbar\n")

	if got := advSearch(t, app, id, "foo", false, "", `{"exclude_patterns":["skip"]}`); got != "0" {
		t.Fatalf("initial: %q", got)
	}

	appendLog(t, path, "foo b\nfoo skip\nnone\n")
	app.tabs[id].pollSkip = 0
	app.pollFileUpdates()

	if got := filtered(t, app, id); got != "0 3" {
		t.Fatalf("after append: %q, want %q", got, "0 3")
	}

	// Refining must also see the lines that arrived by tailing.
	if got := advSearch(t, app, id, "foo", false, "b", `{"secondary_mode":"and"}`); got != "3" {
		t.Fatalf("refined: %q, want %q", got, "3")
	}
}

func TestTailWithFilterOnlySearchAndContext(t *testing.T) {
	app, id, path := searchApp(t, "ERROR a\nINFO b\n")

	const filter = `{"levels":["ERROR"],"context_before":1}`
	if got := advSearch(t, app, id, "", false, "", filter); got != "0" {
		t.Fatalf("initial: %q", got)
	}

	appendLog(t, path, "ERROR c\n")
	app.tabs[id].pollSkip = 0
	app.pollFileUpdates()

	if got := filtered(t, app, id); got != "0 ~1 2" {
		t.Fatalf("after append: %q, want %q", got, "0 ~1 2")
	}
}

func TestTailRotationReplacesMatches(t *testing.T) {
	app, id, path := searchApp(t, "x\nfoo 1\nfoo 2\nfoo skip\n")
	advSearch(t, app, id, "foo", false, "", `{"exclude_patterns":["skip"]}`)

	if err := os.WriteFile(path, []byte("foo 3\nfoo skip\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	app.tabs[id].pollSkip = 0
	app.pollFileUpdates()

	if got := filtered(t, app, id); got != "0" {
		t.Fatalf("after rotation: %q, want %q", got, "0")
	}
}

// Counting must stay right once a tailed file crosses a level-count snapshot.
func TestLevelStatsAcrossSnapshotsWhileTailing(t *testing.T) {
	app, id, path := searchApp(t, strings.Repeat("ERROR x\n", 1500))

	for i := range 3 {
		appendLog(t, path, strings.Repeat("ERROR y\n", 700))

		if _, err := app.tabs[id].Indexer.UpdateIndex(); err != nil {
			t.Fatal(err)
		}

		st, err := app.GetLevelStats(id)
		if err != nil {
			t.Fatal(err)
		}

		if want := int64(1500 + 700*(i+1)); st["E"] != want {
			t.Fatalf("append %d: E=%d, want %d", i, st["E"], want)
		}
	}
}

// Only failures count: browsing directories over one working connection must
// never lock the host out.
func TestRateLimitCountsOnlyFailures(t *testing.T) {
	app, _, _ := searchApp(t, "x\n")

	for range 100 {
		if err := app.checkConnRateLimit("h", 22); err != nil {
			t.Fatalf("locked out without a failure: %v", err)
		}
	}
}

// Opening the same file twice at once must give one tab.
func TestConcurrentOpenGivesOneTab(t *testing.T) {
	app, _, path := searchApp(t, "x\n")
	other := filepath.Join(filepath.Dir(path), "other.log")

	if err := os.WriteFile(other, []byte(strings.Repeat("line\n", 200_000)), 0o600); err != nil {
		t.Fatal(err)
	}

	ids := make(chan string, 8)

	for range cap(ids) {
		go func() {
			st, err := app.OpenFile(other)
			if err != nil {
				ids <- err.Error()
				return
			}

			ids <- st.TabID
		}()
	}

	var got []string

	for range cap(ids) {
		select {
		case id := <-ids:
			got = append(got, id)
		case <-time.After(10 * time.Second):
			t.Fatal("open did not finish")
		}
	}

	if n := len(slices.Compact(slices.Sorted(slices.Values(got)))); n != 1 {
		t.Fatalf("%d tabs for one file: %v", n, got)
	}
}

// The FTPS pin store is the app's own; a path in the request is ignored.
func TestRestoreFTPUsesFTPCertStore(t *testing.T) {
	app, _, _ := searchApp(t, "x\n")

	got := app.withFTPCertStore(remote.Config{KnownHostsPath: "/tmp/evil"})
	if got.KnownHostsPath != app.cfg.FTPCertsPath() {
		t.Fatalf("cert store = %q, want %q", got.KnownHostsPath, app.cfg.FTPCertsPath())
	}
}

// Saving over the log being viewed would truncate it before it is read.
func TestCreateExportFileRefusesSource(t *testing.T) {
	app, id, path := searchApp(t, "keep me\n")

	link := path + ".link"
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}

	for _, p := range []string{path, link} {
		if f, err := createExportFile(p, app.tabs[id]); err == nil {
			_ = f.Close()

			t.Errorf("export over %s was allowed", p)
		}
	}

	if b, _ := os.ReadFile(path); string(b) != "keep me\n" {
		t.Fatalf("source changed: %q", b)
	}
}

// logrotate's default: the log is renamed and a new one takes its name.
func TestTailFollowsRenamedLog(t *testing.T) {
	app, id, path := searchApp(t, "x\nfoo\n")
	advSearch(t, app, id, "foo", false, "", "{}")

	if err := os.Rename(path, path+".1"); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte("foo\na\nb\nfoo\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	app.tabs[id].pollSkip = 0
	app.pollFileUpdates()

	if got := filtered(t, app, id); got != "0 3" {
		t.Fatalf("after rotation: %q, want %q", got, "0 3")
	}
}

func poll(app *App, id string) {
	app.tabs[id].pollSkip = 0
	app.pollFileUpdates()
}

// A last line without a newline is shown, searched and counted, and all of that
// follows it while it is being written.
func TestUnfinishedLastLine(t *testing.T) {
	app, id, path := searchApp(t, "foo a\nERR")

	levels := func(want int64) {
		t.Helper()

		st, err := app.GetLevelStats(id)
		if err != nil || st["E"] != want {
			t.Fatalf("E = %d, %v, want %d", st["E"], err, want)
		}
	}

	levels(0)

	if got := advSearch(t, app, id, "R$|foo", true, "", `{"context_before":1}`); got != "0 1" {
		t.Fatalf("initial: %q", got)
	}

	// The line grows and does not match any more.
	appendLog(t, path, "OR foe")
	poll(app, id)
	levels(1)

	if got := filtered(t, app, id); got != "0" {
		t.Fatalf("grown: %q", got)
	}

	appendLog(t, path, " foo")
	poll(app, id)
	levels(1)

	if got := filtered(t, app, id); got != "0 1" {
		t.Fatalf("matches again: %q", got)
	}

	// Its newline comes, together with another line.
	appendLog(t, path, "\nplain\nfoo b")
	poll(app, id)
	levels(1)

	if got := filtered(t, app, id); got != "0 1 ~2 3" {
		t.Fatalf("next lines: %q", got)
	}
}

// Context rows above a match must go with it when the unfinished line stops
// matching.
func TestUnfinishedLineTakesItsContext(t *testing.T) {
	app, id, path := searchApp(t, "foo\na\nb\nc\nfo")

	if got := advSearch(t, app, id, "fo$|foo", true, "", `{"context_before":2}`); got != "0 ~2 ~3 4" {
		t.Fatalf("initial: %q", got)
	}

	appendLog(t, path, "x\n")
	poll(app, id)

	if got := filtered(t, app, id); got != "0" {
		t.Fatalf("grown: %q", got)
	}
}
