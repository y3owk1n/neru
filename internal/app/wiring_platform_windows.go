//go:build windows

package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/eventtap/tap"
	infrasystray "github.com/y3owk1n/neru/internal/adapter/systray"
)

// initializePlatformLogger is a no-op on Windows.
func initializePlatformLogger(_ *zap.Logger) {}

// registerSyntheticModifierSink is a no-op on Windows. SendInput tags each
// injected key (neruInjectedTag, internal/adapter/platform/windows/input.go)
// and the keyboard hook reads the tag.
func registerSyntheticModifierSink(_ tap.Tap, _ *zap.Logger) {}

// registerKeyboardYielder is a no-op on Windows. The tap passes Neru's own
// typed keys through.
func registerKeyboardYielder(_ tap.Tap, _ *zap.Logger) {}

// registerTypedKeys is a no-op on Windows, whose tap sends no typed character.
func registerTypedKeys(_ tap.Tap, _ *App) {}

// connectUIChangeSource is a no-op on Windows. The app watcher already
// watches the focused app's UI.
func connectUIChangeSource(_ *App) {}

// platformQuit posts WM_QUIT to unblock the Windows message pump.
func platformQuit() {
	infrasystray.Quit()
}

// platformDismissAlert is a no-op. A Windows alert runs its message box on
// the thread that raised it, off the tray's message pump.
func platformDismissAlert() {}
