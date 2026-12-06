//go:build windows

package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/eventtap/tap"
	infrasystray "github.com/y3owk1n/neru/internal/adapter/systray"
)

// initializePlatformLogger is a no-op on Windows.
func initializePlatformLogger(_ *zap.Logger) {}

// registerSyntheticModifierSink has nothing to wire on Windows. The injection
// backend does press real modifier keys, but SendInput carries a tag on each
// one (neruInjectedTag, internal/adapter/platform/windows/input.go) that the
// keyboard hook reads off the event itself. So the event says whose it is, and
// nothing has to be told in advance.
func registerSyntheticModifierSink(_ tap.Tap, _ *zap.Logger) {}

// registerKeyboardYielder has nothing to wire on Windows, whose tap passes the
// keys Neru types through.
func registerKeyboardYielder(_ tap.Tap, _ *zap.Logger) {}

// connectUIChangeSource has nothing to connect on Windows, whose app watcher
// watches the focused application's UI on its own.
func connectUIChangeSource(_ *App) {}

// platformQuit posts WM_QUIT to unblock the Windows message pump.
func platformQuit() {
	infrasystray.Quit()
}

// platformDismissAlert has nothing to dismiss. A Windows alert runs its own
// message box on the thread that raised it, not on the tray's message pump.
func platformDismissAlert() {}
