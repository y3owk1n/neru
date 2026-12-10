package hints

import (
	"image"

	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
)

// Layout is where one hint draws, in device pixels.
type Layout struct {
	// Boundary is the element outline, set when boundary_highlight is on.
	Boundary       image.Rectangle
	BoundaryRadius float64
	Badge          image.Rectangle
	Radius         int
	// Arrow points from an offset badge back to its element.
	Arrow    badge.HintArrow
	HasArrow bool
}

// Layout places hint with its element center at pos, at scale. Sizes in style
// are points.
func (s StyleMode) Layout(
	hint *Hint, pos image.Point, offset badge.HintOffset, scale float64,
) Layout {
	var layout Layout

	if s.BoundaryHighlightEnabled() {
		layout.Boundary = badge.CenteredOn(pos, hint.Size().X, hint.Size().Y)
		layout.BoundaryRadius = badge.ScaledRadius(
			s.BoundaryBorderRadius(), layout.Boundary, badge.BoundaryAutoRadiusCap, scale,
		)
	}

	width, height := badge.HintSize(
		hint.Label(),
		badge.TextFont{
			Family: s.FontFamily(), Size: float64(max(s.FontSize(), 1)) * scale, Bold: true,
		},
		s.PaddingX(), s.PaddingY(),
		scale,
	)

	// Capped so an offset badge keeps a flat edge for the arrow.
	layout.Radius = badge.HintRadius(
		int(badge.ScaledRadius(
			s.BorderRadius(), image.Rect(0, 0, width, height), badge.BadgeAutoRadiusCap, scale,
		)),
		width, offset, scale,
	)

	// Centered on pos and placed above, on or below, as on macOS.
	layout.Badge, layout.Arrow, layout.HasArrow = badge.PlaceHint(
		pos, width, height, layout.Radius, offset, scale,
	)

	return layout
}
