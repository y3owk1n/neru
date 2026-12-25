package manager

import (
	"image"
	"math"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
)

// Monitor select panel sizing. Every platform lays out with
// LayoutMonitorSelectPanel.
const (
	monitorSelectDefaultFontSize         = 96
	monitorSelectDefaultSubtitleFontSize = 18
	monitorSelectLabelGap                = 4
	monitorSelectAutoPadXMin             = 24
	monitorSelectAutoPadYMin             = 12
	monitorSelectAutoPadXRatio           = 0.3
	monitorSelectAutoPadYRatio           = 0.15
	monitorSelectMaxFraction             = 0.8
	monitorSelectMaxRadius               = 16
	// monitorSelectSides counts a padding once on each side, and
	// monitorSelectHalves halves a size to center it.
	monitorSelectSides  = 2
	monitorSelectHalves = 2
)

// FittedTo returns the style with label and subtitle sizes shrunk to fit the
// target's panel (badge.MonitorSelectText.FitIn). scale is device pixels per
// font unit for target.Bounds. Sizes come back as whole numbers.
func (s MonitorSelectStyle) FittedTo(target MonitorSelectTarget, scale float64) MonitorSelectStyle {
	labelSize := float64(s.FontSize)
	if s.FontSize <= 0 {
		labelSize = monitorSelectDefaultFontSize
	}

	subtitleSize := float64(s.SubtitleFontSize)
	if s.SubtitleFontSize <= 0 {
		subtitleSize = monitorSelectDefaultSubtitleFontSize
	}

	padX := float64(s.PaddingX)
	if s.PaddingX < 0 {
		padX = math.Max(monitorSelectAutoPadXMin, math.Round(labelSize*monitorSelectAutoPadXRatio))
	}

	padY := float64(s.PaddingY)
	if s.PaddingY < 0 {
		padY = math.Max(monitorSelectAutoPadYMin, math.Round(labelSize*monitorSelectAutoPadYRatio))
	}

	fittedLabel, fittedSubtitle := badge.MonitorSelectText{
		Label:          target.Label,
		Subtitle:       target.Subtitle,
		LabelFamily:    s.FontFamily,
		SubtitleFamily: s.SubtitleFontFamily,
		LabelSize:      labelSize,
		SubtitleSize:   subtitleSize,
		PadX:           padX,
		PadY:           padY,
		Gap:            monitorSelectLabelGap,
	}.FitIn(target.Bounds, scale, monitorSelectMaxFraction)

	fitted := s
	fitted.FontSize = max(int(fittedLabel), 1)
	fitted.SubtitleFontSize = max(int(fittedSubtitle), 1)

	return fitted
}

// LayoutMonitorSelectPanel returns the panel centered on monitor, the label
// and subtitle rects and the corner radius, in device pixels. -1 paddings and
// radius mean auto. scale is device pixels per font unit. Scaled paddings
// round to whole pixels.
func LayoutMonitorSelectPanel(
	monitor image.Rectangle,
	label, subtitle string,
	style MonitorSelectStyle,
	scale float64,
) (image.Rectangle, image.Rectangle, image.Rectangle, float64) {
	labelFont := monitorSelectSize(style.FontSize, monitorSelectDefaultFontSize) * scale
	subFont := monitorSelectSize(
		style.SubtitleFontSize,
		monitorSelectDefaultSubtitleFontSize,
	) * scale

	padX := roundPixels(float64(style.PaddingX) * scale)
	if style.PaddingX < 0 {
		padX = roundPixels(math.Max(
			monitorSelectAutoPadXMin*scale,
			math.Round(labelFont*monitorSelectAutoPadXRatio),
		))
	}

	padY := roundPixels(float64(style.PaddingY) * scale)
	if style.PaddingY < 0 {
		padY = roundPixels(math.Max(
			monitorSelectAutoPadYMin*scale,
			math.Round(labelFont*monitorSelectAutoPadYRatio),
		))
	}

	labelW := badge.TextWidth(label, style.FontFamily, labelFont, true)
	labelH := badge.EstimateTextHeight(labelFont)

	subW, subH, gap := 0, 0, 0
	if subtitle != "" {
		subW = badge.TextWidth(subtitle, style.SubtitleFontFamily, subFont, false)
		subH = badge.EstimateTextHeight(subFont)
		gap = int(math.Round(monitorSelectLabelGap * scale))
	}

	panelW := max(labelW, subW) + padX*monitorSelectSides

	panelH := labelH + padY*monitorSelectSides
	if subtitle != "" {
		panelH += subH + gap
	}

	// Cap the panel to a fraction of the monitor.
	panelW = min(panelW, int(float64(monitor.Dx())*monitorSelectMaxFraction))
	panelH = min(panelH, int(float64(monitor.Dy())*monitorSelectMaxFraction))

	center := image.Pt(
		monitor.Min.X+monitor.Dx()/monitorSelectHalves,
		monitor.Min.Y+monitor.Dy()/monitorSelectHalves,
	)
	panel := badge.CenteredOn(center, panelW, panelH)

	// Auto radius is min(panelH/2, 16).
	radius := float64(style.BorderRadius) * scale
	if style.BorderRadius < 0 {
		radius = math.Min(float64(panelH)/monitorSelectHalves, monitorSelectMaxRadius*scale)
	}

	// Center the label and subtitle vertically.
	totalTextH := labelH
	if subtitle != "" {
		totalTextH += gap + subH
	}

	textTop := panel.Min.Y + (panelH-totalTextH)/monitorSelectHalves
	labelRect := image.Rect(panel.Min.X, textTop, panel.Max.X, textTop+labelH)

	subtitleRect := image.Rectangle{}
	if subtitle != "" {
		subTop := labelRect.Max.Y + gap
		subtitleRect = image.Rect(panel.Min.X, subTop, panel.Max.X, subTop+subH)
	}

	return panel, labelRect, subtitleRect, radius
}

// roundPixels rounds a scaled value to a whole pixel.
func roundPixels(value float64) int { return int(math.Round(value)) }

// monitorSelectSize returns size, or fallback when size <= 0.
func monitorSelectSize(size, fallback int) float64 {
	if size <= 0 {
		return float64(fallback)
	}

	return float64(size)
}

// MonitorSelectPaint is a MonitorSelectStyle's colors as packed ARGB, for
// Linux and Windows. As on darwin, every label shares one text color.
type MonitorSelectPaint struct {
	Backdrop, Background, Border, Text, SubtitleText uint32
	// HasBackdrop is false when backdrop_color is empty.
	HasBackdrop bool
}

// Paint parses the style's colors once for a draw.
func (s MonitorSelectStyle) Paint() MonitorSelectPaint {
	return MonitorSelectPaint{
		Backdrop:     badge.ParseHexARGB(s.BackdropColor),
		Background:   badge.ParseHexARGB(s.BackgroundColor),
		Border:       badge.ParseHexARGB(s.BorderColor),
		Text:         badge.ParseHexARGB(s.TextColor),
		SubtitleText: badge.ParseHexARGB(s.SubtitleTextColor),
		HasBackdrop:  strings.TrimSpace(s.BackdropColor) != "",
	}
}
