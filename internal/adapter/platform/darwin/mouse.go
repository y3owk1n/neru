//go:build darwin

package darwin

/*
#include "accessibility.h"
*/
import "C"

import (
	"image"

	"github.com/y3owk1n/neru/internal/adapter/platform/cursoranim"
	"github.com/y3owk1n/neru/internal/adapter/platform/mousestate"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/geometry"
)

// heldButtons records which mouse buttons Neru is currently holding down.
var heldButtons mousestate.Tracker

var (
	postCursorStep = cursorStep(postCursorMoveEvent)
	cursorAnimator = cursoranim.New(CursorPosition, postCursorStep)
)

// postCursorMoveEvent posts one cursor move or drag event through CoreGraphics.
func postCursorMoveEvent(point image.Point, eventType, button uint32) {
	pos := C.CGPoint{x: C.double(point.X), y: C.double(point.Y)}
	C.NeruPostMouseMoveEventWithButton(pos, C.CGEventType(eventType), C.CGMouseButton(button))
}

// cursorStep returns a glide step that posts through post, as a drag while a
// button is held.
func cursorStep(post func(point image.Point, eventType, button uint32)) func(image.Point) error {
	return func(point image.Point) error {
		eventType, button := dragEventType()
		post(point, uint32(eventType), uint32(button))

		return nil
	}
}

// cgButtonEvents holds the CGEvent types and button number for a mouse button.
type cgButtonEvents struct {
	down    C.CGEventType
	up      C.CGEventType
	dragged C.CGEventType
	button  C.CGMouseButton
}

// eventsForButton returns the CGEvent types addressing the given button.
func eventsForButton(button action.MouseButton) cgButtonEvents {
	switch button {
	case action.ButtonRight:
		return cgButtonEvents{
			down:    C.kCGEventRightMouseDown,
			up:      C.kCGEventRightMouseUp,
			dragged: C.kCGEventRightMouseDragged,
			button:  C.kCGMouseButtonRight,
		}
	case action.ButtonMiddle:
		return cgButtonEvents{
			down:    C.kCGEventOtherMouseDown,
			up:      C.kCGEventOtherMouseUp,
			dragged: C.kCGEventOtherMouseDragged,
			button:  C.kCGMouseButtonCenter,
		}
	case action.ButtonLeft:
		fallthrough
	default:
		return cgButtonEvents{
			down:    C.kCGEventLeftMouseDown,
			up:      C.kCGEventLeftMouseUp,
			dragged: C.kCGEventLeftMouseDragged,
			button:  C.kCGMouseButtonLeft,
		}
	}
}

// nextClickCount advances the click count a click of button at point gets,
// as the click path does with the system double-click interval.
func nextClickCount(
	button action.MouseButton,
	point image.Point,
	nowMs int64,
	intervalMs float64,
) int {
	pos := C.CGPoint{x: C.CGFloat(point.X), y: C.CGFloat(point.Y)}

	return int(C.NeruNextClickCount(
		eventsForButton(button).button, pos, C.longlong(nowMs), C.double(intervalMs),
	))
}

// IsMouseButtonDown returns whether the given mouse button is down.
func IsMouseButtonDown(button action.MouseButton) bool {
	return heldButtons.IsDown(button)
}

// EnsureMouseUp releases every mouse button Neru is holding. MouseUp clears a
// button only after its release posts, so a failed release is retried next time.
func EnsureMouseUp() {
	for _, button := range heldButtons.HeldButtons() {
		_ = MouseUp(button)
	}
}

// dragEventType returns the event type and button for a cursor move. With a
// button held it must be a drag or the app never sees one. With several held,
// the first wins since an event has only one button.
func dragEventType() (C.CGEventType, C.CGMouseButton) {
	held := heldButtons.HeldButtons()
	if len(held) == 0 {
		return C.kCGEventMouseMoved, C.kCGMouseButtonLeft
	}

	events := eventsForButton(held[0])

	return events.dragged, events.button
}

