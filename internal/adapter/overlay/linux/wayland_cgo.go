//go:build linux && cgo

package linux

/*
#cgo linux pkg-config: wayland-client cairo xkbcommon
#include <stdlib.h>
#include "../../platform/linux/overlay_wayland.h"
*/
import "C"

import (
	"image"
	"time"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	_ "github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
	_ "github.com/y3owk1n/neru/v2/internal/adapter/platform/linux/wlr_protocol"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

func init() {
	wlrootsKeyboardCh = make(chan manager.TypedKey, keyboardChanBuffer)
}

// wlrootsOverlay is the wlroots layer shell backend: the cgo connection, the
// shm buffer pool, the keyboard poller, and the overlaySurface primitives.
// Everything else comes from the embedded sharedOverlay.
type wlrootsOverlay struct {
	sharedOverlay

	raw    *C.NeruWaylandOverlay
	logger *zap.Logger

	// stopCh/doneCh are the keyboard poller's lifecycle, separate from the
	// animation channels. Destroy closes stopCh once, then waits on doneCh
	// before tearing down the display.
	stopCh chan struct{}
	doneCh chan struct{}
}

func newWlrootsOverlay(logger *zap.Logger) *wlrootsOverlay {
	raw := C.neru_wayland_overlay_new()
	if raw == nil {
		return nil
	}

	C.neru_wayland_overlay_setup_buffers(raw)

	overlay := &wlrootsOverlay{
		raw:    raw,
		logger: logger,
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}
	overlay.srf = &changeTrackedSurface{overlaySurface: overlay}

	return overlay
}

func (o *wlrootsOverlay) Healthy() bool {
	return o.alive()
}

func (o *wlrootsOverlay) WindowPtr() unsafe.Pointer {
	if o == nil {
		return nil
	}

	return unsafe.Pointer(o.raw)
}

func (o *wlrootsOverlay) Show() {
	if o != nil && o.raw != nil {
		C.neru_wayland_overlay_setup_buffers(o.raw)
		C.neru_wayland_overlay_show(o.raw)
	}
}

// Resize is a no-op. Wayland layer shells auto-resize with their output.
func (o *wlrootsOverlay) Resize() {}

func (o *wlrootsOverlay) Destroy() {
	if o == nil || o.raw == nil {
		return
	}

	o.cancelAnimation()
	close(o.stopCh)
	<-o.doneCh

	C.neru_wayland_overlay_destroy(o.raw)
	o.raw = nil
}

// alive reports whether the native handle is still open. Nil receiver safe,
// since Healthy can reach a backend that was never built.
func (o *wlrootsOverlay) alive() bool {
	return o != nil && o.raw != nil
}

// startPoller launches the keyboard poller goroutine. Called once per overlay
// by the manager. The poller exits when Destroy closes stopCh.
func (o *wlrootsOverlay) startPoller() {
	go o.keyboardPoller()
}

// setKeyboardCaptureEnabled toggles exclusive keyboard focus on the layer
// surface. Off for the click indicator and while evdev has the keyboard, since
// a layer surface grab deactivates the focused toplevel.
func (o *wlrootsOverlay) setKeyboardCaptureEnabled(enabled bool) {
	if o == nil || o.raw == nil {
		return
	}

	cEnabled := C.int(0)
	if enabled {
		cEnabled = 1
	}

	C.neru_wayland_overlay_set_keyboard_capture(o.raw, cEnabled)
}

// keyboardPoller pumps the wl_display for keyboard events and forwards decoded
// keys to wlrootsKeyboardCh, taking the render mutex around every native call.
func (o *wlrootsOverlay) keyboardPoller() {
	defer close(o.doneCh)

	const pollInterval = 5 * time.Millisecond

	for {
		select {
		case <-o.stopCh:
			return
		default:
		}

		var keys []manager.TypedKey

		if o.renderMu != nil {
			o.renderMu.Lock()
		}

		if C.neru_wayland_overlay_poll(o.raw) < 0 {
			if o.renderMu != nil {
				o.renderMu.Unlock()
			}

			// Not reported upstream. Drawing continues but no key gets to the
			// mode.
			if o.logger != nil {
				o.logger.Error("Wayland overlay keyboard reader stopped after a display error")
			}

			return
		}

		for {
			key := C.neru_wayland_overlay_get_key(o.raw)
			if key == nil {
				break
			}

			keys = append(keys, manager.TypedKey{
				Name: C.GoString(key),
				Text: C.GoString(C.neru_wayland_overlay_last_key_text(o.raw)),
			})
		}

		if o.renderMu != nil {
			o.renderMu.Unlock()
		}

		if len(keys) > 0 {
			for _, k := range keys {
				select {
				case wlrootsKeyboardCh <- k:
				default:
				}
			}
		} else {
			time.Sleep(pollInterval)
		}
	}
}

// selectAvailableBuffer picks a buffer the compositor has released. If none
// is free it does a sync roundtrip to force release processing.
func (o *wlrootsOverlay) selectAvailableBuffer() bool {
	if o == nil || o.raw == nil {
		return false
	}
	C.neru_wayland_overlay_dispatch_pending(o.raw)
	bufIdx := C.neru_wayland_overlay_available_buffer(o.raw)
	if bufIdx < 0 {
		C.neru_wayland_overlay_sync(o.raw)
		bufIdx = C.neru_wayland_overlay_available_buffer(o.raw)
	}
	if bufIdx < 0 {
		return false
	}
	C.neru_wayland_overlay_select_buffer(o.raw, bufIdx)

	return true
}

// --- overlaySurface primitives ---

// surfaceScale is 1. Wayland draws in logical coordinates and the compositor
// scales.
func (o *wlrootsOverlay) surfaceScale() float64 { return 1 }

func (o *wlrootsOverlay) ensureBuffers() {
	C.neru_wayland_overlay_setup_buffers(o.raw)
}

// beginFrame makes a released shm buffer current. False means drop the frame.
func (o *wlrootsOverlay) beginFrame() bool {
	return o.selectAvailableBuffer()
}

func (o *wlrootsOverlay) surfaceClear() {
	C.neru_wayland_overlay_clear(o.raw)
}

// clearFrame is a plain clear. beginFrame already selected the buffer.
func (o *wlrootsOverlay) clearFrame() {
	C.neru_wayland_overlay_clear(o.raw)
}

func (o *wlrootsOverlay) surfaceClearRect(rect image.Rectangle) {
	C.neru_wayland_overlay_clear_rect(
		o.raw,
		C.double(rect.Min.X),
		C.double(rect.Min.Y),
		C.double(rect.Dx()),
		C.double(rect.Dy()),
	)
}

func (o *wlrootsOverlay) surfaceFlush() {
	C.neru_wayland_overlay_flush(o.raw)
}

func (o *wlrootsOverlay) surfaceHide() {
	C.neru_wayland_overlay_hide(o.raw)
}

// showIndicator maps the indicator surface under the render lock, since the
// keyboard poller shares the wl_display. Capture goes off first so it never
// steals focus.
func (o *wlrootsOverlay) showIndicator() {
	if o.renderMu != nil {
		o.renderMu.Lock()
	}

	C.neru_wayland_overlay_setup_buffers(o.raw)
	C.neru_wayland_overlay_set_keyboard_capture(o.raw, C.int(0))
	C.neru_wayland_overlay_show(o.raw)
	C.neru_wayland_overlay_sync(o.raw)

	if o.renderMu != nil {
		o.renderMu.Unlock()
	}
}

// finishIndicator only hides. Clearing would write into an unselected buffer.
func (o *wlrootsOverlay) finishIndicator() {
	C.neru_wayland_overlay_hide(o.raw)
}

func (o *wlrootsOverlay) syncBeforeAnimation() {
	C.neru_wayland_overlay_sync(o.raw)
}

func (o *wlrootsOverlay) rectPrim(
	bounds image.Rectangle,
	fill, border uint32, lineWidth float64,
) {
	C.neru_wayland_overlay_rect(
		o.raw,
		C.double(bounds.Min.X), C.double(bounds.Min.Y),
		C.double(bounds.Dx()), C.double(bounds.Dy()),
		C.uint(fill), C.uint(border), C.double(lineWidth),
	)
}

func (o *wlrootsOverlay) roundedRectPrim(
	bounds image.Rectangle,
	radius float64,
	fill, border uint32, lineWidth float64,
) {
	C.neru_wayland_overlay_rounded_rect(
		o.raw,
		C.double(bounds.Min.X), C.double(bounds.Min.Y),
		C.double(bounds.Dx()), C.double(bounds.Dy()),
		C.double(radius),
		C.uint(fill), C.uint(border), C.double(lineWidth), 1,
	)
}

func (o *wlrootsOverlay) mouseActionPrim(frame badge.MouseActionFrame) {
	C.neru_wayland_overlay_rounded_rect(
		o.raw,
		C.double(frame.Bounds.Min.X), C.double(frame.Bounds.Min.Y),
		C.double(frame.Bounds.Dx()), C.double(frame.Bounds.Dy()),
		C.double(frame.Radius),
		C.uint(frame.Fill), C.uint(frame.Stroke), C.double(frame.Border),
		C.double(frame.Opacity),
	)
}

func (o *wlrootsOverlay) hintBadgePrim(
	badgeRect image.Rectangle, radius float64, edge int, arrow badge.HintArrow,
	fill, border uint32, lineWidth float64,
) {
	C.neru_wayland_overlay_hint_badge(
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

func (o *wlrootsOverlay) textPrim(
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

	C.neru_wayland_overlay_text(
		o.raw, cText, cMatched, cFontFamily,
		C.double(centerX),
		C.double(centerY),
		C.double(fontSize), C.uint(color), C.uint(matchedColor), cBold,
	)
}

// badgePrim puts the badge on a subsurface of the overlay surface.
func (o *wlrootsOverlay) badgePrim(slot int, corner image.Point, look badgeLook) badgeOutcome {
	cLook := look.cLook()

	switch C.neru_wayland_overlay_badge(
		o.raw,
		C.int(slot),
		C.int(corner.X),
		C.int(corner.Y),
		&cLook,
	) {
	case C.NERU_BADGE_DRAWN:
		return badgeShown
	case C.NERU_BADGE_UNSUPPORTED:
		return badgeUnsupported
	default:
		return badgeNotShown
	}
}

func (o *wlrootsOverlay) hideBadgePrim(slot int) {
	C.neru_wayland_overlay_hide_badge(o.raw, C.int(slot))
}

// blankFrameTimeout caps the wait for a frame without the overlay. An output
// that's off sends no frame callback.
const blankFrameTimeout = 100 * time.Millisecond

// withBlanked commits a buffer cleared inside region (all of it when empty),
// runs capture once the compositor draws that frame, then recommits the drawn
// buffer. The surface stays mapped, so the overlay keeps the keyboard.
func (o *wlrootsOverlay) withBlanked(region image.Rectangle, capture func() error) error {
	if o == nil || o.raw == nil {
		return capture()
	}

	saved := C.neru_wayland_overlay_blank(
		o.raw,
		C.int(blankFrameTimeout.Milliseconds()),
		C.double(region.Min.X), C.double(region.Min.Y),
		C.double(region.Dx()), C.double(region.Dy()),
	)

	switch {
	case saved == C.NERU_BLANK_NOTHING_SHOWN:
		return capture()
	case saved < 0:
		return derrors.New(
			derrors.CodeOverlayFailed,
			"could not take the overlay off the screen for a capture: "+
				"the compositor holds every spare buffer",
		)
	}

	defer C.neru_wayland_overlay_unblank(o.raw, saved)

	return capture()
}
