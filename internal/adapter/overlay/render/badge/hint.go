package badge

import (
	"image"

	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
)

// Hint placement geometry in device pixels, shared by Linux and Windows.
// macOS keeps slightly smaller copies in Objective-C, so offset badges sit a
// few pixels closer there (ADR 0007's exception).
const (
	// HintGap is the gap between an offset badge's arrow tip and its target.
	HintGap = 1

	// HintArrowHeight is the height of an offset badge's connector arrow.
	HintArrowHeight = 5

	// HintArrowHalfBase is half the arrow's base width where it meets the
	// badge edge.
	HintArrowHalfBase = 5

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
func HintRadius(radius, badgeWidth int, offset HintOffset) int {
	if offset == HintOnTarget {
		return radius
	}

	maxRadius := max(badgeWidth/halfDivisor-HintArrowMinHalfBase, 0)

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
// flat edge. The boolean is false for an on-target badge and for a badge too
// narrow to carry an arrow.
func PlaceHint(
	target image.Point,
	badgeWidth, badgeHeight, radius int,
	offset HintOffset,
) (image.Rectangle, HintArrow, bool) {
	halfW := badgeWidth / halfDivisor
	halfH := badgeHeight / halfDivisor
	centerX := target.X

	var centerY int

	switch offset {
	case HintOnTarget:
		// The badge sits on the target, so no arrow.
		return CenteredOn(target, badgeWidth, badgeHeight), HintArrow{}, false
	case HintAbove:
		// Leave room for the gap and the arrow.
		centerY = target.Y - HintGap - HintArrowHeight - halfH
	case HintBelow:
		centerY = target.Y + HintGap + HintArrowHeight + halfH
	}

	badgeRect := CenteredOn(image.Pt(centerX, centerY), badgeWidth, badgeHeight)

	// Keep the arrow base on the flat edge inside the corner radius. HintRadius
	// leaves room. A badge too narrow for any base drops the arrow.
	halfBase := HintArrowHalfBase
	if limit := halfW - max(radius, 0); halfBase > limit {
		halfBase = limit
	}

	if halfBase < 1 {
		return badgeRect, HintArrow{}, false
	}

	// The arrow leaves the edge facing the target.
	baseY, tipY := badgeRect.Min.Y, badgeRect.Min.Y-HintArrowHeight
	if offset == HintAbove {
		baseY, tipY = badgeRect.Max.Y, badgeRect.Max.Y+HintArrowHeight
	}

	arrow := HintArrow{
		BaseLeft:  image.Pt(centerX-halfBase, baseY),
		Tip:       image.Pt(centerX, tipY),
		BaseRight: image.Pt(centerX+halfBase, baseY),
	}

	return badgeRect, arrow, true
}
