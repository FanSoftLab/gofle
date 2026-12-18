package tui

// CLI UI is English-only. Desktop localization lives in frontend/src/i18n.ts.
var cliStrings = map[string]string{
	"no_matches_hint": "no matches, showing the full log (press / to search)",
	"error_prefix":    "error: ",
	"status_results":  "results only",
	"mode_normal":     "normal mode",
	"mode_split":      "split view · Tab = switch pane",
	"mode_results":    "results-only mode",
	"no_matches_mode": "no matches: press / to search first",
}

// tr returns an English CLI UI string (desktop uses its own i18n).
func tr(_ model, key string) string {
	if s, ok := cliStrings[key]; ok {
		return s
	}
	return key
}
