//go:build windows

package app

import "github.com/y3owk1n/neru/v2/internal/adapter/platform/windows"

// registerLayoutChangeHandler re-registers global hotkeys when the reference
// layout changes. RegisterHotKey keeps the virtual key from registration, and
// punctuation like ` moves between US and UK layouts.
func (a *App) registerLayoutChangeHandler() {
	windows.SetReferenceLayoutChangeHandler(func() {
		a.hotkeys.Reregister()

		a.logger.Debug("Global hotkeys re-registered after keyboard layout change")
	})
}

// unregisterLayoutChangeHandler clears the handler so it can't fire after
// teardown.
func (a *App) unregisterLayoutChangeHandler() {
	windows.SetReferenceLayoutChangeHandler(nil)
}
