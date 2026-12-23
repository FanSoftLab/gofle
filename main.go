package main

import (
	"GoFLE/pkg/config"
	"GoFLE/pkg/logging"
	"context"
	"embed"
	"log/slog"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// assets embeds the built frontend served by the Wails asset server.
//
//go:embed all:frontend/dist
var assets embed.FS

// appIcon holds the application icon embedded for the OS window/about dialog.
//
//go:embed build/appicon.png
var appIcon []byte

//go:generate wails generate module

func main() {
	os.Exit(run())
}

// windowBackground is the window color behind the page, visible at startup and
// in the part not drawn yet while the window is being resized. Wails uses white
// by default. The page changes it with the theme (applyTheme in theme.ts).
func windowBackground(theme string, systemDark func() bool) *options.RGBA {
	if theme == "light" || (theme != "dark" && !systemDark()) {
		return options.NewRGB(0xff, 0xff, 0xff)
	}

	return options.NewRGB(0x1e, 0x1e, 0x1e)
}

// windowTitle is the OS window / about-dialog title.
func windowTitle() string {
	return "Go Fast Log Explorer"
}

// run starts the Wails application and returns the process exit code. The
// deferred logging teardown runs when run returns, before os.Exit in main, so
// startup failures and runtime logs are still flushed.
func run() int {
	// Structured logging to stderr + gofle.log beside the config dir (the
	// packaged app's stderr is discarded by .desktop launches, so the file is
	// the only durable sink for startup failures and runtime Warn/Error logs).
	defer logging.Setup(config.DefaultDir())()

	app, err := NewApp()
	if err != nil {
		slog.Error("failed to initialize app", "err", err)
		return 1
	}

	winWidth, winHeight, winMaximized := app.GetWindowGeometry()

	startState := options.Normal
	if winMaximized {
		startState = options.Maximised
	}

	background := windowBackground(app.themeSetting(), systemPrefersDark)
	setNativeBackground(background)

	err = wails.Run(&options.App{
		Title:            windowTitle(),
		Width:            winWidth,
		Height:           winHeight,
		MinWidth:         640,
		MinHeight:        480,
		WindowStartState: startState,
		BackgroundColour: background,
		AssetServer: &assetserver.Options{
			Assets:     assets,
			Middleware: themedIndex(assets, app.themeSetting),
		},
		OnStartup: func(ctx context.Context) {
			app.Startup(ctx)

			if winMaximized {
				wailsRuntime.WindowMaximise(ctx)
			}
		},
		OnBeforeClose: func(ctx context.Context) bool {
			// Ask the frontend to flush the tab session before the webview is
			// torn down. pagehide/beforeunload are unreliable under Wails.
			wailsRuntime.EventsEmit(ctx, "app:before-close")
			// Flushes debounced settings + window geometry to the shared config.
			app.SaveCurrentWindowGeometry(ctx)
			return false
		},
		OnShutdown: app.Shutdown,
		Bind: []any{
			app,
		},
		// One process only: "Open with" / file associations while GoFLE is
		// already running deliver paths to the existing window as new tabs
		// instead of spawning another window.
		SingleInstanceLock: &options.SingleInstanceLock{
			// Stable UUID — Wails derives mutex/dbus names from this.
			UniqueId:               "e7c4a1b2-9f3d-4e8a-b6c0-1d2e3f4a5b6c",
			OnSecondInstanceLaunch: app.onSecondInstanceLaunch,
		},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:  true,
			CSSDropProperty: "--wails-drop-target",
			CSSDropValue:    "drop",
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
		},
		Linux: &linux.Options{
			Icon:                appIcon,
			ProgramName:         "GoFLE",
			WindowIsTranslucent: false,
		},
		Mac: &mac.Options{
			TitleBar:             mac.TitleBarHiddenInset(),
			Appearance:           mac.NSAppearanceNameDarkAqua,
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			About: &mac.AboutInfo{
				Title:   windowTitle(),
				Message: "Go Fast Log Explorer",
				Icon:    appIcon,
			},
		},
	})
	if err != nil {
		slog.Error("failed to start Wails application", "err", err)
		return 1
	}

	return 0
}
