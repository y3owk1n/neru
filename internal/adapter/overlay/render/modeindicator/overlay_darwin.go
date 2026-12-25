//go:build darwin

package modeindicator

import (
	"sync"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/overlayutil"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Overlay manages the rendering of mode indicator overlays using native platform APIs.
type Overlay struct {
	*overlayutil.Badge[modeDraw]

	indicatorConfig config.ModeIndicatorConfig
	// customLabels maps declared mode names to their indicator text. Their
	// colors use the shared UI defaults.
	customLabels map[string]string
	theme        config.ThemeProvider

	// configMu protects indicatorConfig from concurrent read/write.
	configMu sync.RWMutex
}

// modeDraw holds the draw inputs config doesn't supply.
type modeDraw struct {
	mode string
	x, y int
}

// NewOverlay creates a new mode indicator overlay instance with its own window.
func NewOverlay(
	indicatorCfg config.ModeIndicatorConfig,
	customLabels map[string]string,
	theme config.ThemeProvider,
	logger *zap.Logger,
) (*Overlay, error) {
	badge, err := overlayutil.NewBadge[modeDraw](logger)
	if err != nil {
		return nil, err
	}

	return &Overlay{
		Badge:           badge,
		indicatorConfig: indicatorCfg,
		customLabels:    customLabels,
		theme:           theme,
	}, nil
}

// DrawModeIndicator draws the label for mode (a domain.ModeName* string) at
// absolute Quartz coordinates. The native side clamps the badge to one
// display. Single goroutine only, since the badge refills its colors per
// mode. The single-poller guard enforces it.
func (o *Overlay) DrawModeIndicator(mode string, xCoordinate, yCoordinate int) {
	// Hold configMu.RLock for the whole draw so SetConfig can't race it.
	o.configMu.RLock()
	defer o.configMu.RUnlock()

	modeConfig := o.resolveModeConfig(mode)
	if modeConfig == nil || modeConfig.Text == "" {
		return
	}

	uiCfg := o.indicatorConfig.UI

	o.Draw(
		modeDraw{mode: mode, x: xCoordinate, y: yCoordinate},
		xCoordinate+uiCfg.IndicatorXOffset,
		yCoordinate+uiCfg.IndicatorYOffset,
		modeConfig.Text,
		mode,
		overlayutil.BadgeSizes{
			FontSize:     uiCfg.FontSize,
			BorderRadius: uiCfg.BorderRadius,
			BorderWidth:  uiCfg.BorderWidth,
			PaddingX:     uiCfg.PaddingX,
			PaddingY:     uiCfg.PaddingY,
		},
		func() overlayutil.BadgeColors {
			return overlayutil.BadgeColors{
				FontFamily: ports.ResolveFont(uiCfg.FontFamily),
				Background: modeConfig.BackgroundColor.ForThemeWithOverride(
					uiCfg.BackgroundColor,
					o.theme,
					config.ModeIndicatorBackgroundColorLight,
					config.ModeIndicatorBackgroundColorDark,
				),
				Text: modeConfig.TextColor.ForThemeWithOverride(
					uiCfg.TextColor,
					o.theme,
					config.ModeIndicatorTextColorLight,
					config.ModeIndicatorTextColorDark,
				),
				Border: modeConfig.BorderColor.ForThemeWithOverride(
					uiCfg.BorderColor,
					o.theme,
					config.ModeIndicatorBorderColorLight,
					config.ModeIndicatorBorderColorDark,
				),
			}
		},
	)
}

// SetConfig sets the overlay config and the declared modes' labels.
func (o *Overlay) SetConfig(
	indicatorCfg config.ModeIndicatorConfig,
	customLabels map[string]string,
) {
	o.configMu.Lock()
	o.indicatorConfig = indicatorCfg
	o.customLabels = customLabels
	o.configMu.Unlock()
	o.FreeCaches()
}

// resolveModeConfig returns the per-mode config for the given mode.
// Caller must hold configMu.RLock.
func (o *Overlay) resolveModeConfig(mode string) *config.ModeIndicatorModeConfig {
	switch mode {
	case domain.ModeNameHints:
		return &o.indicatorConfig.Hints
	case domain.ModeNameGrid:
		return &o.indicatorConfig.Grid
	case domain.ModeNameScroll:
		return &o.indicatorConfig.Scroll
	case domain.ModeNameRecursiveGrid:
		return &o.indicatorConfig.RecursiveGrid
	case domain.ModeNameBisect:
		return &o.indicatorConfig.Bisect
	case domain.ModeNameVim:
		return &o.indicatorConfig.Vim
	default:
		return customModeConfig(o.customLabels, mode)
	}
}
