package manager

import (
	"math"

	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
)

// Monitor select panel sizing. Repeated from the backend layouts
// (monitor_select_overlay_darwin.m, Linux, Windows) since text is fitted before
// layout.
const (
	monitorSelectDefaultFontSize         = 96
	monitorSelectDefaultSubtitleFontSize = 18
	monitorSelectLabelGap                = 4
	monitorSelectAutoPadXMin             = 24
	monitorSelectAutoPadYMin             = 12
	monitorSelectAutoPadXRatio           = 0.3
	monitorSelectAutoPadYRatio           = 0.15
	monitorSelectMaxFraction             = 0.8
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
