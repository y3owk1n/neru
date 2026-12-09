package badge

import "image"

// IndicatorRect places a width by height mode or sticky indicator centered on
// anchor, the cursor plus its offset, and moves it inside screen on each axis
// it fits, as macOS does (positionOverlayToFitHint in overlay_darwin.m). An
// empty screen skips the clamp.
func IndicatorRect(anchor image.Point, width, height int, screen image.Rectangle) image.Rectangle {
	rect := CenteredOn(anchor, width, height)
	if screen.Empty() {
		return rect
	}

	var shift image.Point

	if width <= screen.Dx() {
		shift.X = clampShift(rect.Min.X, rect.Max.X, screen.Min.X, screen.Max.X)
	}

	if height <= screen.Dy() {
		shift.Y = clampShift(rect.Min.Y, rect.Max.Y, screen.Min.Y, screen.Max.Y)
	}

	return rect.Add(shift)
}

// clampShift is how far to move the span lo..hi to sit inside minEdge..maxEdge.
func clampShift(lo, hi, minEdge, maxEdge int) int {
	switch {
	case lo < minEdge:
		return minEdge - lo
	case hi > maxEdge:
		return maxEdge - hi
	default:
		return 0
	}
}
