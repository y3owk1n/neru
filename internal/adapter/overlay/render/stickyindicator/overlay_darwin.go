//go:build darwin

package stickyindicator

import (
	"sync"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/overlayutil"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Overlay manages the rendering of sticky modifiers indicator overlay.
type Overlay struct {
	*overlayutil.Badge[stickyDraw]

	uiConfig config.StickyModifiersUI
	theme    config.ThemeProvider

	configMu sync.RWMutex
}

// stickyDraw holds the sticky indicator draw inputs that the configuration
// does not supply.
type stickyDraw struct {
	symbols string
	x, y    int
}

// NewOverlay creates a new sticky modifiers indicator overlay.
func NewOverlay(
	uiConfig config.StickyModifiersUI,
	theme config.ThemeProvider,
	logger *zap.Logger,
) (*Overlay, error) {
	badge, err := overlayutil.NewBadge[stickyDraw](logger)
	if err != nil {
		return nil, err
	}

	return &Overlay{Badge: badge, uiConfig: uiConfig, theme: theme}, nil
}

// Draw draws the sticky modifier symbols near the cursor, given in absolute
// Quartz coordinates. It uses a small window around the badge to save backing
// store, clamped natively to one display to avoid multi monitor flicker. The
// configured offsets are applied here. Call Show before Draw.
func (o *Overlay) Draw(xCoordinate, yCoordinate int, symbols string) {
	if symbols == "" {
		return
	}

	// Hold configMu for the whole draw so SetConfig can't write uiConfig.
	o.configMu.RLock()
	defer o.configMu.RUnlock()

	uiCfg := o.uiConfig

	o.Badge.Draw(
		stickyDraw{symbols: symbols, x: xCoordinate, y: yCoordinate},
		xCoordinate+uiCfg.IndicatorXOffset,
		yCoordinate+uiCfg.IndicatorYOffset,
		symbols,
		"",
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
				Background: uiCfg.BackgroundColor.ForTheme(
					o.theme,
					config.StickyModifiersBackgroundColorLight,
					config.StickyModifiersBackgroundColorDark,
				),
				Text: uiCfg.TextColor.ForTheme(
					o.theme,
					config.StickyModifiersTextColorLight,
					config.StickyModifiersTextColorDark,
				),
				Border: uiCfg.BorderColor.ForTheme(
					o.theme,
					config.StickyModifiersBorderColorLight,
					config.StickyModifiersBorderColorDark,
				),
			}
		},
	)
}

// SetConfig updates the overlay configuration.
func (o *Overlay) SetConfig(uiCfg config.StickyModifiersUI) {
	o.configMu.Lock()
	o.uiConfig = uiCfg
	o.configMu.Unlock()

	o.FreeCaches()
}
