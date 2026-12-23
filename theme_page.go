package main

import (
	"bytes"
	"io/fs"
	"net/http"
)

// themedIndex writes the theme setting into the page. WebKit paints the page
// before the scripts read the settings, in white unless the HTML itself has a
// background (the <style> in index.html).
func themedIndex(files fs.FS, theme func() string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" && r.URL.Path != "/index.html" {
				next.ServeHTTP(w, r)
				return
			}

			page, err := fs.ReadFile(files, "frontend/dist/index.html")
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}

			attr := `<html data-theme="system"`
			if t := theme(); t == "dark" || t == "light" {
				attr = `<html data-theme="` + t + `"`
			}

			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(bytes.Replace(page, []byte("<html"), []byte(attr), 1))
		})
	}
}
