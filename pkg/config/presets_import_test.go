package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestImportGUIPresets(t *testing.T) {
	dir := t.TempDir()
	// Minimal config dir with secret key so Load works via NewTestConfig if available.
	c := NewTestConfig(t)
	_ = dir
	raw := []byte(`[
	  {
	    "name": "errors",
	    "filter": {
	      "query": "ERROR",
	      "nearby_query": "timeout",
	      "nearby_mode": "either",
	      "nearby_window": 5,
	      "exclude_patterns": ["debug"],
	      "levels": ["ERROR", "FATAL"]
	    }
	  },
	  {
	    "name": "warns",
	    "filter": {
	      "query": "WARN",
	      "case_sensitive": true
	    }
	  }
	]`)
	n, err := c.ImportGUIPresets(raw)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("imported %d want 2", n)
	}
	presets := c.GetSearchPresets()
	if len(presets) < 2 {
		t.Fatalf("got %d presets", len(presets))
	}
	var found bool
	for _, p := range presets {
		if p.Name == "errors" && p.NearbyQuery == "timeout" && len(p.ExcludePatterns) == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("errors preset not found: %+v", presets)
	}
}

// The filter object is what the desktop app stores: a copy of AdvFilterState.
func TestImportGUIPresetsDesktopFormat(t *testing.T) {
	c := NewTestConfig(t)
	raw := []byte(`[{"name":"desk","filter":{
	  "nearbyQuery":"timeout","nearbyMode":"before","nearbyWindow":7,
	  "levels":["ERROR"],"exclude":["debug","trace"],"excludeRegex":true,
	  "timeFrom":"2026-12-01 00:00:00","timeTo":"2026-12-02 23:59:59","timeRequire":true,
	  "rangeMode":"last_n","lastN":5000,"topMode":false}}]`)

	if n, err := c.ImportGUIPresets(raw); err != nil || n != 1 {
		t.Fatalf("ImportGUIPresets = %d, %v; want 1, nil", n, err)
	}

	want := []SearchPreset{{
		Name:            "desk",
		ExcludePatterns: []string{"debug", "trace"},
		ExcludeIsRegex:  true,
		NearbyQuery:     "timeout",
		NearbyMode:      "before",
		NearbyWindow:    7,
		Levels:          []string{"ERROR"},
		TimeFrom:        "2026-12-01 00:00:00",
		TimeTo:          "2026-12-02 23:59:59",
		TimeRequire:     true,
	}}
	if got := c.GetSearchPresets(); !reflect.DeepEqual(got, want) {
		t.Fatalf("presets = %+v\nwant %+v", got, want)
	}
}

func TestImportGUIPresetsBadJSON(t *testing.T) {
	c := NewTestConfig(t)
	_, err := c.ImportGUIPresets([]byte(`not json`))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestNewTestConfigIsolates(t *testing.T) {
	c := NewTestConfig(t)
	if c == nil {
		t.Fatal("nil")
	}
	// Ensure we can write presets file in the temp dir.
	if err := c.AddSearchPreset(SearchPreset{Name: "x"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(c.configDir, "search_presets.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
