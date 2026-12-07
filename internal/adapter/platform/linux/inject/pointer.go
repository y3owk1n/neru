//go:build linux

package inject

import (
	"image"
	"slices"
	"sync"
	"time"

	"go.uber.org/zap"

	eventtaplinux "github.com/y3owk1n/neru/internal/adapter/eventtap/linux"
	"github.com/y3owk1n/neru/internal/adapter/platform"
	linuxplatform "github.com/y3owk1n/neru/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/internal/adapter/platform/mousestate"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/action"
)

// linuxHeldButtons records which mouse buttons Neru is holding down.
var linuxHeldButtons mousestate.Tracker

func abs(v int) int {
	if v < 0 {
		return -v
	}

	return v
}

// IsMouseButtonDown returns whether the given mouse button is held down.
func IsMouseButtonDown(button action.MouseButton) bool {
	return linuxHeldButtons.IsDown(button)
}

// EnsureMouseUp releases every mouse button Neru is holding down.
func EnsureMouseUp() {
	for _, button := range linuxHeldButtons.HeldButtons() {
		_ = MouseUp(button)
	}
}

// MoveMouseToPoint moves the cursor to point.
func MoveMouseToPoint(point image.Point) error {
	switch currentLinuxBackend() {
	case linuxBackendX11:
		return x11MoveMouseToPoint(point)
	case linuxBackendWayland:
		return wlrootsMoveMouseToPoint(point)
	case linuxBackendUnknown:
	}

	return noMouseBackend("move")
}

// noMouseBackend is the error for a mouse action with no X11 or Wayland
// backend, so a click that never happened isn't reported as done.
func noMouseBackend(what string) error {
	return derrors.Newf(derrors.CodeNotSupported, "%s requires an X11 or Wayland backend", what)
}

// LeftClickAtPoint performs a left click.
func LeftClickAtPoint(point image.Point, restoreCursor bool, modifiers action.Modifiers) error {
	if currentLinuxBackend() == linuxBackendX11 {
		return x11LeftClickAtPoint(point, restoreCursor, modifiers)
	}

	if currentLinuxBackend() == linuxBackendWayland {
		return wlrootsLeftClickAtPoint(point, restoreCursor, modifiers)
	}

	return noMouseBackend("left click")
}

// RightClickAtPoint performs a right click.
func RightClickAtPoint(point image.Point, restoreCursor bool, modifiers action.Modifiers) error {
	if currentLinuxBackend() == linuxBackendX11 {
		return x11RightClickAtPoint(point, restoreCursor, modifiers)
	}

	if currentLinuxBackend() == linuxBackendWayland {
		return wlrootsRightClickAtPoint(point, restoreCursor, modifiers)
	}

	return noMouseBackend("right click")
}

// MiddleClickAtPoint performs a middle click.
func MiddleClickAtPoint(point image.Point, restoreCursor bool, modifiers action.Modifiers) error {
	if currentLinuxBackend() == linuxBackendX11 {
		return x11MiddleClickAtPoint(point, restoreCursor, modifiers)
	}

	if currentLinuxBackend() == linuxBackendWayland {
		return wlrootsMiddleClickAtPoint(point, restoreCursor, modifiers)
	}

	return noMouseBackend("middle click")
}

// MouseDownAtPoint presses and holds the given mouse button at the point.
func MouseDownAtPoint(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	if currentLinuxBackend() == linuxBackendX11 {
		err := x11MouseDownAtPoint(point, button, modifiers)
		if err == nil {
			linuxHeldButtons.SetDown(button, point, modifiers)
		}

		return err
	}

	if currentLinuxBackend() == linuxBackendWayland {
		err := wlrootsMouseDownAtPoint(point, button, modifiers)
		if err == nil {
			linuxHeldButtons.SetDown(button, point, modifiers)
		}

		return err
	}

	return noMouseBackend("mouse down")
}

