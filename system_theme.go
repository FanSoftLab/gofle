package main

import "strings"

// isDarkThemeName reports whether a GTK theme name is a dark variant, such as
// "Yaru-dark" or, in GTK_THEME, "Adwaita:dark".
func isDarkThemeName(name string) bool {
	name = strings.ToLower(name)
	return strings.HasSuffix(name, "-dark") || strings.HasSuffix(name, ":dark")
}
