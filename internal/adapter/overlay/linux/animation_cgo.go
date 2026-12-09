//go:build linux && cgo

package linux

import (
	"image"
	"math"
	"time"
)

const (
	animationFPS      = 120
	animationFrameDur = time.Second / animationFPS

	// defaultMouseActionDuration is used when the configured duration is <= 0.
	defaultMouseActionDuration = 260 * time.Millisecond
)

// ARGB (0xAARRGGBB) layout for fading indicator colors.
const (
	alphaShift            = 24
	colorByteMask         = 0xFF
	rgbMask        uint32 = 0x00FFFFFF
	alphaRoundBias        = 0.5
)

// applyOpacity scales an ARGB color's alpha by opacity in [0,1].
func applyOpacity(color uint32, opacity float64) uint32 {
	if opacity <= 0 {
		return color & rgbMask
	}

	if opacity >= 1 {
		return color
	}

	alpha := float64((color>>alphaShift)&colorByteMask) * opacity
	scaled := uint32(alpha + alphaRoundBias)

	return (scaled << alphaShift) | (color & rgbMask)
}

// mouseActionIndicatorRect returns the square box of a circle of diameter
// centered on point. Each edge rounds separately so the box grows smoothly
// with a float diameter, unlike badge.CenteredOn.
func mouseActionIndicatorRect(point image.Point, diameter float64) image.Rectangle {
	half := diameter / halfDivisor
	minX := int(math.Round(float64(point.X) - half))
	minY := int(math.Round(float64(point.Y) - half))
	maxX := int(math.Round(float64(point.X) + half))
	maxY := int(math.Round(float64(point.Y) + half))

	return image.Rect(minX, minY, maxX, maxY)
}
