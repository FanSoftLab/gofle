//go:build !windows && (!linux || !desktop || !production)

package main

// systemPrefersDark: on macOS the window always has the dark appearance
// (mac.Options in main.go), and the page follows the window.
func systemPrefersDark() bool { return true }
