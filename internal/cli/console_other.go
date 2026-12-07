//go:build !windows

package cli

// detachConsoleIfOwned is a no-op outside Windows.
func detachConsoleIfOwned() {}
