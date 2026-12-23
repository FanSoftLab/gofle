//go:build !linux || !desktop || !production

package main

import "github.com/wailsapp/wails/v2/pkg/options"

// setNativeBackground is needed only for GTK.
func setNativeBackground(*options.RGBA) {}
