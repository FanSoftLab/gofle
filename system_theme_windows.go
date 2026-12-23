package main

import "golang.org/x/sys/windows/registry"

// systemPrefersDark reports the Windows app theme. Without the value Windows
// uses the light theme.
func systemPrefersDark() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer func() { _ = key.Close() }()

	light, _, err := key.GetIntegerValue("AppsUseLightTheme")

	return err == nil && light == 0
}
