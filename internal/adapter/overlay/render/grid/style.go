package grid

import (
	"image"
	"strings"
	"unicode/utf8"

	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
	"github.com/y3owk1n/neru/internal/config"
	domainGrid "github.com/y3owk1n/neru/internal/domain/grid"
	"github.com/y3owk1n/neru/internal/ports"
)

const (
	// minLineWidth keeps a hairline visible on backends that would otherwise
	// round a zero-width stroke away.
	minLineWidth = 1

	// minLabelFontSize is the smallest a grid label shrinks to. Grid labels
	// never hide. Below this they draw at this size and overhang.
	minLabelFontSize = 4

	// capitalHeightPerSize is a grid label's height per unit of font size.
	// Labels are upper case, so fit a capital with a little headroom. Fitting
	// the full line height would shrink macOS's default 10 pt subgrid label in
	// its 10 pt sub-cell.
	capitalHeightPerSize = 0.8

	// typicalCharacters is used for the label characters when the style can
	// see none, since grid.characters may fall back to another section's.
	typicalCharacters = "ASDFGHJKL"
)

// Style is the resolved visual styling for the grid overlay.
type Style struct {
	fontSize               int
	fontFamily             string
	borderWidth            int
	backgroundColor        string
	textColor              string
	matchedTextColor       string
	matchedBackgroundColor string
	matchedBorderColor     string
	borderColor            string
	showLabels             bool

	// Packed ARGB forms of the colors above, parsed once by BuildStyle to keep
	// hex parsing out of per-cell draw loops.
	backgroundColorARGB        uint32
	textColorARGB              uint32
	matchedTextColorARGB       uint32
	matchedBackgroundColorARGB uint32
	matchedBorderColorARGB     uint32
	borderColorARGB            uint32

	// characterMetrics is a label character's room per unit of font size,
	// averaged over the alphabet and measured once in BuildStyle.
	characterMetrics badge.LabelMetrics
}

// FontSize returns the label font size in points.
func (s Style) FontSize() int { return s.fontSize }

// FontFamily returns the resolved label font family.
func (s Style) FontFamily() string { return s.fontFamily }

// BorderWidth returns the configured cell border width.
func (s Style) BorderWidth() int { return s.borderWidth }

// BackgroundColor returns the cell background as a hex string.
func (s Style) BackgroundColor() string { return s.backgroundColor }

// TextColor returns the label color as a hex string.
func (s Style) TextColor() string { return s.textColor }

// MatchedTextColor returns the matched-label color as a hex string.
func (s Style) MatchedTextColor() string { return s.matchedTextColor }

// MatchedBackgroundColor returns the matched-cell background as a hex string.
func (s Style) MatchedBackgroundColor() string { return s.matchedBackgroundColor }

// MatchedBorderColor returns the matched-cell border as a hex string.
func (s Style) MatchedBorderColor() string { return s.matchedBorderColor }

// BorderColor returns the cell border color as a hex string.
func (s Style) BorderColor() string { return s.borderColor }

// ShowLabels reports whether cell labels are drawn.
func (s Style) ShowLabels() bool { return s.showLabels }

// LineWidth returns the border width as a float, clamped so a hairline stays
// visible.
func (s Style) LineWidth() float64 { return float64(max(s.borderWidth, minLineWidth)) }

// LabelFontSize returns the configured label font size as a float. A draw
// uses LabelFontSizeFor, which fits it to the cells.
func (s Style) LabelFontSize() float64 { return float64(s.fontSize) }

// LabelFontSizeFor returns the size every label in grid is drawn at:
// font_size, shrunk until a label fits the smallest cell (badge.FontFit).
// scale is device pixels per font unit.
//
// Fits the average character width. Fitting the widest (all W) would shrink
// the default 10 pt label in a 30 px cell. All-wide labels may touch their
// border.
//
// Reads only the last cell, which is the smallest since remainder pixels go
// to the leading rows and columns. That keeps a narrowing redraw at the size
// the full draw chose.
func (s Style) LabelFontSizeFor(scale float64, grid *domainGrid.Grid) float64 {
	cells := grid.AllCells()
	if len(cells) == 0 {
		return s.LabelFontSize()
	}

	smallest := cells[len(cells)-1]

	return s.fitLabel(
		scale, s.LabelFontSize(),
		utf8.RuneCountInString(smallest.Coordinate()),
		smallest.Bounds(),
	)
}

// SubgridLabelFontSizeIn returns the subgrid label size: the grid font size
// times subgridFactor, shrunk to fit the smallest of cells.
func (s Style) SubgridLabelFontSizeIn(
	scale, subgridFactor float64,
	cells []image.Rectangle,
) float64 {
	requested := s.LabelFontSize() * subgridFactor
	size := requested

	for _, cell := range cells {
		size = min(size, s.fitLabel(scale, requested, 1, cell))
	}

	return size
}

