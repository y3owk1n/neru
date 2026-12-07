//go:build linux

package app

// registerLayoutChangeHandler is a no-op on Linux. The hotkey backends
// re-parse key strings each time.
func (a *App) registerLayoutChangeHandler() {}

// unregisterLayoutChangeHandler is a no-op on Linux.
func (a *App) unregisterLayoutChangeHandler() {}
