//go:build linux

package linux

import (
	"context"
	"image"
	"os"
	"time"

	"github.com/y3owk1n/neru/internal/derrors"
)

// evdev KEY_* codes for the libei modifier keyboard path.
const (
	keycodeLeftShift = 42  // KEY_LEFTSHIFT
	keycodeLeftCtrl  = 29  // KEY_LEFTCTRL
	keycodeLeftAlt   = 56  // KEY_LEFTALT
	keycodeLeftMeta  = 125 // KEY_LEFTMETA
)

// Modifier names for key injection.
const (
	modNameShift = "shift"
	modNameCtrl  = "ctrl"
	modNameAlt   = "alt"
	modNameCmd   = "cmd"
)

// libeiModifierKeycodes maps modifier names to evdev keycodes for libei. KWin's
// portal often grants only a pointer, so libeiKey may still refuse them.
var libeiModifierKeycodes = map[string]int{
	modNameShift: keycodeLeftShift,
	modNameCtrl:  keycodeLeftCtrl,
	modNameAlt:   keycodeLeftAlt,
	modNameCmd:   keycodeLeftMeta,
}

// Release retry backoff for libei clicks. A device KWin paused between press
// and release needs time to resume.
const (
	libeiReleaseRetries = 5
	libeiReleaseBackoff = 100 * time.Millisecond
)

// libeiButtonRelease emits a button release, retrying while the device is
// paused. A lost release turns the next move into a drag.
func libeiButtonRelease(button int) error {
	err := libeiButton(button, false)

	for attempt := 0; err != nil && attempt < libeiReleaseRetries; attempt++ {
		time.Sleep(libeiReleaseBackoff)

		err = libeiButton(button, false)
	}

	return err
}

// WarmWaylandInput sets up the input backend at daemon startup. Without a
// virtual pointer (KWin, cosmic-comp, Mutter) it runs the portal consent
// prompt now, so the first action doesn't block past the IPC timeout. No-op on
// wlroots and X11. Best effort. A session without a keyboard still succeeds.
func WarmWaylandInput() error {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		return nil
	}

	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err != nil {
		return err
	}

	if hasVirtualPointer {
		return nil
	}

	return libeiEnsure()
}

// HasKeyboard reports whether keyboard events can be injected. True on wlroots
// and X11. On KWin it's whether the portal grant has a keyboard, false before
// any session.
func HasKeyboard() bool {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		return true
	}

	// The virtual keyboard needs no portal grant, so check it first.
	hasVKB, err := wlrootsHasVirtualKeyboard()
	if err == nil && hasVKB {
		return true
	}

	has, _ := libeiHasKeyboard()

	return has
}

func waylandMoveCursorToPoint(point image.Point) error {
	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err != nil {
		return err
	}

	if hasVirtualPointer {
		return wlrootsMoveCursorToPoint(point)
	}

	err = libeiMoveAbs(point.X, point.Y)
	if err != nil {
		return err
	}

	return wlrootsSetCursor(point)
}

func waylandCursorPosition() (image.Point, error) {
	// The wlroots client holds the cache for both backends.
	return wlrootsCursorPosition()
}

// waylandRefreshCursorPosition relearns the cursor position after unseen mouse
// movement. It asks compositor IPC (Hyprland) first, then falls back to
// layer-shell discovery (#1279).
func waylandRefreshCursorPosition(ctx context.Context) error {
	if point, ok := waylandCompositorCursorPosition(ctx); ok {
		return wlrootsSetCursor(point)
	}

	// Don't give discovery a second budget. This can run under the mode
	// handler's lock.
	if ctx.Err() != nil {
		return ctx.Err()
	}

	return wlrootsRefreshCursorPosition()
}

func waylandClick(point image.Point, button int) error {
	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err != nil {
		return err
	}

	if hasVirtualPointer {
		return wlrootsClick(point, button)
	}

	err = waylandMoveCursorToPoint(point)
	if err != nil {
		return err
	}

	err = libeiButton(button, true)
	if err != nil {
		return err
	}

	// The press landed, so the release must not be lost.
	return libeiButtonRelease(button)
}

func waylandButtonEvent(point image.Point, button int, pressed bool) error {
	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err != nil {
		return err
	}

	if hasVirtualPointer {
		return wlrootsButtonEvent(point, button, pressed)
	}

	err = waylandMoveCursorToPoint(point)
	if err != nil {
		return err
	}

	if !pressed {
		// LeftMouseUpAtPoint and drag release land here. Retry like waylandClick.
		return libeiButtonRelease(button)
	}

	return libeiButton(button, true)
}

func waylandButtonRelease(button int) error {
	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err != nil {
		return err
	}

	if hasVirtualPointer {
		return wlrootsButtonRelease(button)
	}

	return libeiButtonRelease(button)
}

// waylandScrollContinuous sends one fractional scroll step to the virtual
// pointer, or to libei without one. Both carry fractions.
func waylandScrollContinuous(axis int, delta float64) error {
	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err != nil {
		return err
	}

	if hasVirtualPointer {
		return wlrootsScrollContinuous(axis, delta)
	}

	return libeiScrollContinuous(axis, delta)
}

// libeiWheelClick is one wheel click in libei's discrete units.
const libeiWheelClick = 120

// waylandScrollBatch routes a batched scroll the same way. wlroots flushes it
// in one call. libei emits one wheel click per discretes entry, since Mutter
// treats a burst of pixel deltas as a touchpad fling.
func waylandScrollBatch(axis int, deltas, discretes []int) error {
	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err != nil {
		return err
	}

	if hasVirtualPointer {
		return wlrootsScrollBatch(axis, deltas, discretes)
	}

	// Stop at the first failure. Without a session each click would wait out
	// the connect timeout, possibly on the event tap.
	for _, discrete := range discretes {
		err = libeiScrollDiscrete(axis, discrete*libeiWheelClick)
		if err != nil {
			return err
		}
	}

	return nil
}

func waylandModifierEvent(modifier string, isDown bool) error {
	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err != nil {
		return err
	}

	if hasVirtualPointer {
		return wlrootsModifierEvent(modifier, isDown)
	}

	keycode, ok := libeiModifierKeycodes[modifier]
	if !ok {
		return derrors.Newf(
			derrors.CodeNotSupported,
			"unsupported modifier %q for libei keyboard injection",
			modifier,
		)
	}

	return libeiKey(keycode, isDown)
}
