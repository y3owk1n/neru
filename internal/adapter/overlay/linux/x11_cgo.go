//go:build linux && cgo

package linux

/*
#cgo linux pkg-config: x11 xrender xfixes xext cairo
#include <stdlib.h>
#include "../../platform/linux/x11_overlay.h"
*/
import "C"

import (
	"image"
	"time"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	_ "github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// x11Overlay is the X11 backend: the cgo connection, the HiDPI scale probe,
// and the overlaySurface primitives. Everything else comes from the embedded
// sharedOverlay.
type x11Overlay struct {
	sharedOverlay

	raw *C.NeruX11Overlay
	// scale is the desktop HiDPI factor from Xft.dpi (>= 1.0). Positions stay
	// in device pixels. Only sizes (fonts, strokes, badges) are scaled.
	scale  float64
	logger *zap.Logger
}

func newX11Overlay(logger *zap.Logger) *x11Overlay {
	raw := C.neru_x11_overlay_new()
	if raw == nil {
		return nil
	}

	scale := float64(C.neru_x11_overlay_scale(raw))
	if scale <= 0 {
		scale = 1
	}

	overlay := &x11Overlay{raw: raw, logger: logger, scale: scale}
	overlay.srf = &changeTrackedSurface{overlaySurface: overlay}

	return overlay
}

// Scale exposes the HiDPI scale so the manager sizes badge geometry and clear
// rects to match what the overlay renders.
func (o *x11Overlay) Scale() float64 {
	return o.s()
}

func (o *x11Overlay) Healthy() bool {
	return o.alive()
}

func (o *x11Overlay) WindowPtr() unsafe.Pointer {
	if o == nil {
		return nil
	}

	return unsafe.Pointer(o.raw)
}

func (o *x11Overlay) Show() {
	if o != nil && o.raw != nil {
		C.neru_x11_overlay_show(o.raw)
	}
}

func (o *x11Overlay) Resize() {
	if o != nil && o.raw != nil {
		C.neru_x11_overlay_resize(o.raw)
	}
}

func (o *x11Overlay) Destroy() {
	if o != nil && o.raw != nil {
		o.cancelAnimation()
		C.neru_x11_overlay_destroy(o.raw)
		o.raw = nil
	}
}

// alive reports whether the native handle is still open. Nil receiver safe,
// since Healthy can reach a backend that was never built.
func (o *x11Overlay) alive() bool {
	return o != nil && o.raw != nil
}

// s returns the overlay's HiDPI scale factor, guarding against a zero value.
func (o *x11Overlay) s() float64 {
	if o == nil || o.scale <= 0 {
		return 1
	}

	return o.scale
}

// --- overlaySurface primitives ---

func (o *x11Overlay) surfaceScale() float64 { return o.s() }

// ensureBuffers is a no-op. X11 draws into one server side pixmap.
func (o *x11Overlay) ensureBuffers() {}

// beginFrame always succeeds. X11 has no buffer pool.
func (o *x11Overlay) beginFrame() bool { return true }

func (o *x11Overlay) surfaceClear() {
	C.neru_x11_overlay_clear(o.raw)
}

// clearFrame uses the double-buffered clear so animation frames repaint
// without flicker.
func (o *x11Overlay) clearFrame() {
	C.neru_x11_overlay_clear_buffered(o.raw)
}

func (o *x11Overlay) surfaceClearRect(rect image.Rectangle) {
	C.neru_x11_overlay_clear_rect(
		o.raw,
		C.int(rect.Min.X),
		C.int(rect.Min.Y),
		C.int(rect.Dx()),
		C.int(rect.Dy()),
	)
}

func (o *x11Overlay) surfaceFlush() {
	C.neru_x11_overlay_flush(o.raw)
}

func (o *x11Overlay) surfaceHide() {
	C.neru_x11_overlay_hide(o.raw)
}

func (o *x11Overlay) showIndicator() {
	C.neru_x11_overlay_show(o.raw)
}

// finishIndicator clears before unmapping so no stale pixmap shows on the
// next map.
func (o *x11Overlay) finishIndicator() {
	C.neru_x11_overlay_clear(o.raw)
	C.neru_x11_overlay_hide(o.raw)
}

func (o *x11Overlay) syncBeforeAnimation() {}

func (o *x11Overlay) rectPrim(
	bounds image.Rectangle,
	fill, border uint32, lineWidth float64,
) {
	C.neru_x11_overlay_rect(
		o.raw,
		C.double(bounds.Min.X), C.double(bounds.Min.Y),
		C.double(bounds.Dx()), C.double(bounds.Dy()),
		C.uint(fill), C.uint(border), C.double(lineWidth),
	)
}

func (o *x11Overlay) roundedRectPrim(
	bounds image.Rectangle,
	radius float64,
	fill, border uint32, lineWidth float64,
) {
	C.neru_x11_overlay_rounded_rect(
		o.raw,
		C.double(bounds.Min.X), C.double(bounds.Min.Y),
		C.double(bounds.Dx()), C.double(bounds.Dy()),
		C.double(radius),
		C.uint(fill), C.uint(border), C.double(lineWidth), 1,
	)
}

func (o *x11Overlay) mouseActionPrim(frame badge.MouseActionFrame) {
	C.neru_x11_overlay_rounded_rect(
		o.raw,
		C.double(frame.Bounds.Min.X), C.double(frame.Bounds.Min.Y),
		C.double(frame.Bounds.Dx()), C.double(frame.Bounds.Dy()),
		C.double(frame.Radius),
		C.uint(frame.Fill), C.uint(frame.Stroke), C.double(frame.Border),
		C.double(frame.Opacity),
	)
}

func (o *x11Overlay) hintBadgePrim(
	badgeRect image.Rectangle, radius float64, edge int, arrow badge.HintArrow,
	fill, border uint32, lineWidth float64,
) {
	C.neru_x11_overlay_hint_badge(
		o.raw,
		C.double(badgeRect.Min.X), C.double(badgeRect.Min.Y),
		C.double(badgeRect.Dx()), C.double(badgeRect.Dy()),
		C.double(radius),
		C.int(edge),
		C.double(arrow.BaseLeft.X), C.double(arrow.BaseRight.X),
		C.double(arrow.Tip.X), C.double(arrow.Tip.Y),
		C.uint(fill), C.uint(border), C.double(lineWidth),
	)
}

func (o *x11Overlay) textPrim(
	text, matched, fontFamily string,
	centerX, centerY, fontSize float64, color, matchedColor uint32,
	bold bool,
) {
	cText := C.CString(text)
	cMatched := C.CString(matched)
	cFontFamily := C.CString(fontFamily)

	defer C.free(unsafe.Pointer(cText))
	defer C.free(unsafe.Pointer(cMatched))
	defer C.free(unsafe.Pointer(cFontFamily))

	cBold := C.int(0)
	if bold {
		cBold = 1
	}

	C.neru_x11_overlay_text(
		o.raw, cText, cMatched, cFontFamily,
		C.double(centerX),
		C.double(centerY),
		C.double(fontSize), C.uint(color), C.uint(matchedColor), cBold,
	)
}

// badgePrim puts the badge in a separate window beside the overlay window.
func (o *x11Overlay) badgePrim(slot int, corner image.Point, look badgeLook) badgeOutcome {
	cLook := look.cLook()
	if C.neru_x11_overlay_badge(o.raw, C.int(slot), C.int(corner.X), C.int(corner.Y), &cLook) == 0 {
		return badgeNotShown
	}

	return badgeShown
}

func (o *x11Overlay) hideBadgePrim(slot int) {
	C.neru_x11_overlay_hide_badge(o.raw, C.int(slot))
}

// composited reports whether a compositing manager is running on the screen.
func (o *x11Overlay) composited() bool {
	return o != nil && o.raw != nil && C.neru_x11_overlay_composited(o.raw) != 0
}

// x11CompositorSettle is how long a capture waits after the clear for the
// compositor to repaint, since X11 doesn't say. 40 ms was too short for picom's
// xrender backend.
const x11CompositorSettle = 120 * time.Millisecond

// withBlanked runs capture with the window cleared inside region (all of it
// when empty), then repaints what it showed. Skipped when the window isn't on
// screen.
func (o *x11Overlay) withBlanked(region image.Rectangle, capture func() error) error {
	if o == nil || o.raw == nil {
		return capture()
	}

	var composited, failed C.int

	saved := C.neru_x11_overlay_blank(
		o.raw,
		C.int(region.Min.X), C.int(region.Min.Y), C.int(region.Dx()), C.int(region.Dy()),
		&composited, &failed,
	)
	if failed != 0 {
		return derrors.New(
			derrors.CodeOverlayFailed,
			"could not take the overlay off the screen for a capture: copying it failed",
		)
	}

	if saved == nil {
		return capture()
	}

	defer C.neru_x11_overlay_unblank(o.raw, saved)

	if composited != 0 {
		time.Sleep(x11CompositorSettle)
	}

	return capture()
}
