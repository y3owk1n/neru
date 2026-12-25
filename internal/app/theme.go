package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

// bridgeThemeProvider implements config.ThemeProvider using a SystemPort.
type bridgeThemeProvider struct {
	systemPort ports.SystemPort
}

// IsDarkMode reports whether dark mode is active.
func (b *bridgeThemeProvider) IsDarkMode() bool {
	if b.systemPort == nil {
		return false
	}

	return b.systemPort.IsDarkMode()
}

// newThemeProvider creates a theme provider backed by systemPort.
func newThemeProvider(systemPort ports.SystemPort) *bridgeThemeProvider {
	return &bridgeThemeProvider{systemPort: systemPort}
}

// HandleThemeChange handles a system appearance change. The overlay
// re-resolves its styles and the mode handler redraws the open mode.
func (a *App) HandleThemeChange(isDark bool) {
	a.logger.Debug("System theme changed",
		zap.Bool("is_dark", isDark))

	if a.overlayPort != nil {
		a.overlayPort.RefreshStyles()
	}

	if a.modes != nil {
		a.modes.RefreshActiveModeForThemeChange()
	}
}
