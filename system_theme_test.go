package main

import "testing"

func TestIsDarkThemeName(t *testing.T) {
	for name, want := range map[string]bool{"Yaru-dark": true, "Mint-Y-Dark": true, "Adwaita:dark": true, "Adwaita": false, "Darkness": false, "": false} {
		if got := isDarkThemeName(name); got != want {
			t.Errorf("isDarkThemeName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestWindowBackground(t *testing.T) {
	for _, c := range []struct {
		theme string
		dark  bool
		want  uint8
	}{{"dark", false, 0x1e}, {"light", true, 0xff}, {"system", true, 0x1e}, {"system", false, 0xff}, {"", false, 0xff}} {
		if got := windowBackground(c.theme, func() bool { return c.dark }); got.R != c.want {
			t.Errorf("theme %q, system dark %v: %#x, want %#x", c.theme, c.dark, got.R, c.want)
		}
	}
}
