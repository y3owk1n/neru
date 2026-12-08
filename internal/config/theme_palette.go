package config

import "strings"

const (
	defaultThemeLightSurface     = "#EEF2FF"
	defaultThemeLightAccent      = "#465FBC"
	defaultThemeLightAccentAlt   = "#0B2377"
	defaultThemeLightOnAccentAlt = "#F8FAFF"
	defaultThemeLightText        = "#17327A"

	defaultThemeDarkSurface     = "#0A1338"
	defaultThemeDarkAccent      = "#6E82D6"
	defaultThemeDarkAccentAlt   = "#8FA2F0"
	defaultThemeDarkOnAccentAlt = "#081022"
	defaultThemeDarkText        = "#E8EEFF"

	shortHexColorLength = 4
	rgbHexColorLength   = 7
	argbHexColorLength  = 9
)

var (
	// VirtualPointerTextColorLight is the fallback light text color for the virtual pointer char.
	VirtualPointerTextColorLight = solidRGBHex(defaultThemeLightAccentAlt)
	// VirtualPointerTextColorDark is the fallback dark text color for the virtual pointer char.
	VirtualPointerTextColorDark = solidRGBHex(defaultThemeDarkAccentAlt)

	// HintsBackgroundColorLight is the fallback light background color for hints.
	HintsBackgroundColorLight = applyAlpha(defaultThemeLightSurface, "F2")
	// HintsBackgroundColorDark is the fallback dark background color for hints.
	HintsBackgroundColorDark = applyAlpha(defaultThemeDarkSurface, "F2")
	// HintsTextColorLight is the fallback light text color for hints.
	HintsTextColorLight = solidRGBHex(defaultThemeLightText)
	// HintsTextColorDark is the fallback dark text color for hints.
	HintsTextColorDark = solidRGBHex(defaultThemeDarkText)
	// HintsMatchedTextColorLight is the fallback light matched text color for hints.
	HintsMatchedTextColorLight = solidRGBHex(defaultThemeLightAccentAlt)
	// HintsMatchedTextColorDark is the fallback dark matched text color for hints.
	HintsMatchedTextColorDark = solidRGBHex(defaultThemeDarkAccentAlt)
	// HintsBorderColorLight is the fallback light border color for hints.
	HintsBorderColorLight = solidRGBHex(defaultThemeLightAccent)
	// HintsBorderColorDark is the fallback dark border color for hints.
	HintsBorderColorDark = solidRGBHex(defaultThemeDarkAccent)
	// HintsBoundaryBackgroundColorLight is the fallback light fill color for hint target boundaries.
	HintsBoundaryBackgroundColorLight = applyAlpha(defaultThemeLightAccent, "1A")
	// HintsBoundaryBackgroundColorDark is the fallback dark fill color for hint target boundaries.
	HintsBoundaryBackgroundColorDark = applyAlpha(defaultThemeDarkAccentAlt, "1A")
	// HintsBoundaryBorderColorLight is the fallback light stroke color for hint target boundaries.
	HintsBoundaryBorderColorLight = applyAlpha(defaultThemeLightAccent, "73")
	// HintsBoundaryBorderColorDark is the fallback dark stroke color for hint target boundaries.
	HintsBoundaryBorderColorDark = applyAlpha(defaultThemeDarkAccentAlt, "73")

	// GridBackgroundColorLight is the fallback light background color for grid cells.
	GridBackgroundColorLight = applyAlpha(defaultThemeLightSurface, "99")
	// GridBackgroundColorDark is the fallback dark background color for grid cells.
	GridBackgroundColorDark = applyAlpha(defaultThemeDarkSurface, "99")
	// GridTextColorLight is the fallback light text color for grid cells.
	GridTextColorLight = solidRGBHex(defaultThemeLightText)
	// GridTextColorDark is the fallback dark text color for grid cells.
	GridTextColorDark = solidRGBHex(defaultThemeDarkText)
	// GridMatchedTextColorLight is the fallback light matched text color for grid cells.
	GridMatchedTextColorLight = solidRGBHex(defaultThemeLightOnAccentAlt)
	// GridMatchedTextColorDark is the fallback dark matched text color for grid cells.
	GridMatchedTextColorDark = solidRGBHex(defaultThemeDarkOnAccentAlt)
	// GridMatchedBackgroundColorLight is the fallback light matched background color for grid cells.
	GridMatchedBackgroundColorLight = applyAlpha(defaultThemeLightAccent, "73")
	// GridMatchedBackgroundColorDark is the fallback dark matched background color for grid cells.
	GridMatchedBackgroundColorDark = applyAlpha(defaultThemeDarkAccentAlt, "B3")
	// GridMatchedBorderColorLight is the fallback light matched border color for grid cells.
	GridMatchedBorderColorLight = applyAlpha(defaultThemeLightAccent, "99")
	// GridMatchedBorderColorDark is the fallback dark matched border color for grid cells.
	GridMatchedBorderColorDark = applyAlpha(defaultThemeDarkAccentAlt, "B3")
	// GridBorderColorLight is the fallback light border color for grid cells.
	GridBorderColorLight = applyAlpha(defaultThemeLightAccent, "99")
	// GridBorderColorDark is the fallback dark border color for grid cells.
	GridBorderColorDark = applyAlpha(defaultThemeDarkAccent, "99")

	// RecursiveGridLineColorLight is the fallback light line color for recursive grid.
	RecursiveGridLineColorLight = solidRGBHex(defaultThemeLightAccent)
	// RecursiveGridLineColorDark is the fallback dark line color for recursive grid.
	RecursiveGridLineColorDark = solidRGBHex(defaultThemeDarkAccent)
	// RecursiveGridHighlightColorLight is the fallback light highlight color for recursive grid.
	RecursiveGridHighlightColorLight = applyAlpha(defaultThemeLightAccentAlt, "4D")
	// RecursiveGridHighlightColorDark is the fallback dark highlight color for recursive grid.
	RecursiveGridHighlightColorDark = applyAlpha(defaultThemeDarkAccentAlt, "4D")
	// RecursiveGridTextColorLight is the fallback light text color for recursive grid.
	RecursiveGridTextColorLight = solidRGBHex(defaultThemeLightAccent)
	// RecursiveGridTextColorDark is the fallback dark text color for recursive grid.
	RecursiveGridTextColorDark = solidRGBHex(defaultThemeDarkAccent)
	// RecursiveGridLabelBackgroundColorLight is the fallback light label background color for recursive grid.
	RecursiveGridLabelBackgroundColorLight = solidRGBHex(defaultThemeLightSurface)
	// RecursiveGridLabelBackgroundColorDark is the fallback dark label background color for recursive grid.
	RecursiveGridLabelBackgroundColorDark = solidRGBHex(defaultThemeDarkSurface)
	// RecursiveGridSubKeyPreviewTextColorLight is the fallback light sub-key preview text color.
	RecursiveGridSubKeyPreviewTextColorLight = solidRGBHex(defaultThemeLightAccent)
	// RecursiveGridSubKeyPreviewTextColorDark is the fallback dark sub-key preview text color.
	RecursiveGridSubKeyPreviewTextColorDark = solidRGBHex(defaultThemeDarkAccent)

	// ModeIndicatorBackgroundColorLight is the fallback light background color for the mode indicator.
	ModeIndicatorBackgroundColorLight = applyAlpha(defaultThemeLightSurface, "F2")
	// ModeIndicatorBackgroundColorDark is the fallback dark background color for the mode indicator.
	ModeIndicatorBackgroundColorDark = applyAlpha(defaultThemeDarkSurface, "F2")
	// ModeIndicatorTextColorLight is the fallback light text color for the mode indicator.
	ModeIndicatorTextColorLight = solidRGBHex(defaultThemeLightText)
	// ModeIndicatorTextColorDark is the fallback dark text color for the mode indicator.
	ModeIndicatorTextColorDark = solidRGBHex(defaultThemeDarkText)
	// ModeIndicatorBorderColorLight is the fallback light border color for the mode indicator.
	ModeIndicatorBorderColorLight = solidRGBHex(defaultThemeLightAccent)
	// ModeIndicatorBorderColorDark is the fallback dark border color for the mode indicator.
	ModeIndicatorBorderColorDark = solidRGBHex(defaultThemeDarkAccent)

	// MouseActionBackgroundColorLight is the fallback light fill color for mouse action indicators.
	MouseActionBackgroundColorLight = applyAlpha(defaultThemeLightAccentAlt, "30")
	// MouseActionBackgroundColorDark is the fallback dark fill color for mouse action indicators.
	MouseActionBackgroundColorDark = applyAlpha(defaultThemeDarkAccentAlt, "30")
	// MouseActionBorderColorLight is the fallback light border color for mouse action indicators.
	MouseActionBorderColorLight = solidRGBHex(defaultThemeLightAccentAlt)
	// MouseActionBorderColorDark is the fallback dark border color for mouse action indicators.
	MouseActionBorderColorDark = solidRGBHex(defaultThemeDarkAccentAlt)

	// StickyModifiersBackgroundColorLight is the fallback light background color for sticky modifiers.
	StickyModifiersBackgroundColorLight = applyAlpha(defaultThemeLightSurface, "F2")
	// StickyModifiersBackgroundColorDark is the fallback dark background color for sticky modifiers.
	StickyModifiersBackgroundColorDark = applyAlpha(defaultThemeDarkSurface, "F2")
	// StickyModifiersTextColorLight is the fallback light text color for sticky modifiers.
	StickyModifiersTextColorLight = solidRGBHex(defaultThemeLightText)
	// StickyModifiersTextColorDark is the fallback dark text color for sticky modifiers.
	StickyModifiersTextColorDark = solidRGBHex(defaultThemeDarkText)
	// StickyModifiersBorderColorLight is the fallback light border color for sticky modifiers.
	StickyModifiersBorderColorLight = solidRGBHex(defaultThemeLightAccent)
	// StickyModifiersBorderColorDark is the fallback dark border color for sticky modifiers.
	StickyModifiersBorderColorDark = solidRGBHex(defaultThemeDarkAccent)

	// MonitorSelectBackgroundColorLight is the fallback light background color for monitor select badges.
	MonitorSelectBackgroundColorLight = applyAlpha(defaultThemeLightSurface, "F2")
	// MonitorSelectBackgroundColorDark is the fallback dark background color for monitor select badges.
	MonitorSelectBackgroundColorDark = applyAlpha(defaultThemeDarkSurface, "F2")
	// MonitorSelectTextColorLight is the fallback light text color for monitor select labels.
	MonitorSelectTextColorLight = solidRGBHex(defaultThemeLightText)
	// MonitorSelectTextColorDark is the fallback dark text color for monitor select labels.
	MonitorSelectTextColorDark = solidRGBHex(defaultThemeDarkText)
	// MonitorSelectMatchedTextColorLight is the fallback light matched-text color for monitor select labels.
	MonitorSelectMatchedTextColorLight = solidRGBHex(defaultThemeLightAccentAlt)
	// MonitorSelectMatchedTextColorDark is the fallback dark matched-text color for monitor select labels.
	MonitorSelectMatchedTextColorDark = solidRGBHex(defaultThemeDarkAccentAlt)
	// MonitorSelectBorderColorLight is the fallback light border color for monitor select badges.
	MonitorSelectBorderColorLight = solidRGBHex(defaultThemeLightAccent)
	// MonitorSelectBorderColorDark is the fallback dark border color for monitor select badges.
	MonitorSelectBorderColorDark = solidRGBHex(defaultThemeDarkAccent)
	// MonitorSelectBackdropColorLight is the fallback light backdrop tint for monitor select panels.
	MonitorSelectBackdropColorLight = applyAlpha("#000000", "33")
	// MonitorSelectBackdropColorDark is the fallback dark backdrop tint for monitor select panels.
	MonitorSelectBackdropColorDark = applyAlpha("#000000", "66")
	// MonitorSelectSubtitleTextColorLight is the fallback light subtitle text color for monitor select badges.
	MonitorSelectSubtitleTextColorLight = applyAlpha(defaultThemeLightText, "B3")
	// MonitorSelectSubtitleTextColorDark is the fallback dark subtitle text color for monitor select badges.
	MonitorSelectSubtitleTextColorDark = applyAlpha(defaultThemeDarkText, "B3")
)