// releaseMoveType returns the event type and button for the move onto a
// release point. It drags as button while button is held, else as any held
// button, so the app sees the drag reach the point.
func releaseMoveType(button action.MouseButton) (C.CGEventType, C.CGMouseButton) {
	if heldButtons.IsDown(button) {
		events := eventsForButton(button)

		return events.dragged, events.button
	}

	return dragEventType()
}

// MoveMouse moves the mouse cursor to the specified point.
// If bypassSmooth is true, smooth cursor configuration is bypassed.
func MoveMouse(point image.Point, bypassSmooth bool) {
	anim, ok := currentAnimation()
	if ok && anim.Cursor.MoveMouseEnabled && !bypassSmooth {
		MoveMouseSmooth(point, anim.Cursor.Steps)
	} else {
		PostMouseMove(point)
	}
}

// PostMouseMove posts one absolute move (a drag while a button is held) and
// returns at once. No animation, so a motion loop can call it every tick.
func PostMouseMove(point image.Point) {
	cursorAnimator.Stop()

	_ = postCursorStep(point)
}

// MoveMouseSmooth moves the mouse cursor smoothly to the specified point.
func MoveMouseSmooth(end image.Point, steps int) {
	maxDuration, durationPerPixel := 200, 0.1
	if anim, ok := currentAnimation(); ok {
		maxDuration, durationPerPixel = anim.Cursor.MaxDuration, anim.Cursor.DurationPerPixel
	}

	cursorAnimator.AnimateTo(end, steps, maxDuration, durationPerPixel)
}

// MoveMouseRelativeSmooth animates a relative move over
// smooth_cursor.relative_movement_duration. Returns false when smooth cursor
// is off or unwired, and the caller warps.
//
// Mid-animation, the delta adds to the pending endpoint so key repeat loses
// nothing. The target is clamped to the active screen like the warp path, which
// also stops the endpoint drifting off a screen edge.
func MoveMouseRelativeSmooth(delta image.Point) bool {
	anim, ok := currentAnimation()
	if !ok || !anim.Cursor.MoveMouseEnabled {
		return false
	}

	bounds := ActiveScreenBounds()
	cursorAnimator.AnimateRelativeBy(
		delta,
		func(p image.Point) image.Point {
			return image.Point{
				X: geometry.ClampInt(p.X, bounds.Min.X, max(bounds.Max.X-1, bounds.Min.X)),
				Y: geometry.ClampInt(p.Y, bounds.Min.Y, max(bounds.Max.Y-1, bounds.Min.Y)),
			}
		},
		anim.Cursor.Steps,
		anim.Cursor.RelativeMovementDuration,
	)

	return true
}

// CursorPosition returns the current cursor position.
func CursorPosition() image.Point {
	pos := C.NeruGetCurrentCursorPosition()

	return image.Point{X: int(pos.x), Y: int(pos.y)}
}

// LeftClickAtPoint performs a left mouse click at the specified point.
func LeftClickAtPoint(point image.Point, restoreCursor bool, modifiers action.Modifiers) error {
	cursorAnimator.Stop()

	pos := C.CGPoint{x: C.double(point.X), y: C.double(point.Y)}
	result := C.NeruPerformLeftClickAtPosition(
		pos,
		C.bool(restoreCursor),
		modifiersToCGEventFlags(modifiers),
	)
	if result == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to perform left-click at position (%d, %d)",
			point.X,
			point.Y,
		)
	}

	return nil
}

// RightClickAtPoint performs a right mouse click at the specified point.
func RightClickAtPoint(point image.Point, restoreCursor bool, modifiers action.Modifiers) error {
	cursorAnimator.Stop()

	pos := C.CGPoint{x: C.double(point.X), y: C.double(point.Y)}
	result := C.NeruPerformRightClickAtPosition(
		pos,
		C.bool(restoreCursor),
		modifiersToCGEventFlags(modifiers),
	)
	if result == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to perform right-click at position (%d, %d)",
			point.X,
			point.Y,
		)
	}

	return nil
}

