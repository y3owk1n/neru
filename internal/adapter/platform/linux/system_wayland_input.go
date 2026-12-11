//go:build linux

package linux

import (
	"context"
	"image"
	"math"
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
	keycodeUnknown   = 240 // KEY_UNKNOWN, no symbol in any keymap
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

// WaylandMoveCursorToPoint moves the pointer to an absolute position, through
// zwlr_virtual_pointer or libei.
func WaylandMoveCursorToPoint(point image.Point) error {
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

// WaylandClick presses and releases button at point.
func WaylandClick(point image.Point, button int) error {
	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err != nil {
		return err
	}

	if hasVirtualPointer {
		return wlrootsClick(point, button)
	}

	err = WaylandMoveCursorToPoint(point)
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

// WaylandButtonEvent presses or releases a button at the given position.
func WaylandButtonEvent(point image.Point, button int, pressed bool) error {
	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err != nil {
		return err
	}

	if hasVirtualPointer {
		return wlrootsButtonEvent(point, button, pressed)
	}

	err = WaylandMoveCursorToPoint(point)
	if err != nil {
		return err
	}

	if !pressed {
		// LeftMouseUpAtPoint and drag release land here. Retry like WaylandClick.
		return libeiButtonRelease(button)
	}

	return libeiButton(button, true)
}

// WaylandButtonRelease releases a button at the current cursor position.
func WaylandButtonRelease(button int) error {
	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err != nil {
		return err
	}

	if hasVirtualPointer {
		return wlrootsButtonRelease(button)
	}

	return libeiButtonRelease(button)
}

// waylandScrollChunk is the most pixels one scroll event carries, the size of
// a uinput wheel notch. Firefox scrolls at most one page per event, so a long
// scroll goes out as many short ones.
const waylandScrollChunk = 30

// waylandScrollMaxEvents caps the events one unanimated scroll sends. Past it
// each event carries more, so go_bottom doesn't leave Firefox seconds behind.
const waylandScrollMaxEvents = 1000

// waylandScrollBatch caps the events per wlroots flush so the socket isn't
// flooded. It also caps one animation frame, so an animated go_bottom stays
// near waylandScrollMaxEvents in all.
const waylandScrollBatch = 50

// WaylandScrollContinuous scrolls delta pixels on the virtual pointer, or on
// libei without one. Both carry fractions and deliver each event at once, so
// the distance arrives exact.
func WaylandScrollContinuous(axis int, delta float64) error {
	return waylandScroll(axis, delta, waylandScrollMaxEvents)
}

// WaylandScrollFrame scrolls one animation frame, as WaylandScrollContinuous
// does in fewer events.
func WaylandScrollFrame(axis int, delta float64) error {
	return waylandScroll(axis, delta, waylandScrollBatch)
}

func waylandScroll(axis int, delta float64, maxEvents int) error {
	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err != nil {
		return err
	}

	chunks := scrollChunks(delta, maxEvents)

	if hasVirtualPointer {
		for start := 0; start < len(chunks); start += waylandScrollBatch {
			err = wlrootsScrollContinuous(
				axis,
				chunks[start:min(start+waylandScrollBatch, len(chunks))],
			)
			if err != nil {
				return err
			}
		}

		return nil
	}

	// Stop at the first failure. Without a session each event would wait out
	// the connect timeout.
	for _, chunk := range chunks {
		err = libeiScrollContinuous(axis, chunk)
		if err != nil {
			return err
		}
	}

	return nil
}

// LibeiScrollFrames is how many animation frames a scroll of delta pixels
// needs on libei, or 0 when it fits in one burst or the virtual pointer sends
// it. On KDE a burst over waylandScrollBatch events left the next scrolls
// landing late or not at all in Firefox and Epiphany.
func LibeiScrollFrames(delta float64) int {
	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err != nil || hasVirtualPointer {
		return 0
	}

	events := len(scrollChunks(delta, waylandScrollMaxEvents))
	if events <= waylandScrollBatch {
		return 0
	}

	return (events + waylandScrollBatch - 1) / waylandScrollBatch
}

// scrollChunks splits delta into events that add up to it exactly, of at most
// waylandScrollChunk pixels unless that takes more than maxEvents.
func scrollChunks(delta float64, maxEvents int) []float64 {
	if delta == 0 {
		return nil
	}

	count := min(int(math.Ceil(math.Abs(delta)/waylandScrollChunk)), maxEvents)
	step := math.Copysign(max(waylandScrollChunk, math.Abs(delta)/float64(maxEvents)), delta)
	chunks := make([]float64, count)

	for i := range count - 1 {
		chunks[i] = step
	}

	// The last takes the remainder, so float error can't add an event.
	chunks[count-1] = delta - step*float64(count-1)

	return chunks
}

// WaylandScrollBatch sends several wheel notches on the virtual pointer, in
// one flush. deltas and discretes must be the same length. Only Hyprland's
// uinput fallback scrolls in notches, and it always has a virtual pointer.
func WaylandScrollBatch(axis int, deltas, discretes []int) error {
	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err != nil {
		return err
	}

	if !hasVirtualPointer {
		return derrors.New(
			derrors.CodeNotSupported,
			"wheel notches need the wlroots virtual pointer",
		)
	}

	return wlrootsScrollBatch(axis, deltas, discretes)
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

	if isDown {
		return libeiKey(keycode, true)
	}

	// KWin and Mutter open the launcher on a lone Super press and release, so a
	// key with no symbol goes in first, as the evdev proxy does (ADR 0014). The
	// release is sent even when that tap fails, so the modifier never sticks.
	cancelErr := libeiKey(keycodeUnknown, true)
	if cancelErr == nil {
		cancelErr = libeiKey(keycodeUnknown, false)
	}

	err = libeiKey(keycode, false)
	if err != nil {
		return err
	}

	return cancelErr
}
