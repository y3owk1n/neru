// Package motion holds the platform-neutral math of the recursive grid
// transition (easing, cell interpolation, start positions) and the mouse
// action indicator's easing. The Linux and Windows backends drive their frame
// loops from here. macOS runs the grid transition curve on a 120Hz timer in
// platform/darwin/overlay_darwin.m, and the indicator through Core Animation.
package motion

import (
	"image"
	"math"
	"time"
)

const (
	// FramesPerSecond is the rate a software-driven transition renders at.
	FramesPerSecond = 120
	// FrameInterval is the time budget of one frame at FramesPerSecond.
	FrameInterval = time.Second / FramesPerSecond

	smoothStep3 = 3
	smoothStep2 = 2
	halfDivisor = 2
)

// EaseInOut applies a smoothstep ease-in-out interpolation to a progress in
// [0,1], clamping outside it.
func EaseInOut(progress float64) float64 {
	if progress <= 0 {
		return 0
	}

	if progress >= 1 {
		return 1
	}

	return progress * progress * (smoothStep3 - smoothStep2*progress)
}

// Eased maps a raw progress in [0,1] onto the transition curve. A continuing
// transition stays linear, since easing in again stutters on fast keystrokes.
// macOS does the same.
func Eased(rawProgress float64, continuing bool) float64 {
	if continuing {
		return min(max(rawProgress, 0), 1)
	}

	return EaseInOut(rawProgress)
}

// timingCurve is a cubic bezier timing function through (0,0), (inX,inY),
// (outX,outY) and (1,1), as CSS and Core Animation define it.
type timingCurve struct{ inX, inY, outX, outY float64 }

// Core Animation's named curves, which macOS eases the indicator with
// (NeruTimingFunction in overlay_darwin.m).
const (
	caEaseInX  = 0.42
	caEaseOutX = 0.58

	bezierSteps = 8
	bezierEps   = 1e-7
)

var (
	caEaseIn    = timingCurve{inX: caEaseInX, outX: 1, outY: 1}
	caEaseOut   = timingCurve{outX: caEaseOutX, outY: 1}
	caEaseInOut = timingCurve{inX: caEaseInX, outX: caEaseOutX, outY: 1}
)

// Ease maps progress in [0,1] through a mouse_action_indicator.animation.easing
// curve, using Core Animation's curves. Unknown and empty names get ease_out,
// the config default, as on macOS.
func Ease(easing string, progress float64) float64 {
	if progress <= 0 {
		return 0
	}

	if progress >= 1 {
		return 1
	}

	switch easing {
	case "linear":
		return progress
	case "ease_in":
		return caEaseIn.at(progress)
	case "ease_in_out":
		return caEaseInOut.at(progress)
	}

	return caEaseOut.at(progress)
}

// bezierCoordinate is one coordinate of the curve at parameter param, given
// that coordinate of the two inner control points.
func bezierCoordinate(first, second, param float64) float64 {
	inv := 1 - param

	return 3*inv*inv*param*first + 3*inv*param*param*second + param*param*param
}

// at is the curve's y where its x is progress. Newton steps find the curve
// parameter for x, with bisection when the slope is too flat.
func (curve timingCurve) at(progress float64) float64 {
	param := progress
	for range bezierSteps {
		inv := 1 - param
		slope := 3*inv*inv*curve.inX + 6*inv*param*(curve.outX-curve.inX) + 3*param*param*(1-curve.outX)

		diff := bezierCoordinate(curve.inX, curve.outX, param) - progress
		if math.Abs(diff) < bezierEps {
			return bezierCoordinate(curve.inY, curve.outY, param)
		}

		if math.Abs(slope) < bezierEps {
			break
		}

		param -= diff / slope
	}

	low, high := 0.0, 1.0
	param = min(max(param, low), high)

	for high-low > bezierEps {
		if bezierCoordinate(curve.inX, curve.outX, param) < progress {
			low = param
		} else {
			high = param
		}

		param = (low + high) / halfDivisor
	}

	return bezierCoordinate(curve.inY, curve.outY, param)
}

// Lerp linearly interpolates between a and b by t.
func Lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

// lerpPixel interpolates one coordinate and rounds to the nearest pixel.
// Truncating makes cell edges jitter.
func lerpPixel(from, to int, progress float64) int {
	return int(math.Round(Lerp(float64(from), float64(to), progress)))
}

// PointerOrigin returns where the virtual pointer starts a transition towards
// target: where an interrupted zoom left it, where the last settled frame drew
// it, or at target when no pointer was on screen.
func PointerOrigin(
	target, settled, interrupted image.Point,
	hadPointer, continuing bool,
) image.Point {
	switch {
	case !hadPointer:
		return target
	case continuing:
		return interrupted
	default:
		return settled
	}
}

// LerpPoint interpolates a point by progress, to the nearest pixel.
func LerpPoint(from, to image.Point, progress float64) image.Point {
	return image.Pt(lerpPixel(from.X, to.X, progress), lerpPixel(from.Y, to.Y, progress))
}

// LerpRects interpolates each rectangle of from towards the one at the same
// index of to by progress. The slices are expected to be the same length.
// Extra entries in from are ignored and missing ones are taken as already
// arrived.
func LerpRects(from, to []image.Rectangle, progress float64) []image.Rectangle {
	out := make([]image.Rectangle, len(to))

	for idx, dst := range to {
		if idx >= len(from) {
			out[idx] = dst

			continue
		}

		src := from[idx]
		out[idx] = image.Rectangle{
			Min: LerpPoint(src.Min, dst.Min, progress),
			Max: LerpPoint(src.Max, dst.Max, progress),
		}
	}

	return out
}

// TransitionOrigins returns where each cell of the new depth starts its zoom.
// It prefers the cells of an interrupted transition, then the last depth's
// cells when the count matches. With nothing drawn before, each cell starts
// at its center. Otherwise each cell starts at its relative position inside
// the last depth's bounds.
func TransitionOrigins(
	toRects []image.Rectangle,
	bounds image.Rectangle,
	interruptedRects, lastRects []image.Rectangle,
	lastBounds image.Rectangle,
) []image.Rectangle {
	from := make([]image.Rectangle, len(toRects))

	if len(interruptedRects) == len(toRects) {
		copy(from, interruptedRects)

		return from
	}

	if len(lastRects) == len(toRects) {
		copy(from, lastRects)

		return from
	}

	if lastBounds.Empty() {
		for idx, rect := range toRects {
			cx := rect.Min.X + rect.Dx()/halfDivisor
			cy := rect.Min.Y + rect.Dy()/halfDivisor
			from[idx] = image.Rect(cx, cy, cx, cy)
		}

		return from
	}

	lastWidth := float64(lastBounds.Dx())
	lastHeight := float64(lastBounds.Dy())
	width := float64(bounds.Dx())
	height := float64(bounds.Dy())

	for idx, rect := range toRects {
		relX := (float64(rect.Min.X+rect.Dx()/halfDivisor) - float64(bounds.Min.X)) / width
		relY := (float64(rect.Min.Y+rect.Dy()/halfDivisor) - float64(bounds.Min.Y)) / height
		centerX := int(float64(lastBounds.Min.X) + relX*lastWidth)
		centerY := int(float64(lastBounds.Min.Y) + relY*lastHeight)
		halfWidth := rect.Dx() / halfDivisor
		halfHeight := rect.Dy() / halfDivisor
		from[idx] = image.Rect(
			centerX-halfWidth, centerY-halfHeight,
			centerX+halfWidth, centerY+halfHeight,
		)
	}

	return from
}