// MiddleClickAtPoint performs a middle mouse click at the specified point.
func MiddleClickAtPoint(point image.Point, restoreCursor bool, modifiers action.Modifiers) error {
	cursorAnimator.Stop()

	pos := C.CGPoint{x: C.double(point.X), y: C.double(point.Y)}
	result := C.NeruPerformMiddleClickAtPosition(
		pos,
		C.bool(restoreCursor),
		modifiersToCGEventFlags(modifiers),
	)
	if result == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to perform middle-click at position (%d, %d)",
			point.X,
			point.Y,
		)
	}

	return nil
}

// MouseDownAtPoint presses and holds the given mouse button at the specified point.
func MouseDownAtPoint(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	cursorAnimator.Stop()

	// Read before SetDown, so only a button already held makes it a drag.
	move, moveButton := dragEventType()

	// Record first so a racing move still posts as a drag. Rolled back on failure.
	heldButtons.SetDown(button, point, modifiers)

	events := eventsForButton(button)
	pos := C.CGPoint{x: C.double(point.X), y: C.double(point.Y)}

	result := C.NeruPerformMouseDownAtPosition(
		pos,
		move,
		moveButton,
		events.down,
		events.button,
		modifiersToCGEventFlags(modifiers),
	)
	if result == 0 {
		heldButtons.Clear(button)

		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to perform %s-mouse-down at position (%d, %d)",
			button,
			point.X,
			point.Y,
		)
	}

	return nil
}

// MouseUpAtPoint releases the given mouse button at the specified point.
func MouseUpAtPoint(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	cursorAnimator.Stop()

	events := eventsForButton(button)
	pos := C.CGPoint{x: C.double(point.X), y: C.double(point.Y)}

	move, moveButton := releaseMoveType(button)

	result := C.NeruPerformMouseUpAtPosition(
		pos,
		move,
		moveButton,
		events.up,
		events.button,
		modifiersToCGEventFlags(modifiers),
	)
	if result == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to perform %s-mouse-up at position (%d, %d)",
			button,
			point.X,
			point.Y,
		)
	}

	heldButtons.Clear(button)

	return nil
}

// MouseUp releases the given mouse button at the current cursor position.
func MouseUp(button action.MouseButton) error {
	cursorAnimator.Stop()

	events := eventsForButton(button)

	result := C.NeruPerformMouseUpAtCursor(events.up, events.button)
	if result == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to perform %s-mouse-up at cursor",
			button,
		)
	}

	heldButtons.Clear(button)

	return nil
}

// ScrollAtCursor scrolls at the cursor with modifiers set on the event, so
// ctrl+scroll zooms. Under smooth scroll the modifiers go in the animation
// request and are set on each chunk.
func ScrollAtCursor(deltaX, deltaY int, modifiers action.Modifiers) error {
	anim, ok := currentAnimation()
	if ok && anim.Scroll.Enabled {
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

	scrollAnim.Stop()

	pos := CursorPosition()
	cgPos := C.CGPoint{x: C.double(pos.X), y: C.double(pos.Y)}
	result := C.NeruScrollAtPoint(
		cgPos,
		C.int(deltaX),
		C.int(deltaY),
		modifiersToCGEventFlags(modifiers),
	)

	if result == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to scroll at cursor with delta (%d, %d)",
			deltaX,
			deltaY,
		)
	}

	return nil
}

// modifiersToCGEventFlags converts domain Modifiers to macOS CGEventFlags.
func modifiersToCGEventFlags(mods action.Modifiers) C.CGEventFlags {
	var flags C.CGEventFlags
	if mods.Has(action.ModCmd) {
		flags |= C.kCGEventFlagMaskCommand
	}
	if mods.Has(action.ModShift) {
		flags |= C.kCGEventFlagMaskShift
	}
	if mods.Has(action.ModAlt) {
		flags |= C.kCGEventFlagMaskAlternate
	}
	if mods.Has(action.ModCtrl) {
		flags |= C.kCGEventFlagMaskControl
	}

	return flags
}
