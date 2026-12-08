//go:build windows

package windows

import "math"

// Window pixels are physical, so config sizes (fonts, paddings, line widths,
// radii) are multiplied by the monitor scale (winplatform.OverlayWindow.Scale).
// Positions and bounds are already physical.

// scaledInt is size at scale, rounded to a pixel.
func scaledInt(size int, scale float64) int {
	return int(math.Round(float64(size) * scale))
}

// roundPixels rounds a scaled value to a pixel, as scaledInt does.
func roundPixels(value float64) int { return int(math.Round(value)) }

// scaledConfig is a configured pixel value at scale. Negative means "auto" and
// passes through for badge.AutoPadding and badge.BorderRadius to resolve.
func scaledConfig(value int, scale float64) int {
	if value < 0 {
		return value
	}

	return scaledInt(value, scale)
}