// MouseUpAtPoint releases the given mouse button at the point. It undoes the
// modifiers recorded at press time, so a bare "up" after a modified press
// doesn't leave the modifier held.
func MouseUpAtPoint(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	if currentLinuxBackend() == linuxBackendX11 {
		if heldModifiers, wasHeld := linuxHeldButtons.DownModifiers(button); wasHeld {
			modifiers = heldModifiers
		}

		err := x11MouseUpAtPoint(point, button, modifiers)
		if err == nil {
			linuxHeldButtons.Clear(button)
		}

		return err
	}

	if currentLinuxBackend() == linuxBackendWayland {
		err := wlrootsMouseUpAtPoint(point, button, modifiers)
		if err == nil {
			linuxHeldButtons.Clear(button)
		}

		return err
	}

	return noMouseBackend("mouse up")
}

// MouseUp releases the given mouse button at the cursor along with the
// modifiers its press holds. Used by idle cleanup.
func MouseUp(button action.MouseButton) error {
	if currentLinuxBackend() == linuxBackendX11 {
		heldModifiers, _ := linuxHeldButtons.DownModifiers(button)

		err := x11MouseUp(button, heldModifiers)
		if err == nil {
			linuxHeldButtons.Clear(button)
		}

		return err
	}

	if currentLinuxBackend() == linuxBackendWayland {
		err := wlrootsMouseUp(button)
		if err == nil {
			linuxHeldButtons.Clear(button)
		}

		return err
	}

	return noMouseBackend("mouse up")
}

// scrollPixelsPerNotch is the pixels per wheel notch, shared by every Linux
// backend.
const scrollPixelsPerNotch = 30

// scrollNotches converts delta pixels to wheel notches, rounded to nearest,
// at least one.
func scrollNotches(delta int) int {
	return max((abs(delta)+scrollPixelsPerNotch/2)/scrollPixelsPerNotch, 1)
}

// ScrollAtCursor scrolls at the cursor with modifiers held.
//
// deltaX is positive left. Every Linux layer below reads positive as right,
// so it's negated here once.
//
// Wayland scrolls go through the wlroots virtual pointer, or libei on KDE and
// GNOME, since the compositor applies natural scrolling to the uinput wheel.
// Hyprland drops virtual pointer scrolls (#1474), so it uses uinput.
//
// With smooth scroll on, the backend is checked before handing off, since an
// error on the animation goroutine can't be returned.
func ScrollAtCursor(deltaX, deltaY int, modifiers action.Modifiers) error {
	deltaX = -deltaX

	anim, ok := linuxplatform.CurrentAnimation()
	if ok && anim.Scroll.Enabled {
		err := scrollBackendAvailable()
		if err != nil {
			return err
		}

		if deltaX == 0 && deltaY == 0 {
			return nil
		}

		scrollAnim.Animate(
			deltaX,
			deltaY,
			modifiers,
			anim.Scroll.Steps,
			anim.Scroll.MaxDuration,
			anim.Scroll.DurationPerPixel,
		)

		return nil
	}

	// Drop chunks scheduled before a reload turned animation off.
	scrollAnim.Stop()

	return scrollAtCursorNow(deltaX, deltaY, modifiers)
}

