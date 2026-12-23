//go:build linux && desktop && production

package main

/*
#cgo linux pkg-config: gtk+-3.0
#include <stdlib.h>
#include <gtk/gtk.h>

static void setWindowBackground(const char *css) {
	if (!gtk_init_check(NULL, NULL)) {
		return; // Wails reports the missing display
	}
	GtkCssProvider *provider = gtk_css_provider_new();
	gtk_css_provider_load_from_data(provider, css, -1, NULL);
	gtk_style_context_add_provider_for_screen(gdk_screen_get_default(),
		GTK_STYLE_PROVIDER(provider), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
	g_object_unref(provider);
}
*/
import "C"

import (
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"github.com/wailsapp/wails/v2/pkg/options"
)

// setNativeBackground colors the GTK window itself. Wails colors only the box
// inside it, so a new window can show one frame in the color of the GTK theme.
// Dialogs keep the system colors.
func setNativeBackground(c *options.RGBA) {
	// GTK stays on the thread that initializes it; wails.Run uses this one.
	runtime.LockOSThread()

	// The same choice as in Wails, which makes it before its own GTK start.
	session := os.Getenv("XDG_SESSION_TYPE")
	if os.Getenv("GDK_BACKEND") == "" && (session == "" || session == "unspecified" || session == "x11") {
		_ = os.Setenv("GDK_BACKEND", "x11")
	}

	css := C.CString(fmt.Sprintf("window.background:not(.dialog) { background-color: rgb(%d, %d, %d); }", c.R, c.G, c.B))
	defer C.free(unsafe.Pointer(css))

	C.setWindowBackground(css)
}
