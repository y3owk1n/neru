package badge

import (
	"image"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Hint placement geometry in points, the values macOS draws with
// (kHintArrow* in overlay_darwin.m). Linux and Windows multiply them by their
// display scale. TestBadgeMetricsMatchDarwin holds the copies together.
const (
	// HintGap is the gap between an offset badge's body and its target. The
	// arrow spans it, so its tip is on the target.
	HintGap = 1

	// HintArrowHeight is the arrow's height past the gap.
	HintArrowHeight = 1

	// HintArrowWidthRatio is the arrow's base width over HintArrowHeight.
	HintArrowWidthRatio = 3.5

	// HintArrowMinHalfBase is the smallest half-base worth drawing, so it's
	// also the flat edge the corner radius must leave for the arrow.
	HintArrowMinHalfBase = 2
)

// HintOffset is where a hint badge sits relative to its target, and so
// whether it has a connector arrow. ResolveHintOffset maps
// `hints.ui.placement` onto one, so the drawing math never sees an unhandled
// placement.
type HintOffset int

const (
	// HintOnTarget draws the badge over the target point, with no arrow.
	HintOnTarget HintOffset = iota
	// HintAbove draws the badge above the target, arrow pointing down.
	HintAbove
	// HintBelow draws the badge below the target, arrow pointing up.
	HintBelow
)

// ResolveHintOffset maps a configured placement onto the offset the Linux and
// Windows overlays draw through PlaceHint. Every value in
// config.HintPlacements() needs a branch here. Anything else returns
// CodeNotSupported, like macOS (hintPlacementValue), so a new placement can't
// silently draw somewhere wrong.
//
// Empty means no config has been applied yet. It uses the documented default,
// as macOS does.
func ResolveHintOffset(placement string) (HintOffset, error) {
	if placement == "" {
		placement = config.HintPlacementDefault
	}

	switch placement {
	case config.HintPlacementTop:
		return HintAbove, nil
	case config.HintPlacementCenter:
		return HintOnTarget, nil
	case config.HintPlacementBottom:
		return HintBelow, nil
	default:
		return HintOnTarget, derrors.New(
			derrors.CodeNotSupported,
			"hint placement has no badge offset",
		)
	}
}

// HintArrow holds the three vertices of a hint connector arrow in screen
// coordinates: the two base corners flush with the badge edge and the tip
// pointing at the target element.
type HintArrow struct {
	BaseLeft  image.Point
	Tip       image.Point
	BaseRight image.Point
}

// HintRadius caps an offset badge's corner radius so a flat edge stays wide
// enough for the arrow base. Without it a full pill radius drops the arrow.
// On-target badges and radii that already leave room come back unchanged.
func HintRadius(radius, badgeWidth int, offset HintOffset, scale float64) int {
	if offset == HintOnTarget {
		return radius
	}

	maxRadius := max(badgeWidth/halfDivisor-Scaled(HintArrowMinHalfBase, scale), 0)

	if radius > maxRadius {
		return maxRadius
	}

	return radius
}

// PlaceHint returns the badge rect for a hint at target (the element center)
// and, for an offset badge, its connector arrow. Linux and Windows both call
// it, so a placement draws on the same pixel on both.
//
// radius is the resolved corner radius, used to keep the arrow base on the
// flat edge. scale converts the point metrics to pixels. The boolean is false
// for an on-target badge and for a badge too narrow to carry an arrow.
func PlaceHint(
	target image.Point,
	badgeWidth, badgeHeight, radius int,
	offset HintOffset,
	scale float64,
) (image.Rectangle, HintArrow, bool) {
	halfW := badgeWidth / halfDivisor
	halfH := badgeHeight / halfDivisor
	centerX := target.X

	if offset == HintOnTarget {
		// The badge sits on the target, so no arrow.
		return CenteredOn(target, badgeWidth, badgeHeight), HintArrow{}, false
	}

	// Leave room for the gap and the arrow. Below the target macOS counts the
	// arrow twice (hintRectForPlacement:), so the body sits 1 pt further off.
	centerY := target.Y + Scaled(HintGap+2*HintArrowHeight, scale) + halfH
	if offset == HintAbove {
		centerY = target.Y - Scaled(HintGap+HintArrowHeight, scale) - halfH
	}

	badgeRect := CenteredOn(image.Pt(centerX, centerY), badgeWidth, badgeHeight)

	// Keep the arrow base on the flat edge inside the corner radius. HintRadius
	// leaves room. A badge too narrow for any base drops the arrow.
	halfBase := Scaled(HintArrowHeight*HintArrowWidthRatio/halfDivisor, scale)
	if limit := halfW - max(radius, 0); halfBase > limit {
		halfBase = limit
	}

	if halfBase < 1 {
		return badgeRect, HintArrow{}, false
	}

	// The arrow leaves the edge facing the target and ends on it, as on macOS
	// (createTooltipPath:).
	baseY := badgeRect.Min.Y
	if offset == HintAbove {
		baseY = badgeRect.Max.Y
	}

	arrow := HintArrow{
		BaseLeft:  image.Pt(centerX-halfBase, baseY),
		Tip:       target,
		BaseRight: image.Pt(centerX+halfBase, baseY),
	}

	return badgeRect, arrow, true
}
