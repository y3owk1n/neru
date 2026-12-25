//go:build linux

package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/appwatcher"
	eventtaplinux "github.com/y3owk1n/neru/v2/internal/adapter/eventtap/linux"
	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap/tap"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux/inject"
	infrasystray "github.com/y3owk1n/neru/v2/internal/adapter/systray"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// The factory only builds the Linux tap, so it must implement all three.
var (
	_ tap.SyntheticModifierSink = (*eventtaplinux.EventTap)(nil)
	_ tap.KeyboardYielder       = (*eventtaplinux.EventTap)(nil)
	_ tap.TypedKeySource        = (*eventtaplinux.EventTap)(nil)
)

// initializePlatformLogger is a no-op on Linux.
func initializePlatformLogger(_ *zap.Logger) {}

// registerSyntheticModifierSink hands the tap to the X11 injection backend so
// it announces modifiers Neru presses. Otherwise the tap reads them as a user
// tap and latches a sticky modifier (#1484). A nil tap releases the slot, and
// a destroyed tap's teardown must pass one. Inert on Wayland.
func registerSyntheticModifierSink(built tap.Tap, logger *zap.Logger) {
	if built == nil {
		inject.SetSyntheticModifierSink(nil)

		return
	}

	// Runtime check that the factory's tap.Tap is the Linux tap.
	sink, ok := built.(tap.SyntheticModifierSink)
	if !ok {
		logger.Warn(
			"Event tap cannot disown injected modifier keys; " +
				"a modifier an action presents may register as a sticky-modifier tap",
		)

		return
	}

	inject.SetSyntheticModifierSink(sink)
}

// registerKeyboardYielder hands the tap's yield to key feeding, so keys Neru
// types during a mode reach the focused window. On X11 the tap steps aside. On
// the Wayland overlay keyboard fallback a typed key is refused. A nil tap
// releases the slot.
func registerKeyboardYielder(built tap.Tap, logger *zap.Logger) {
	if built == nil {
		inject.SetKeyboardYielder(nil)

		return
	}

	yielder, ok := built.(tap.KeyboardYielder)
	if !ok {
		logger.Warn(
			"Event tap cannot release its grab for typed keys, " +
				"so on X11 the keys Neru types during a mode come back to it",
		)

		return
	}

	inject.SetKeyboardYielder(yielder)
}

// registerTypedKeys has the tap send each key's typed character with it.
func registerTypedKeys(built tap.Tap, app *App) {
	if source, ok := built.(tap.TypedKeySource); ok {
		source.SetTypedHandler(app.HandleTypedKeyPress)
	}
}

// connectUIChangeSource hands the AT-SPI client to the app watcher for hints
// auto-refresh. The client knows which app each scan read. An injected
// accessibility port or app watcher leaves the watch refused.
func connectUIChangeSource(app *App) {
	watcher, isWatcher := app.appWatcher.(*appwatcher.Watcher)
	if !isWatcher || app.axClient == nil {
		return
	}

	source, isSource := app.axClient.(ports.UIChangeSource)
	if !isSource {
		app.logger.Warn("Accessibility client cannot watch the focused app's UI, " +
			"so hints auto-refresh stays off")

		return
	}

	watcher.SetUIChangeSource(source)
}

// platformQuit unblocks the systray loop so App.Quit() (tray menu or signal)
// stops the Linux daemon. Mirrors darwin/windows.
func platformQuit() {
	infrasystray.Quit()
}

// platformDismissAlert is a no-op. A Linux alert is a desktop notification
// and nothing waits on it.
func platformDismissAlert() {}
