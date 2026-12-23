package tui

import (
	"GoFLE/pkg/config"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRestoreSessionTabsKeepsGroupsPerTab(t *testing.T) {
	m := newTestModel(t, []string{"one"})
	m.ctx = context.Background()
	m.cfg = &config.AppConfig{}

	dir := t.TempDir()
	paths := []string{m.idx.FilePath(), filepath.Join(dir, "b.log"), filepath.Join(dir, "c.log")}
	for _, p := range paths[1:] {
		if err := os.WriteFile(p, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	m.cfg.SavedSession = &config.SavedSession{
		Tabs: []config.SavedTabItem{
			{ID: "1", Path: paths[0], GroupID: "g"},
			{ID: "2", Path: paths[1], GroupID: "g"},
			{ID: "3", Path: paths[2]},
		},
		Groups: []config.SavedGroupItem{{ID: "g", Title: "shop", Color: "#10b981"}},
	}
	m.restoreSessionTabs()
	t.Cleanup(func() {
		for _, s := range m.sessions[1:] {
			s.cleanup()
		}
	})

	if len(m.sessions) != 3 {
		t.Fatalf("open tabs = %d, want 3", len(m.sessions))
	}
	m.switchToSession(0)
	for i, want := range []string{"shop", "shop", ""} {
		if got := m.sessions[i].groupTitle; got != want {
			t.Errorf("tab %d group = %q, want %q", i, got, want)
		}
	}
	if m.tabGroupTitle != "shop" {
		t.Errorf("active group = %q, want shop", m.tabGroupTitle)
	}
}
