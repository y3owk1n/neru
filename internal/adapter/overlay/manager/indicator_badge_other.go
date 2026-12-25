//go:build !darwin

package manager

import (
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/modeindicator"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/stickyindicator"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// IndicatorBadge holds what the Linux and Windows managers need to draw an
// indicator badge. Colors are ARGB, resolved for the theme at draw time.
// Sizes are config pixels before any display scale.
type IndicatorBadge struct {
	Background, Border, Text uint32

	// FontFamily is resolved (ports.ResolveFont).
	FontFamily string
	// FontSize is at least 1 and BorderWidth at least 0.
	FontSize, BorderWidth int
	PaddingX, PaddingY    int
	BorderRadius          int
	OffsetX, OffsetY      int
}

// ModeIndicatorBadge returns the label and badge for mode, or false when the
// mode shows no indicator.
func ModeIndicatorBadge(
	mode string,
	overlay *modeindicator.Overlay,
) (string, IndicatorBadge, bool) {
	label := overlay.ResolveLabelText(mode)
	if label == "" {
		return "", IndicatorBadge{}, false
	}

	// Checked again since a reload can land between the two reads.
	modeCfg, ok := overlay.ResolveModeConfig(mode)
	if !ok || !modeCfg.Enabled {
		return "", IndicatorBadge{}, false
	}

	uiCfg := overlay.IndicatorConfig().UI
	theme := overlay.ThemeProvider()

	return label, IndicatorBadge{
		Background: badge.ParseHexARGB(modeCfg.BackgroundColor.ForThemeWithOverride(
			uiCfg.BackgroundColor, theme,
			config.ModeIndicatorBackgroundColorLight, config.ModeIndicatorBackgroundColorDark,
		)),
		Border: badge.ParseHexARGB(modeCfg.BorderColor.ForThemeWithOverride(
			uiCfg.BorderColor, theme,
			config.ModeIndicatorBorderColorLight, config.ModeIndicatorBorderColorDark,
		)),
		Text: badge.ParseHexARGB(modeCfg.TextColor.ForThemeWithOverride(
			uiCfg.TextColor, theme,
			config.ModeIndicatorTextColorLight, config.ModeIndicatorTextColorDark,
		)),
		FontFamily:   ports.ResolveFont(uiCfg.FontFamily),
		FontSize:     max(uiCfg.FontSize, 1),
		BorderWidth:  max(uiCfg.BorderWidth, 0),
		PaddingX:     uiCfg.PaddingX,
		PaddingY:     uiCfg.PaddingY,
		BorderRadius: uiCfg.BorderRadius,
		OffsetX:      uiCfg.IndicatorXOffset,
		OffsetY:      uiCfg.IndicatorYOffset,
	}, true
}

// StickyIndicatorBadge returns the sticky modifiers badge.
func StickyIndicatorBadge(overlay *stickyindicator.Overlay) IndicatorBadge {
	uiCfg := overlay.UIConfig()
	theme := overlay.ThemeProvider()

	return IndicatorBadge{
		Background: badge.ParseHexARGB(uiCfg.BackgroundColor.ForTheme(
			theme,
			config.StickyModifiersBackgroundColorLight,
			config.StickyModifiersBackgroundColorDark,
		)),
		Border: badge.ParseHexARGB(uiCfg.BorderColor.ForTheme(
			theme, config.StickyModifiersBorderColorLight, config.StickyModifiersBorderColorDark,
		)),
		Text: badge.ParseHexARGB(uiCfg.TextColor.ForTheme(
			theme, config.StickyModifiersTextColorLight, config.StickyModifiersTextColorDark,
		)),
		FontFamily:   ports.ResolveFont(uiCfg.FontFamily),
		FontSize:     max(uiCfg.FontSize, 1),
		BorderWidth:  max(uiCfg.BorderWidth, 0),
		PaddingX:     uiCfg.PaddingX,
		PaddingY:     uiCfg.PaddingY,
		BorderRadius: uiCfg.BorderRadius,
		OffsetX:      uiCfg.IndicatorXOffset,
		OffsetY:      uiCfg.IndicatorYOffset,
	}
}
