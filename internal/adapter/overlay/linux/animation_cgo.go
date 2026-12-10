//go:build linux && cgo

package linux

import "time"

const (
	animationFPS      = 120
	animationFrameDur = time.Second / animationFPS

	// defaultMouseActionDuration is used when the configured duration is <= 0.
	defaultMouseActionDuration = 260 * time.Millisecond

	// alphaShift is the alpha byte's offset in an ARGB (0xAARRGGBB) color.
	alphaShift = 24
)
