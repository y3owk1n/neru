//go:build darwin

package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/eventtap/tap"
	"github.com/y3owk1n/neru/internal/adapter/platform/darwin"
	infrasystray "github.com/y3owk1n/neru/internal/adapter/systray"
)

// initializePlatformLogger sets up the platform-specific logger.
func initializePlatformLogger(logger *zap.Logger) {
	darwin.InitializeLogger(logger)
}

// registerSyntheticModifierSink has nothing to wire on macOS. A CGEvent carries
// its own modifier flags, so injecting an action's modifiers never touches the
// keyboard and there is no key event for the tap to mistake for the user's.
func registerSyntheticModifierSink(_ tap.Tap, _ *zap.Logger) {}

// registerKeyboardYielder has nothing to wire on macOS, whose tap passes the
// keys Neru types through.
func registerKeyboardYielder(_ tap.Tap, _ *zap.Logger) {}

// connectUIChangeSource has nothing to connect on macOS, whose app watcher
// watches the focused application's UI on its own.
func connectUIChangeSource(_ *App) {}

// platformQuit triggers the platform-specific quit mechanism.
func platformQuit() {
	infrasystray.Quit()
}

// platformDismissAlert dismisses an open modal alert and refuses every later
// one. The main thread runs nothing else while one is up, so the event loop
// could not be stopped.
func platformDismissAlert() {
	darwin.RefuseAlerts()
}