func defaultThemeConfig() ThemeConfig {
	return ThemeConfig{
		Light: ThemePalette{
			Surface:     defaultThemeLightSurface,
			Accent:      defaultThemeLightAccent,
			AccentAlt:   defaultThemeLightAccentAlt,
			OnAccentAlt: defaultThemeLightOnAccentAlt,
			Text:        defaultThemeLightText,
		},
		Dark: ThemePalette{
			Surface:     defaultThemeDarkSurface,
			Accent:      defaultThemeDarkAccent,
			AccentAlt:   defaultThemeDarkAccentAlt,
			OnAccentAlt: defaultThemeDarkOnAccentAlt,
			Text:        defaultThemeDarkText,
		},
	}
}

func expandHexRGB(color string) string {
	if len(color) != shortHexColorLength || color[0] != '#' {
		return ""
	}

	var builder strings.Builder
	builder.Grow(rgbHexColorLength)
	builder.WriteByte('#')

	for i := 1; i < len(color); i++ {
		builder.WriteByte(color[i])
		builder.WriteByte(color[i])
	}

	return builder.String()
}

func solidRGBHex(color string) string {
	switch len(color) {
	case shortHexColorLength:
		return expandHexRGB(color)
	case rgbHexColorLength:
		return color
	case argbHexColorLength:
		return "#" + color[3:]
	default:
		return ""
	}
}