// scrollAtCursorNow injects the whole scroll at once.
func scrollAtCursorNow(deltaX, deltaY int, modifiers action.Modifiers) error {
	if currentLinuxBackend() == linuxBackendX11 {
		return x11ScrollAtCursor(deltaX, deltaY, modifiers)
	}

	if currentLinuxBackend() == linuxBackendWayland {
		// Not at the top, so the fallback below still refuses a modified scroll.
		if deltaX == 0 && deltaY == 0 {
			return nil
		}

		// Release the held chord first, or a ctrl+j scroll goes out as ctrl+scroll.
		restore := liftPhysicalModifiers()
		defer restore()

		if !hyprlandKeepsUinputScroll() {
			// Uncapped, unlike X11's 50 clicks, to match Hyprland's uinput wheel.
			return wlrootsScrollAtCursor(deltaX, deltaY, modifiers)
		}

		if modifiers != 0 {
			pressed, err := pressWaylandModifiers(modifiers)
			if err != nil {
				return err
			}

			// ScrollDeviceScrollBatch returns when the kernel takes the write, so
			// wait before releasing or notches in flight lose the modifier.
			defer func() {
				waitForScrollDelivery()

				_ = releaseWaylandModifiers(pressed)
			}()

			waitForWaylandModifierPress()
		}

		// maxBatchEvents caps uinput events per write so neither the kernel evdev
		// buffer (~8192 bytes) nor the Wayland socket overflows.
		const maxBatchEvents = 50

		// fallbackCause is the uinput error, for the warning below.
		var fallbackCause error

		sendScaledScroll := func(axis int, delta int) int {
			if delta == 0 {
				return 0
			}

			totalNotches := scrollNotches(delta)

			remainingNotches := totalNotches
			batch := make([]int, 0, maxBatchEvents)

			value := 1
			if delta < 0 {
				value = -1
			}

			for remainingNotches > 0 {
				batch = append(batch, value)
				remainingNotches--

				if len(batch) >= maxBatchEvents || remainingNotches == 0 {
					err := uinputScrollBatch(axis, batch)
					if err != nil {
						// uinput failed. The virtual pointer sends the unsent notches.
						remainingNotches += len(batch)
						fallbackCause = err

						break
					}

					batch = batch[:0]
				}
			}

			return uinputScrollRemainder(
				delta, totalNotches, remainingNotches, scrollPixelsPerNotch,
			)
		}

		remainY := sendScaledScroll(uinputScrollAxisVertical, deltaY)
		remainX := sendScaledScroll(uinputScrollAxisHorizontal, deltaX)

		if remainY == 0 && remainX == 0 {
			return nil
		}

		warnUinputScrollFallback(fallbackCause)

		return wlrootsScrollAtCursor(remainX, remainY, 0)
	}

	// No backend. A plain scroll is a no-op. A modified one is refused so a
	// missing zoom doesn't look like a broken binding.
	if modifiers != 0 {
		return derrors.Newf(
			derrors.CodeNotSupported,
			"modified scroll (%s) is not supported without an X11 or Wayland backend",
			modifiers,
		)
	}

	return nil
}

// uinputScrollRemainder is the unsent part of a scroll, in pixels, for the
// virtual pointer to finish. Zero when every notch went out, so rounding
// leftovers don't become an opposite notch that Chromium cancels out.
func uinputScrollRemainder(delta, totalNotches, remainingNotches, scale int) int {
	if remainingNotches == 0 {
		return 0
	}

	pixelsSent := (totalNotches - remainingNotches) * scale
	if delta > 0 {
		return max(delta-pixelsSent, 0)
	}

	return min(delta+pixelsSent, 0)
}

// wlrootsScrollNotch returns one notch's pixel step and discrete count, in
// Wayland's convention (positive is down and right). The vertical delta is
// positive up, so that axis flips both. Their signs must agree.
func wlrootsScrollNotch(axis, delta, step int) (int, int) {
	if delta < 0 {
		step = -step
	}

	if axis == uinputScrollAxisVertical {
		step = -step
	}

	disc := 1
	if step < 0 {
		disc = -1
	}

	return step, disc
}

// uinputScrollFallbackOnce limits the fallback warning to once per process.
var uinputScrollFallbackOnce sync.Once

// warnUinputScrollFallback warns once that scrolling fell back to the
// virtual pointer. Chromium and Electron on Hyprland ignore it, so a
// /dev/uinput only root can write shows up as scroll working in Firefox but
// failing in Discord.
func warnUinputScrollFallback(cause error) {
	uinputScrollFallbackOnce.Do(func() {
		currentLogger().Warn(
			"Scrolling through the wlroots virtual pointer instead of uinput; "+
				"some clients ignore that path (grant write access to /dev/uinput, "+
				"see docs/guide/linux.md)",
			zap.Error(cause),
		)
	})
}

// hyprlandKeepsUinputScroll reports whether this session scrolls through the
// uinput wheel.
func hyprlandKeepsUinputScroll() bool {
	return currentLinuxBackend() == linuxBackendWayland && platform.IsHyprlandSession()
}

