//go:build !darwin

package modeindicator

import (
	"sync"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
)

// Overlay is the non-darwin mode indicator. The overlay manager draws on its
// native surface (Cairo on Linux, GDI on Windows). This holds config and theme
// and resolves the per-mode label.
type Overlay struct {
	indicatorConfig config.ModeIndicatorConfig
	// customLabels maps declared mode names to their indicator text.
	customLabels map[string]string
	theme        config.ThemeProvider
	logger       *zap.Logger
	configMu     sync.RWMutex
}

// NewOverlay creates a new mode indicator overlay instance with its own window (non-darwin stub).
func NewOverlay(
	indicatorCfg config.ModeIndicatorConfig,
	customLabels map[string]string,
	theme config.ThemeProvider,
	logger *zap.Logger,
) (*Overlay, error) {
	return &Overlay{
		indicatorConfig: indicatorCfg,
		customLabels:    customLabels,
		theme:           theme,
		logger:          logger,
	}, nil
}

// DrawModeIndicator returns CodeNotSupported. Off darwin the manager draws
// the badge on its shared surface.
func (o *Overlay) DrawModeIndicator(_ string) error {
	return derrors.New(
		derrors.CodeNotSupported,
		"mode indicator drawing is handled by the overlay manager's native surface off darwin",
	)
}

// Show shows the mode indicator overlay (non-darwin stub).
func (o *Overlay) Show() {}

// Hide hides the mode indicator overlay (non-darwin stub).
func (o *Overlay) Hide() {}

// Clear clears the mode indicator overlay (non-darwin stub).
func (o *Overlay) Clear() {}

// ResizeToActiveScreen resizes the mode indicator overlay to the active screen (non-darwin stub).
func (o *Overlay) ResizeToActiveScreen() {}

// Destroy destroys the mode indicator overlay (non-darwin stub).
func (o *Overlay) Destroy() {}

// SetConfig updates the indicator configuration and the labels of the declared
// modes (non-darwin stub).
func (o *Overlay) SetConfig(cfg config.ModeIndicatorConfig, customLabels map[string]string) {
	o.configMu.Lock()
	defer o.configMu.Unlock()

	o.indicatorConfig = cfg
	o.customLabels = customLabels
}

// IndicatorConfig returns the indicator configuration (non-darwin stub).
func (o *Overlay) IndicatorConfig() config.ModeIndicatorConfig {
	o.configMu.RLock()
	defer o.configMu.RUnlock()

	return o.indicatorConfig
}

// ThemeProvider returns the active theme provider used to resolve colors.
func (o *Overlay) ThemeProvider() config.ThemeProvider {
	return o.theme
}

// ResolveLabelText returns the indicator label for mode on non-darwin
// platforms. Empty when the mode's indicator is disabled. Empty text falls
// back to the mode name.
func (o *Overlay) ResolveLabelText(mode string) string {
	o.configMu.RLock()
	defer o.configMu.RUnlock()

	modeCfg := o.resolveModeConfigLocked(mode)
	if modeCfg == nil || !modeCfg.Enabled {
		return ""
	}

	if modeCfg.Text != "" {
		return modeCfg.Text
	}

	return mode
}

// ResolveModeConfig returns the configured per-mode indicator settings.
func (o *Overlay) ResolveModeConfig(mode string) (config.ModeIndicatorModeConfig, bool) {
	o.configMu.RLock()
	defer o.configMu.RUnlock()

	modeCfg := o.resolveModeConfigLocked(mode)
	if modeCfg == nil {
		return config.ModeIndicatorModeConfig{}, false
	}

	return *modeCfg, true
}

func (o *Overlay) resolveModeConfigLocked(mode string) *config.ModeIndicatorModeConfig {
	switch mode {
	case "hints":
		return &o.indicatorConfig.Hints
	case "grid":
		return &o.indicatorConfig.Grid
	case "scroll":
		return &o.indicatorConfig.Scroll
	case "recursive_grid":
		return &o.indicatorConfig.RecursiveGrid
	case "bisect":
		return &o.indicatorConfig.Bisect
	case "vim":
		return &o.indicatorConfig.Vim
	default:
		return customModeConfig(o.customLabels, mode)
	}
}