func applyAlpha(color, alpha string) string {
	rgb := solidRGBHex(color)
	if rgb == "" || len(alpha) != 2 {
		return ""
	}

	return "#" + alpha + rgb[1:]
}

func mergeColorWithDefault(target *Color, fallback Color) {
	if target.Light == "" {
		target.Light = fallback.Light
	}

	if target.Dark == "" {
		target.Dark = fallback.Dark
	}
}

func themedColor(lightBase, darkBase, alpha string) Color {
	return Color{
		Light: applyAlpha(lightBase, alpha),
		Dark:  applyAlpha(darkBase, alpha),
	}
}

func solidThemedColor(lightBase, darkBase string) Color {
	return Color{
		Light: solidRGBHex(lightBase),
		Dark:  solidRGBHex(darkBase),
	}
}

// ResolveThemeDefaults derives component color defaults from the configured
// light/dark theme palettes. Explicit component colors are preserved.
func (c *Config) ResolveThemeDefaults() {
	light, dark := c.Theme.Light, c.Theme.Dark

	for _, row := range []struct {
		target   *Color
		fallback Color
	}{
		{&c.Hints.UI.BackgroundColor, themedColor(light.Surface, dark.Surface, "F2")},
		{&c.Hints.UI.TextColor, solidThemedColor(light.Text, dark.Text)},
		{&c.Hints.UI.MatchedTextColor, solidThemedColor(light.AccentAlt, dark.AccentAlt)},
		{&c.Hints.UI.BorderColor, solidThemedColor(light.Accent, dark.Accent)},
		{&c.Hints.SearchInputUI.BackgroundColor, themedColor(light.Surface, dark.Surface, "F2")},
		{&c.Hints.SearchInputUI.TextColor, solidThemedColor(light.Text, dark.Text)},
		{&c.Hints.SearchInputUI.BorderColor, solidThemedColor(light.Accent, dark.Accent)},
		{&c.Hints.BoundaryHighlight.BackgroundColor, themedColor(light.Accent, dark.AccentAlt, "1A")},
		{&c.Hints.BoundaryHighlight.BorderColor, themedColor(light.Accent, dark.AccentAlt, "73")},
		{&c.Grid.UI.BackgroundColor, themedColor(light.Surface, dark.Surface, "99")},
		{&c.Grid.UI.TextColor, solidThemedColor(light.Text, dark.Text)},
		{&c.Grid.UI.MatchedTextColor, Color{Light: solidRGBHex(light.OnAccentAlt), Dark: solidRGBHex(dark.OnAccentAlt)}},
		{&c.Grid.UI.MatchedBackgroundColor, Color{Light: applyAlpha(light.Accent, "73"), Dark: applyAlpha(dark.AccentAlt, "B3")}},
		{&c.Grid.UI.MatchedBorderColor, Color{Light: applyAlpha(light.Accent, "99"), Dark: applyAlpha(dark.AccentAlt, "B3")}},
		{&c.Grid.UI.BorderColor, themedColor(light.Accent, dark.Accent, "99")},
		{&c.RecursiveGrid.UI.LineColor, solidThemedColor(light.Accent, dark.Accent)},
		{&c.RecursiveGrid.UI.HighlightColor, themedColor(light.AccentAlt, dark.AccentAlt, "4D")},
		{&c.RecursiveGrid.UI.TextColor, solidThemedColor(light.Accent, dark.Accent)},
		{&c.RecursiveGrid.UI.LabelBackgroundColor, solidThemedColor(light.Surface, dark.Surface)},
		{&c.RecursiveGrid.UI.SubKeyPreviewTextColor, solidThemedColor(light.Accent, dark.Accent)},
		{&c.Bisect.UI.LineColor, solidThemedColor(light.Accent, dark.Accent)},
		{&c.Bisect.UI.HighlightColor, themedColor(light.AccentAlt, dark.AccentAlt, "4D")},
		{&c.Bisect.UI.TextColor, solidThemedColor(light.Accent, dark.Accent)},
		{&c.Bisect.UI.LabelBackgroundColor, solidThemedColor(light.Surface, dark.Surface)},
		{&c.Bisect.UI.SubKeyPreviewTextColor, solidThemedColor(light.Accent, dark.Accent)},
		{&c.VirtualPointer.UI.TextColor, solidThemedColor(light.AccentAlt, dark.AccentAlt)},
		{&c.ModeIndicator.UI.BackgroundColor, themedColor(light.Surface, dark.Surface, "F2")},
		{&c.ModeIndicator.UI.TextColor, solidThemedColor(light.Text, dark.Text)},
		{&c.ModeIndicator.UI.BorderColor, solidThemedColor(light.Accent, dark.Accent)},
		{&c.MouseAction.UI.BackgroundColor, themedColor(light.AccentAlt, dark.AccentAlt, "30")},
		{&c.MouseAction.UI.BorderColor, solidThemedColor(light.AccentAlt, dark.AccentAlt)},
		{&c.StickyModifiers.UI.BackgroundColor, themedColor(light.Surface, dark.Surface, "F2")},
		{&c.StickyModifiers.UI.TextColor, solidThemedColor(light.Text, dark.Text)},
		{&c.StickyModifiers.UI.BorderColor, solidThemedColor(light.Accent, dark.Accent)},
		{&c.MonitorSelect.UI.BackgroundColor, themedColor(light.Surface, dark.Surface, "F2")},
		{&c.MonitorSelect.UI.TextColor, solidThemedColor(light.Text, dark.Text)},
		{&c.MonitorSelect.UI.MatchedTextColor, solidThemedColor(light.AccentAlt, dark.AccentAlt)},
		{&c.MonitorSelect.UI.BorderColor, solidThemedColor(light.Accent, dark.Accent)},
		{&c.MonitorSelect.UI.BackdropColor, Color{Light: applyAlpha("#000000", "33"), Dark: applyAlpha("#000000", "66")}},
		{&c.MonitorSelect.UI.SubtitleTextColor, Color{Light: applyAlpha(light.Text, "B3"), Dark: applyAlpha(dark.Text, "B3")}},
		{&c.Vim.UI.CursorColor, solidThemedColor(light.Accent, dark.AccentAlt)},
		{&c.Vim.UI.SelectionColor, themedColor(light.Accent, dark.AccentAlt, "40")},
		{&c.Vim.UI.MatchColor, themedColor(light.AccentAlt, dark.AccentAlt, "CC")},
		{&c.Vim.UI.ContainerColor, themedColor(light.Accent, dark.AccentAlt, "73")},
		{&c.Vim.UI.StatusBackgroundColor, themedColor(light.Surface, dark.Surface, "F2")},
		{&c.Vim.UI.StatusTextColor, solidThemedColor(light.Text, dark.Text)},
	} {
		mergeColorWithDefault(row.target, row.fallback)
	}
}
