//go:build windows

package app

import (
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/windows"
)

const themePollInterval = 2 * time.Second

// setupThemeObserver polls AppsUseLightTheme, since Windows sends no change
// notification. Stops with the app context.
func (a *App) setupThemeObserver() {
	wasDark := windows.AppsUseDarkTheme()

	go func() {
		ticker := time.NewTicker(themePollInterval)
		defer ticker.Stop()

		for {
			select {
			case <-a.ctx.Done():
				return
			case <-ticker.C:
			}

			currentDark := windows.AppsUseDarkTheme()
			if currentDark != wasDark {
				wasDark = currentDark
				a.HandleThemeChange(currentDark)
			}
		}
	}()
}

// No teardown closure on Windows. Cleanup cancels a.ctx before
// stopThemeObserver.