// LineColorARGB returns the cell border color as packed ARGB.
func (s Style) LineColorARGB() uint32 { return s.borderColorARGB }

// BackgroundColorARGB returns the cell background as packed ARGB.
func (s Style) BackgroundColorARGB() uint32 { return s.backgroundColorARGB }

// TextColorARGB returns the label color as packed ARGB.
func (s Style) TextColorARGB() uint32 { return s.textColorARGB }

// MatchedTextColorARGB returns the matched-label color as packed ARGB.
func (s Style) MatchedTextColorARGB() uint32 { return s.matchedTextColorARGB }

// MatchedBackgroundColorARGB returns the matched-cell background as packed ARGB.
func (s Style) MatchedBackgroundColorARGB() uint32 { return s.matchedBackgroundColorARGB }

// MatchedBorderColorARGB returns the matched-cell border as packed ARGB.
func (s Style) MatchedBorderColorARGB() uint32 { return s.matchedBorderColorARGB }

// BuildStyle resolves the grid style from configuration and the active theme.
func BuildStyle(cfg config.GridConfig, theme config.ThemeProvider) Style {
	style := Style{
		fontSize:    cfg.UI.FontSize,
		fontFamily:  ports.ResolveFont(cfg.UI.FontFamily),
		borderWidth: cfg.UI.BorderWidth,
		backgroundColor: cfg.UI.BackgroundColor.ForTheme(
			theme,
			config.GridBackgroundColorLight,
			config.GridBackgroundColorDark,
		),
		textColor: cfg.UI.TextColor.ForTheme(
			theme,
			config.GridTextColorLight,
			config.GridTextColorDark,
		),
		matchedTextColor: cfg.UI.MatchedTextColor.ForTheme(
			theme,
			config.GridMatchedTextColorLight,
			config.GridMatchedTextColorDark,
		),
		matchedBackgroundColor: cfg.UI.MatchedBackgroundColor.ForTheme(
			theme,
			config.GridMatchedBackgroundColorLight,
			config.GridMatchedBackgroundColorDark,
		),
		matchedBorderColor: cfg.UI.MatchedBorderColor.ForTheme(
			theme,
			config.GridMatchedBorderColorLight,
			config.GridMatchedBorderColorDark,
		),
		borderColor: cfg.UI.BorderColor.ForTheme(
			theme,
			config.GridBorderColorLight,
			config.GridBorderColorDark,
		),
		showLabels: true,
	}

	style.backgroundColorARGB = badge.ParseHexARGB(style.backgroundColor)
	style.textColorARGB = badge.ParseHexARGB(style.textColor)
	style.matchedTextColorARGB = badge.ParseHexARGB(style.matchedTextColor)
	style.matchedBackgroundColorARGB = badge.ParseHexARGB(style.matchedBackgroundColor)
	style.matchedBorderColorARGB = badge.ParseHexARGB(style.matchedBorderColor)
	style.borderColorARGB = badge.ParseHexARGB(style.borderColor)

	style.characterMetrics = measureCharacters(
		cfg.Characters+cfg.RowLabels+cfg.ColLabels+cfg.SublayerKeys,
		style.fontFamily, style.LabelFontSize(),
	)

	return style
}

// fitLabel fits a label of runes characters to one cell. Never hides it.
func (s Style) fitLabel(scale, requested float64, runes int, cell image.Rectangle) float64 {
	fit := badge.FontFit{
		Requested: requested,
		Metrics:   s.characterMetrics.Repeated(runes),
	}

	size, fits := fit.SizeIn(cell, scale)
	if !fits || size < minLabelFontSize {
		return min(requested, minLabelFontSize)
	}

	return size
}

// measureCharacters returns one label character's room per unit of font
// size: the average width over written, upper-cased, and a capital's height.
// It calls the platform, so run it in BuildStyle, never in a draw. Empty
// written falls back to typicalCharacters.
func measureCharacters(written, family string, size float64) badge.LabelMetrics {
	written = strings.ToUpper(written)
	if written == "" {
		written = typicalCharacters
	}

	var totalWidth float64

	for _, character := range written {
		totalWidth += badge.MeasureLabels(
			[]string{string(character)}, family, size, false,
		).WidthPerSize
	}

	return badge.LabelMetrics{
		WidthPerSize:  totalWidth / float64(utf8.RuneCountInString(written)),
		HeightPerSize: capitalHeightPerSize,
	}
}
