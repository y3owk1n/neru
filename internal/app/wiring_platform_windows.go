//go:build windows

package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap/tap"
	eventtapwindows "github.com/y3owk1n/neru/v2/internal/adapter/eventtap/windows"
	infrasystray "github.com/y3owk1n/neru/v2/internal/adapter/systray"
)

// The factory only builds the Windows tap, which sends typed characters.
var _ tap.TypedKeySource = (*eventtapwindows.EventTap)(nil)

// initializePlatformLogger is a no-op on Windows.
func initializePlatformLogger(_ *zap.Logger) {}

// registerSyntheticModifierSink is a no-op on Windows. SendInput tags each
// injected key (neruInjectedTag, internal/adapter/platform/windows/input.go)
// and the keyboard hook reads the tag.
func registerSyntheticModifierSink(_ tap.Tap, _ *zap.Logger) {}

// registerKeyboardYielder is a no-op on Windows. The tap passes Neru's own
// typed keys through.
func registerKeyboardYielder(_ tap.Tap, _ *zap.Logger) {}

// registerTypedKeys has the tap send each key's typed character with it.
func registerTypedKeys(built tap.Tap, app *App) {
	if source, ok := built.(tap.TypedKeySource); ok {
		source.SetTypedHandler(app.HandleTypedKeyPress)
	}
}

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
