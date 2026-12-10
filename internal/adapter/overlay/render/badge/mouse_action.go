package badge

import (
	"image"
	"math"

	"github.com/y3owk1n/neru/internal/adapter/overlay/render/motion"
	"github.com/y3owk1n/neru/internal/ports"
)

const (
	mouseActionSquareRadiusScale = 0.18
	mouseActionMinSquareRadius   = 2.0

	alphaShift            = 24
	alphaByteMask         = 0xFF
	rgbMask        uint32 = 0x00FFFFFF
	alphaRoundBias        = 0.5
)

// MouseActionRadius returns the click indicator's corner radius at size. A
// square rounds like macOS, MAX(size * 0.18, 2). Any other shape is a circle.
func MouseActionRadius(shape string, size float64) float64 {
	if shape == "square" {
		return max(size*mouseActionSquareRadiusScale, mouseActionMinSquareRadius)
	}

	return size / halfDivisor
}

// MouseActionFrame is one frame of the click indicator, in pixels. Bounds is
// the filled shape, and the border is stroked centered on its edge.
type MouseActionFrame struct {
	Bounds       image.Rectangle
	Radius       float64
	Border       float64
	Fill, Stroke uint32
}

// MouseActionFrameAt returns the click indicator centered on center at raw
// progress in [0,1], at the display's scale. The animated scale applies to the
// whole shape, corners and border included, like the Core Animation transform
// on macOS.
func MouseActionFrameAt(
	style ports.MouseActionIndicatorStyle,
	center image.Point,
	displayScale, raw float64,
) MouseActionFrame {
	eased := motion.Ease(style.Easing, raw)
	scale := max(motion.Lerp(style.StartScale, style.EndScale, eased), 0) * displayScale
	opacity := motion.Lerp(style.StartOpacity, style.EndOpacity, eased)
	size := float64(max(style.Size, 1))

	return MouseActionFrame{
		Bounds: squareOn(center, size*scale),
		Radius: MouseActionRadius(style.Shape, size) * scale,
		Border: float64(max(style.BorderWidth, 0)) * scale,
		Fill:   Fade(ParseHexARGB(style.BackgroundColor), opacity),
		Stroke: Fade(ParseHexARGB(style.BorderColor), opacity),
	}
}

// Fade scales an ARGB color's alpha by opacity, clamped to [0,1].
func Fade(color uint32, opacity float64) uint32 {
	if opacity <= 0 {
		return color & rgbMask
	}

	if opacity >= 1 {
		return color
	}

	alpha := float64((color>>alphaShift)&alphaByteMask) * opacity

	return uint32(alpha+alphaRoundBias)<<alphaShift | color&rgbMask
}

// squareOn returns the square of side centered on center. Each edge rounds
// separately so the square grows smoothly with a float side, unlike
// CenteredOn.
func squareOn(center image.Point, side float64) image.Rectangle {
	half := side / halfDivisor

	return image.Rect(
		int(math.Round(float64(center.X)-half)),
		int(math.Round(float64(center.Y)-half)),
		int(math.Round(float64(center.X)+half)),
		int(math.Round(float64(center.Y)+half)),
	)
}
