//go:build darwin

package darwin

/*
#include "accessibility.h"
#include <stdlib.h>
*/
import "C"

import (
	"image"
	"math"
	"unsafe"

	"github.com/y3owk1n/neru/internal/ports"
)

// ActiveScreenBounds returns the active screen bounds (the screen containing the cursor).
func ActiveScreenBounds() image.Rectangle {
	rect := C.NeruGetActiveScreenBounds()

	return image.Rect(
		int(rect.origin.x),
		int(rect.origin.y),
		int(rect.origin.x+rect.size.width),
		int(rect.origin.y+rect.size.height),
	)
}

// Screens returns every connected screen's localized name and bounds, in
// NSScreen order. Identical monitors share a name, so callers keep the entry
// they picked and don't look it up by name.
func Screens() []ports.Screen {
	var count C.int

	cScreens := C.NeruGetScreens(&count)
	if cScreens == nil {
		return nil
	}
	defer C.NeruFreeScreens(cScreens, count)

	screens := make([]ports.Screen, 0, int(count))
	for _, entry := range unsafe.Slice(cScreens, int(count)) {
		rect := entry.bounds

		screens = append(screens, ports.Screen{
			Name: C.GoString(entry.name),
			Bounds: image.Rect(
				int(rect.origin.x),
				int(rect.origin.y),
				int(rect.origin.x+rect.size.width),
				int(rect.origin.y+rect.size.height),
			),
		})
	}

	return screens
}

// IsScreenZoomed reports whether Accessibility Zoom is zoomed in. For
// diagnostics only. Synthetic events post at the session tap and skip the zoom
// transform, so cursor placement doesn't need it.
func IsScreenZoomed() bool {
	return bool(C.NeruIsScreenZoomed())
}

// ZoomViewportAt returns the region Accessibility Zoom shows on the display
// containing point, in global CG coordinates, rounded out to whole pixels.
// Returns false when that display isn't magnified or the SkyLight zoom SPI is
// missing.
func ZoomViewportAt(point image.Point) (image.Rectangle, bool) {
	var viewport C.CGRect

	target := C.CGPoint{x: C.double(point.X), y: C.double(point.Y)}
	if C.NeruGetZoomViewportForPoint(target, &viewport) == 0 {
		return image.Rectangle{}, false
	}

	return image.Rect(
		int(math.Floor(float64(viewport.origin.x))),
		int(math.Floor(float64(viewport.origin.y))),
		int(math.Ceil(float64(viewport.origin.x+viewport.size.width))),
		int(math.Ceil(float64(viewport.origin.y+viewport.size.height))),
	), true
}

// FocusedWindowBounds returns the focused window's bounds, or false when none
// is focused (the desktop, say).
func FocusedWindowBounds() (image.Rectangle, bool) {
	rect := C.NeruGetFocusedWindowFrame()

	// CGRectZero means no window was found.
	if rect.size.width == 0 && rect.size.height == 0 {
		return image.Rectangle{}, false
	}

	return image.Rect(
		int(rect.origin.x),
		int(rect.origin.y),
		int(rect.origin.x+rect.size.width),
		int(rect.origin.y+rect.size.height),
	), true
}
