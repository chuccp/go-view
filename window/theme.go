package window

// ThemeMode selects between following the system appearance and a fixed
// appearance. A theme pair supplied with UI.Themes is used for both.
type ThemeMode uint8

const (
	// ThemeSystem follows the operating system's light/dark preference.
	ThemeSystem ThemeMode = iota
	// ThemeLight always uses the light theme.
	ThemeLight
	// ThemeDark always uses the dark theme.
	ThemeDark
)