// uinput scroll axes, in the vocabulary ScrollDeviceScrollBatch takes.
const (
	uinputScrollAxisVertical   = 0
	uinputScrollAxisHorizontal = 1
)

// The virtual keyboard and uinput scroll device aren't ordered, so both sides
// of a modifier hold wait.
const (
	// modifierSyncTimeout caps how long a stalled compositor can block the
	// press barrier.
	modifierSyncTimeout = 100 * time.Millisecond
	// modifierSettleDelay is the fixed wait where no barrier exists.
	modifierSettleDelay = 5 * time.Millisecond
)

// waitForWaylandModifierPress blocks until the compositor has applied the
// modifier, using wl_display.sync. Falls back to a fixed delay with no cgo, a
// stalled compositor, or no virtual keyboard.
func waitForWaylandModifierPress() {
	if linuxplatform.WaylandSyncModifiers(modifierSyncTimeout) {
		return
	}

	time.Sleep(modifierSettleDelay)
}

// waitForScrollDelivery gives written uinput notches time to be read before
// the modifier is released. A fixed guess, since evdev has no barrier.
func waitForScrollDelivery() {
	time.Sleep(modifierSettleDelay)
}

// Test seams for the virtual keyboard event and the uinput scroll write.
var (
	waylandModifierEvent = linuxplatform.WaylandModifierEvent
	uinputScrollBatch    = eventtaplinux.ScrollDeviceScrollBatch
)

// waylandModifierKeys lists virtual keyboard modifiers in press order.
// Release walks it backwards.
var waylandModifierKeys = []struct {
	modifier action.Modifiers
	name     string
}{
	{action.ModShift, "shift"},
	{action.ModCtrl, "ctrl"},
	{action.ModAlt, "alt"},
	{action.ModCmd, "cmd"},
}

// pressWaylandModifiers presses each requested modifier and returns the set
// that went down, which the caller must release. On failure it unwinds only
// that set, since WaylandModifierEvent is refcounted and an extra release
// would lift a key the user holds.
func pressWaylandModifiers(modifiers action.Modifiers) (action.Modifiers, error) {
	var pressed action.Modifiers

	for _, key := range waylandModifierKeys {
		if !modifiers.Has(key.modifier) {
			continue
		}

		err := waylandModifierEvent(key.name, true)
		if err != nil {
			_ = releaseWaylandModifiers(pressed)

			return 0, err
		}

		pressed |= key.modifier
	}

	return pressed, nil
}

// releaseWaylandModifiers releases the set pressWaylandModifiers returned. It
// keeps going past a failure and returns the first error.
func releaseWaylandModifiers(pressed action.Modifiers) error {
	_, err := releaseWaylandModifiersRemaining(pressed)

	return err
}

// releaseWaylandModifiersRemaining is releaseWaylandModifiers that also
// returns the modifiers whose release failed.
func releaseWaylandModifiersRemaining(pressed action.Modifiers) (action.Modifiers, error) {
	var (
		firstErr  error
		remaining action.Modifiers
	)

	for _, key := range slices.Backward(waylandModifierKeys) {
		if !pressed.Has(key.modifier) {
			continue
		}

		err := waylandModifierEvent(key.name, false)
		if err != nil {
			remaining |= key.modifier

			if firstErr == nil {
				firstErr = err
			}
		}
	}

	return remaining, firstErr
}

type linuxBackend string

const (
	linuxBackendUnknown linuxBackend = "unknown"
	linuxBackendX11     linuxBackend = "x11"
	linuxBackendWayland linuxBackend = "wayland"
)

// currentLinuxBackend maps platform.DetectLinuxBackend to this package's
// backends.
func currentLinuxBackend() linuxBackend {
	switch platform.DetectLinuxBackend() {
	case platform.BackendX11:
		return linuxBackendX11
	case platform.BackendWaylandWlroots, platform.BackendWaylandKDE, platform.BackendWaylandCOSMIC,
		platform.BackendWaylandGNOME:
		return linuxBackendWayland
	case platform.BackendUnknown, platform.BackendWaylandOther:
		return linuxBackendUnknown
	}

	return linuxBackendUnknown
}
