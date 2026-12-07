//go:build linux

package linux

import (
	"image"
	"sync/atomic"
)

// Linux display servers can't exclude a window from capture, so the overlay
// hides itself around one. The hider clears the overlay inside the region,
// waits until the screen reflects it, runs the capture, and restores it. That
// part of the overlay disappears for at least one frame.
//
// Wayland waits for the frame callback of the cleared buffer (works for
// wlr-screencopy and portal streams). X11 waits for a server sync, then a
// compositor repaint.
var ownWindowsHider atomic.Pointer[func(region image.Rectangle, capture func() error) error]

// SetOwnWindowsHider registers the overlay hider, or clears it with nil. hider
// runs capture with the overlay cleared inside region (global pixels, empty
// means everything), then restores it. It returns capture's error, or its own
// if it couldn't clear the overlay.
func SetOwnWindowsHider(hider func(region image.Rectangle, capture func() error) error) {
	if hider == nil {
		ownWindowsHider.Store(nil)

		return
	}

	ownWindowsHider.Store(&hider)
}

// ownWindowsDrawnOn returns where the overlay drew, in global pixels.
var ownWindowsDrawnOn atomic.Pointer[func() []image.Rectangle]

// SetOwnWindowsDrawnOn registers the function returning where the overlay has
// drawn since last cleared, in global pixels, or clears it with nil. The rects
// may overcover but never undercover.
func SetOwnWindowsDrawnOn(drawnOn func() []image.Rectangle) {
	if drawnOn == nil {
		ownWindowsDrawnOn.Store(nil)

		return
	}

	ownWindowsDrawnOn.Store(&drawnOn)
}

// OwnWindowsDrawnOn returns where the overlay has drawn, so callers comparing
// CaptureScreenRegionWithOverlay captures can skip those pixels. Nil with no
// overlay registered.
func OwnWindowsDrawnOn() []image.Rectangle {
	drawnOn := ownWindowsDrawnOn.Load()
	if drawnOn == nil {
		return nil
	}

	return (*drawnOn)()
}

// CaptureExcludesOwnWindows reports whether CaptureScreenRegion hides the
// overlay, which needs a registered hider.
func CaptureExcludesOwnWindows() bool {
	return registeredHider() != nil
}

func registeredHider() func(region image.Rectangle, capture func() error) error {
	hider := ownWindowsHider.Load()
	if hider == nil {
		return nil
	}

	return *hider
}

// withOwnWindowsHidden runs capture with the overlay hidden inside region
// (global pixels) when hide is set and a hider is registered.
func withOwnWindowsHidden(
	hide bool,
	region image.Rectangle,
	capture func() (*image.RGBA, error),
) (*image.RGBA, error) {
	hider := registeredHider()
	if !hide || hider == nil {
		return capture()
	}

	var img *image.RGBA

	err := hider(region, func() error {
		var captureErr error

		img, captureErr = capture()

		return captureErr
	})
	if err != nil {
		return nil, err
	}

	return img, nil
}
