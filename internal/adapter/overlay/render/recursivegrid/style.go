package recursivegrid

import (
	"image"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

const (
	minLineWidth = 1
)

// Style is the resolved visual styling for the recursive grid overlay.
type Style struct {
	lineColor                       string
	lineWidth                       int
	highlightColor                  string
	textColor                       string
	fontSize                        int
	fontFamily                      string
	minFontSize                     int
	labelBackground                 bool
	labelBackgroundColor            string
	labelBackgroundPaddingX         int
	labelBackgroundPaddingY         int
	labelBackgroundBorderRadius     int
	labelBackgroundBorderWidth      int
	labelChar                       string
	labelAutohideMultiplier         float64
	subKeyPreview                   bool
	subKeyPreviewFontSize           int
	subKeyPreviewAutohideMultiplier float64
	subKeyPreviewTextColor          string
	subKeyPreviewLabelChar          string

	// Packed ARGB forms of the colors above, parsed once to keep hex parsing
	// out of the per cell draw loops.
	lineColorARGB              uint32
	highlightColorARGB         uint32
	textColorARGB              uint32
	labelBackgroundColorARGB   uint32
	subKeyPreviewTextColorARGB uint32

	// Label and preview key size per font unit, measured once so fitting is
	// plain math on the keypress path.
	labelMetrics         badge.LabelMetrics
	subKeyPreviewMetrics badge.LabelMetrics
}

// StyleOptions builds a Style without a config, mostly for tests. The daemon
// uses BuildStyle.
type StyleOptions struct {
	LineColor                       string
	LineWidth                       int
	HighlightColor                  string
	TextColor                       string
	FontSize                        int
	FontFamily                      string
	MinFontSize                     int
	LabelBackground                 bool
	LabelBackgroundColor            string
	LabelBackgroundPaddingX         int
	LabelBackgroundPaddingY         int
	LabelBackgroundBorderRadius     int
	LabelBackgroundBorderWidth      int
	LabelChar                       string
	LabelAutohideMultiplier         float64
	SubKeyPreview                   bool
	SubKeyPreviewFontSize           int
	SubKeyPreviewAutohideMultiplier float64
	SubKeyPreviewTextColor          string
	SubKeyPreviewLabelChar          string
}

// NewStyle builds a Style from explicit values.
func NewStyle(opts StyleOptions) Style {
	return Style{
		lineColor:                       opts.LineColor,
		lineWidth:                       opts.LineWidth,
		highlightColor:                  opts.HighlightColor,
		textColor:                       opts.TextColor,
		fontSize:                        opts.FontSize,
		fontFamily:                      opts.FontFamily,
		minFontSize:                     opts.MinFontSize,
		labelBackground:                 opts.LabelBackground,
		labelBackgroundColor:            opts.LabelBackgroundColor,
		labelBackgroundPaddingX:         opts.LabelBackgroundPaddingX,
		labelBackgroundPaddingY:         opts.LabelBackgroundPaddingY,
		labelBackgroundBorderRadius:     opts.LabelBackgroundBorderRadius,
		labelBackgroundBorderWidth:      opts.LabelBackgroundBorderWidth,
		labelChar:                       opts.LabelChar,
		labelAutohideMultiplier:         opts.LabelAutohideMultiplier,
		subKeyPreview:                   opts.SubKeyPreview,
		subKeyPreviewFontSize:           opts.SubKeyPreviewFontSize,
		subKeyPreviewAutohideMultiplier: opts.SubKeyPreviewAutohideMultiplier,
		subKeyPreviewTextColor:          opts.SubKeyPreviewTextColor,
		subKeyPreviewLabelChar:          opts.SubKeyPreviewLabelChar,
	}.packColors()
}

// LineColor returns the cell border color as a hex string.
func (s Style) LineColor() string {
	return s.lineColor
}

// LineWidth returns the configured cell border width.
func (s Style) LineWidth() int {
	return s.lineWidth
}

// HighlightColor returns the active-cell highlight as a hex string.
func (s Style) HighlightColor() string {
	return s.highlightColor
}

// TextColor returns the label color as a hex string.
func (s Style) TextColor() string {
	return s.textColor
}

// FontSize returns the label font size in points.
func (s Style) FontSize() int {
	return s.fontSize
}

// FontFamily returns the resolved label font family.
func (s Style) FontFamily() string {
	return s.fontFamily
}

// LabelBackground reports whether labels are drawn on a background plate.
func (s Style) LabelBackground() bool {
	return s.labelBackground
}

// LabelBackgroundColor returns the label plate color as a hex string.
func (s Style) LabelBackgroundColor() string {
	return s.labelBackgroundColor
}

// LabelBackgroundPaddingX returns the label plate's horizontal padding.
func (s Style) LabelBackgroundPaddingX() int {
	return s.labelBackgroundPaddingX
}

// LabelBackgroundPaddingY returns the label plate's vertical padding.
func (s Style) LabelBackgroundPaddingY() int {
	return s.labelBackgroundPaddingY
}

// LabelBackgroundBorderRadius returns the label plate's corner radius.
func (s Style) LabelBackgroundBorderRadius() int {
	return s.labelBackgroundBorderRadius
}

// LabelBackgroundBorderWidth returns the label plate's border width.
func (s Style) LabelBackgroundBorderWidth() int {
	return s.labelBackgroundBorderWidth
}

// LabelChar returns the character set labels are drawn from.
func (s Style) LabelChar() string {
	return s.labelChar
}

// SubKeyPreviewLabelChar returns the character set the preview uses.
func (s Style) SubKeyPreviewLabelChar() string {
	return s.subKeyPreviewLabelChar
}

// SubKeyPreview reports whether the next level's keys are previewed.
func (s Style) SubKeyPreview() bool {
	return s.subKeyPreview
}

// LabelFontSizeIn returns the label size for one draw and whether labels show.
// font_size is the ceiling. The label shrinks to fit the cell with
// label_autohide_multiplier room, and hides below min_font_size (see
// badge.FontFit). cells are in device pixels, and scale is device pixels per
// font unit. The smallest cell decides. All three backends call this
// (ADR 0007).
func (s Style) LabelFontSizeIn(scale float64, cells ...image.Rectangle) (float64, bool) {
	return s.labelFit().SizeAcross(scale, cells...)
}

// SubKeyPreviewTextColor returns the preview label color as a hex string.
func (s Style) SubKeyPreviewTextColor() string {
	return s.subKeyPreviewTextColor
}

// BuildStyle resolves the recursive grid style from config and the active
// theme.
func BuildStyle(cfg config.RecursiveGridConfig, theme config.ThemeProvider) Style {
	return Style{
		lineColor: cfg.UI.LineColor.ForTheme(
			theme,
			config.RecursiveGridLineColorLight,
			config.RecursiveGridLineColorDark,
		),
		lineWidth: cfg.UI.LineWidth,
		highlightColor: cfg.UI.HighlightColor.ForTheme(
			theme,
			config.RecursiveGridHighlightColorLight,
			config.RecursiveGridHighlightColorDark,
		),
		textColor: cfg.UI.TextColor.ForTheme(
			theme,
			config.RecursiveGridTextColorLight,
			config.RecursiveGridTextColorDark,
		),
		fontSize:        cfg.UI.FontSize,
		fontFamily:      ports.ResolveFont(cfg.UI.FontFamily),
		labelBackground: cfg.UI.LabelBackground,
		labelBackgroundColor: cfg.UI.LabelBackgroundColor.ForTheme(
			theme,
			config.RecursiveGridLabelBackgroundColorLight,
			config.RecursiveGridLabelBackgroundColorDark,
		),
		labelBackgroundPaddingX:         cfg.UI.LabelBackgroundPaddingX,
		labelBackgroundPaddingY:         cfg.UI.LabelBackgroundPaddingY,
		labelBackgroundBorderRadius:     cfg.UI.LabelBackgroundBorderRadius,
		labelBackgroundBorderWidth:      cfg.UI.LabelBackgroundBorderWidth,
		labelChar:                       cfg.UI.LabelChar,
		labelAutohideMultiplier:         cfg.UI.LabelAutohideMultiplier,
		subKeyPreview:                   cfg.UI.SubKeyPreview,
		subKeyPreviewFontSize:           cfg.UI.SubKeyPreviewFontSize,
		subKeyPreviewAutohideMultiplier: cfg.UI.SubKeyPreviewAutohideMultiplier,
		subKeyPreviewTextColor: cfg.UI.SubKeyPreviewTextColor.ForTheme(
			theme,
			config.RecursiveGridSubKeyPreviewTextColorLight,
			config.RecursiveGridSubKeyPreviewTextColorDark,
		),
		subKeyPreviewLabelChar: cfg.UI.SubKeyPreviewLabelChar,
		minFontSize:            cfg.UI.MinFontSize,
	}.packColors().measureLabels(cfg.AllKeysIncludingLayers())
}

// LineWidthF returns the cell border width as a float, clamped so a hairline
// stays visible.
func (s Style) LineWidthF() float64 { return float64(max(s.lineWidth, minLineWidth)) }

// LabelFontSize returns the label font size as a float.
func (s Style) LabelFontSize() float64 { return float64(s.fontSize) }

// SubKeyPreviewFontSizeF returns the preview font size as a float, clamped to
// stay renderable.
func (s Style) SubKeyPreviewFontSizeF() float64 {
	return float64(max(s.subKeyPreviewFontSize, minLineWidth))
}

// LabelBackgroundBorderWidthF returns the label background border width as a
// non-negative float.
func (s Style) LabelBackgroundBorderWidthF() float64 {
	return float64(max(s.labelBackgroundBorderWidth, 0))
}

// LineColorARGB returns the cell border color as packed ARGB.
func (s Style) LineColorARGB() uint32 { return s.lineColorARGB }

// HighlightColorARGB returns the highlight color as packed ARGB.
func (s Style) HighlightColorARGB() uint32 { return s.highlightColorARGB }

// TextColorARGB returns the label color as packed ARGB.
func (s Style) TextColorARGB() uint32 { return s.textColorARGB }

// LabelBackgroundColorARGB returns the label background as packed ARGB.
func (s Style) LabelBackgroundColorARGB() uint32 { return s.labelBackgroundColorARGB }

// SubKeyPreviewTextColorARGB returns the preview label color as packed ARGB.
func (s Style) SubKeyPreviewTextColorARGB() uint32 { return s.subKeyPreviewTextColorARGB }

// packColors fills the ARGB fields from the hex ones. Both constructors call
// it last.
func (s Style) packColors() Style {
	s.lineColorARGB = badge.ParseHexARGB(s.lineColor)
	s.highlightColorARGB = badge.ParseHexARGB(s.highlightColor)
	s.textColorARGB = badge.ParseHexARGB(s.textColor)
	s.labelBackgroundColorARGB = badge.ParseHexARGB(s.labelBackgroundColor)
	s.subKeyPreviewTextColorARGB = badge.ParseHexARGB(s.subKeyPreviewTextColor)

	return s
}

// labelFit is the fit rule with this style's label settings.
func (s Style) labelFit() badge.FontFit {
	fit := badge.FontFit{
		Requested:  s.LabelFontSize(),
		Floor:      float64(s.minFontSize),
		Multiplier: s.labelAutohideMultiplier,
		Metrics:    s.labelMetrics,
	}

	if s.labelBackground {
		// The plate has to fit. Padding is resolved at the configured size,
		// which a smaller font never exceeds, and in points, as the fit is.
		border := s.LabelBackgroundBorderWidthF()
		padX, padY := badge.HintPadding(
			fit.Requested, s.labelBackgroundPaddingX, s.labelBackgroundPaddingY, 1,
		)
		fit.PadX = float64(padX) + border
		fit.PadY = float64(padY) + border
	}

	return fit
}

// widestCommonLabel is used for keys the style can't see, such as bisect's
// or the fallback keys of a region too small for its shape.
const widestCommonLabel = "W"

// measureLabels fills the label metrics from the platform text layer, so it
// runs at style build and never in a draw. Labels are upper case, one key per
// cell, unless label_char replaces them.
func (s Style) measureLabels(keys string) Style {
	// Splitting on "" cuts at every UTF-8 sequence.
	alphabet := strings.Split(widestCommonLabel+strings.ToUpper(keys), "")

	labels := alphabet
	if s.labelChar != "" {
		labels = []string{s.labelChar}
	}

	previews := alphabet
	if s.subKeyPreviewLabelChar != "" {
		previews = []string{s.subKeyPreviewLabelChar}
	}

	s.labelMetrics = badge.MeasureLabels(labels, s.fontFamily, s.LabelFontSize(), false)
	s.subKeyPreviewMetrics = badge.MeasureLabels(
		previews, s.fontFamily, s.SubKeyPreviewFontSizeF(), false,
	)

	return s
}
