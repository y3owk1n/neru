//go:build darwin

package app

import (
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
)

// setupThemeObserver refreshes theme-aware styles when macOS switches between
// light and dark mode. Teardown clears the handler first so an in-flight KVO
// callback is a no-op.
func (a *App) setupThemeObserver() {
	darwin.SetThemeChangeHandler(func(isDark bool) {
		a.HandleThemeChange(isDark)
	})
	darwin.StartThemeObserver()

	a.observerMu.Lock()
	defer a.observerMu.Unlock()

	a.themeObserverStop = func() {
		darwin.SetThemeChangeHandler(nil)
		darwin.StopThemeObserver()
	}
}
