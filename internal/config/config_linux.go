//go:build linux

package config

func applyPlatformDefaults(cfg *Config) {
	// No default hotkeys, so terminal shortcuts like Ctrl+Shift+C keep working.
	// Users bind them in config or bind `neru <mode>` in their WM.
	cfg.Hotkeys.Bindings = make(map[string][]string)
}
