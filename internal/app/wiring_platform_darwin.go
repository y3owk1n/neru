//go:build darwin

package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/eventtap/tap"
	"github.com/y3owk1n/neru/internal/adapter/platform/darwin"
	infrasystray "github.com/y3owk1n/neru/internal/adapter/systray"
)

// initializePlatformLogger hands logger to the darwin package.
func initializePlatformLogger(logger *zap.Logger) {
	darwin.InitializeLogger(logger)
}

// registerSyntheticModifierSink is a no-op on macOS. Modifier flags are set
// on each CGEvent, and no modifier key event goes through the tap.
func registerSyntheticModifierSink(_ tap.Tap, _ *zap.Logger) {}

// registerKeyboardYielder is a no-op on macOS. The tap passes Neru's typed
// keys through.
func registerKeyboardYielder(_ tap.Tap, _ *zap.Logger) {}

// registerTypedKeys is a no-op on macOS, whose tap sends no typed character.
func registerTypedKeys(_ tap.Tap, _ *App) {}

// connectUIChangeSource is a no-op on macOS. The app watcher already
// watches the focused app's UI.
func connectUIChangeSource(_ *App) {}

// platformQuit stops the systray run loop.
func platformQuit() {
	infrasystray.Quit()
}

// platformDismissAlert dismisses any modal alert and refuses later ones. An
// open alert blocks the main thread, so the loop couldn't stop.
func platformDismissAlert() {
	darwin.RefuseAlerts()
}
