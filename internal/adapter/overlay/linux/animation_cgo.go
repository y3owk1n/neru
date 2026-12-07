//go:build linux && cgo

package linux

import (
	"image"
	"math"
	"time"

	"github.com/y3owk1n/neru/internal/adapter/overlay/render/motion"
)

const (
	animationFPS      = 120
	animationFrameDur = time.Second / animationFPS

	// defaultMouseActionDuration is used when the configured duration is <= 0.
	defaultMouseActionDuration = 260 * time.Millisecond
)

// Easing curves the mouse action indicator config accepts.
const (
	easingLinear    = "linear"
	easingEaseIn    = "ease_in"
	easingEaseOut   = "ease_out"
	easingEaseInOut = "ease_in_out"
)

// ARGB (0xAARRGGBB) layout for fading indicator colors.
const (
	alphaShift            = 24
	colorByteMask         = 0xFF
	rgbMask        uint32 = 0x00FFFFFF
	alphaRoundBias        = 0.5
)

// applyEasing maps progress in [0,1] through the named curve. Unknown names
// get ease_out, the config default.
func applyEasing(easing string, progress float64) float64 {
	if progress <= 0 {
		return 0
	}

	if progress >= 1 {
		return 1
	}

	switch easing {
	case easingLinear:
		return progress
	case easingEaseIn:
		return progress * progress * progress
	case easingEaseInOut:
		return motion.EaseInOut(progress)
	case easingEaseOut:
		// Falls through to the default below.
	}

	// ease_out is `1 - (1-t)^3`.
	inv := 1 - progress

	return 1 - inv*inv*inv
}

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
