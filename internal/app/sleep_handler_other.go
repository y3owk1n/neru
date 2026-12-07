//go:build !linux

package app

// setupSleepObserver is a no-op off Linux. Only the evdev and libei paths go
// stale across sleep.
func (a *App) setupSleepObserver() {}
