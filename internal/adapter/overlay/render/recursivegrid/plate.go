package recursivegrid

import (
	"image"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
)

// LabelPlate is the plate behind label in cell and its corner radius, in
// device pixels at scale. labelSize is the fitted label size in points. The
// rect is empty when no plate fits.
func (s Style) LabelPlate(
	label string, cell image.Rectangle, labelSize, scale float64,
) (image.Rectangle, float64) {
	width, height := badge.HintSize(
		label,
		badge.TextFont{Family: s.FontFamily(), Size: labelSize * scale},
		s.LabelBackgroundPaddingX(), s.LabelBackgroundPaddingY(),
		scale,
	)

	rect := badge.PlateRect(cell, width, height, scale)

	return rect, badge.ScaledRadius(
		s.LabelBackgroundBorderRadius(), rect, badge.BadgeAutoRadiusCap, scale,
	)
}
