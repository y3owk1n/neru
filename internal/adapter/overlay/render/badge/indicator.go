package badge

import "image"

// IndicatorWindowMargin is the antialiasing margin, in points, macOS adds
// around an indicator's border inside its window.
const IndicatorWindowMargin = 2

// IndicatorRect places a width by height mode or sticky indicator centered on
// anchor, the cursor plus its offset, and moves it inside screen on each axis
// it fits, as macOS does (positionOverlayToFitHint in overlay_darwin.m). The
// box stays its border width plus 2 points from each edge, as inside the macOS
// window. scale converts points to device pixels. An empty screen skips the
// clamp.
func IndicatorRect(
	anchor image.Point, width, height int, borderWidth, scale float64, screen image.Rectangle,
) image.Rectangle {
	rect := CenteredOn(anchor, width, height)
	if screen.Empty() {
		return rect
	}

	screen = screen.Inset(Scaled(borderWidth+IndicatorWindowMargin, scale))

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
