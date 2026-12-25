//go:build darwin

package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
)

// registerLayoutChangeHandler re-registers global hotkeys after a keyboard
// layout change (US to Dvorak, say). The hotkey tap matches keycodes stored at
// registration, and a key name's keycode can change with the layout.
func (a *App) registerLayoutChangeHandler() {
	darwin.SetKeymapLayoutChangeHandler(func() {
		a.hotkeys.Reregister()

		a.logger.Debug("Global hotkeys re-registered after keyboard layout change")
	})

	a.logger.Debug("Registered keyboard layout change handler for hotkey re-registration",
		zap.Bool("hotkeys_registered", a.appState.HotkeysRegistered()))
}

// unregisterLayoutChangeHandler clears the handler so it can't fire after
// teardown.
func (a *App) unregisterLayoutChangeHandler() {
	darwin.SetKeymapLayoutChangeHandler(nil)
}
