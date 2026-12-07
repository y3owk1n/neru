package config

// ThemeProvider reports the macOS system theme, so config can resolve theme
// aware defaults without importing the bridge (an import cycle).
type ThemeProvider interface {
	// IsDarkMode returns true if macOS Dark Mode is currently active.
	IsDarkMode() bool
}
