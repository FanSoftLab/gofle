package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestThemedIndex(t *testing.T) {
	files := fstest.MapFS{"frontend/dist/index.html": {Data: []byte(`<!DOCTYPE html><html lang="uk"><body></body></html>`)}}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("asset")) })

	get := func(theme, path string) string {
		h := themedIndex(files, func() string { return theme })(next)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))

		return w.Body.String()
	}

	for theme, want := range map[string]string{"dark": "dark", "light": "light", "system": "system", "": "system", `"><x`: "system"} {
		if got := get(theme, "/"); !strings.Contains(got, `<html data-theme="`+want+`" lang="uk">`) {
			t.Errorf("theme %q: %s", theme, got)
		}
	}

	if got := get("dark", "/assets/a.js"); got != "asset" {
		t.Errorf("asset: %s", got)
	}
}
