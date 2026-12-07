//go:build windows

package config

// applyPlatformDefaults is a no-op on Windows. Its defaults live in the
// per-platform options, like general.shell.
func applyPlatformDefaults(_ *Config) {}
