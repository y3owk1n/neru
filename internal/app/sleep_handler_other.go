//go:build !linux

package app

// setupSleepObserver is a no-op on non-Linux platforms. The evdev-based hotkey
// listener and libei input session used on Wayland are Linux-only, and system
// sleep/wake does not require special handling on Darwin or Windows. No
// teardown hook is registered, so the shared entry point in observers.go is a
// no-op too.
func (a *App) setupSleepObserver() {}
