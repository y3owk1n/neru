//go:build linux && cgo

package inject

/*
#cgo linux pkg-config: x11 xtst
#include <stdlib.h>
#include "../x11_accessibility.h"
#include "../x11_system.h"
*/
import "C"

import (
	"image"
	"math"
	"os"

	_ "github.com/y3owk1n/neru/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/internal/adapter/platform/scrollanim"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/action"
)

const (
	mouseButtonLeft   = 1
	mouseButtonRight  = 3
	mouseButtonMiddle = 2
	mouseButtonBack   = 7
)

func x11MoveMouseToPoint(point image.Point) error {
	display, err := x11ActionDisplay()
	if err != nil {
		return err
	}
	defer C.neru_ax_close_display(display)

	if C.neru_ax_move_pointer(display, C.int(point.X), C.int(point.Y)) == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to move X11 pointer to (%d, %d)",
			point.X,
			point.Y,
		)
	}

	return nil
}

// x11PointerPosition reads the pointer position on the caller's display. It
// reports false when the server didn't answer.
func x11PointerPosition(display *C.Display) (image.Point, bool) {
	var x, y C.int
	if C.neru_ax_query_pointer(display, &x, &y) == 0 {
		return image.Point{}, false
	}

	return image.Point{X: int(x), Y: int(y)}, true
}

func x11LeftClickAtPoint(point image.Point, restoreCursor bool, modifiers action.Modifiers) error {
	return x11ClickButtonAtPoint(point, restoreCursor, modifiers, mouseButtonLeft)
}

func x11RightClickAtPoint(point image.Point, restoreCursor bool, modifiers action.Modifiers) error {
	return x11ClickButtonAtPoint(point, restoreCursor, modifiers, mouseButtonRight)
}

func x11MiddleClickAtPoint(
	point image.Point,
	restoreCursor bool,
	modifiers action.Modifiers,
) error {
	return x11ClickButtonAtPoint(point, restoreCursor, modifiers, mouseButtonMiddle)
}

// x11Button maps a domain mouse button to its X11 button number.
func x11Button(button action.MouseButton) C.uint {
	switch button {
	case action.ButtonRight:
		return mouseButtonRight
	case action.ButtonMiddle:
		return mouseButtonMiddle
	case action.ButtonLeft:
		fallthrough
	default:
		return mouseButtonLeft
	}
}

func x11MouseDownAtPoint(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	return x11MouseButtonAtPoint(point, modifiers, x11Button(button), true, false)
}

func x11MouseUpAtPoint(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	return x11MouseButtonAtPoint(point, modifiers, x11Button(button), false, false)
}

// x11MouseUp releases button at the cursor and undoes its press's modifier
// hold. modifiers is used only when there's no recorded press.
func x11MouseUp(button action.MouseButton, modifiers action.Modifiers) error {
	display, err := x11ActionDisplay()
	if err != nil {
		return err
	}
	defer C.neru_ax_close_display(display)

	// Released before the display closes (defers run LIFO).
	hold := x11ResumeModifierHold(display, x11Button(button), modifiers)
	defer hold.release()

	if C.neru_ax_button(display, x11Button(button), 0) == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to release %s mouse button on X11",
			button,
		)
	}

	return nil
}

func x11ScrollAtCursor(deltaX, deltaY int, modifiers action.Modifiers) error {
	display, err := x11ActionDisplay()
	if err != nil {
		return err
	}
	defer C.neru_ax_close_display(display)

	// Held across every click. Released before the display closes.
	hold := x11HoldModifiers(display, modifiers)
	defer hold.release()

	// X11 scrolls with buttons 4 to 7. The click count is capped so a huge
	// delta (ScrollStepFull=1000000) doesn't flood X11.
	const maxClicks = maxScrollUnitsPerRequest

	if deltaY != 0 {
		yClicks := min(scrollNotches(deltaY), maxClicks)

		for range yClicks {
			const mouseButtonVerticalScroll = 4
			button := C.uint(mouseButtonVerticalScroll)

			if deltaY < 0 {
				button = 5
			}

			if C.neru_ax_button(display, button, 1) == 0 ||
				C.neru_ax_button(display, button, 0) == 0 {
				return derrors.New(derrors.CodeActionFailed, "failed vertical scroll event on X11")
			}
		}
	}

	if deltaX != 0 {
		xClicks := min(scrollNotches(deltaX), maxClicks)

		for range xClicks {
			const mouseButtonHorizontalScrollRight = 7
			button := C.uint(mouseButtonHorizontalScrollRight)

			if deltaX < 0 {
				button = 6
			}

			if C.neru_ax_button(display, button, 1) == 0 ||
				C.neru_ax_button(display, button, 0) == 0 {
				return derrors.New(
					derrors.CodeActionFailed,
					"failed horizontal scroll event on X11",
				)
			}
		}
	}

	return nil
}

// X11 scroll buttons, in the order a wheel reports them.
const (
	x11ScrollUp    = C.uint(4)
	x11ScrollDown  = C.uint(5)
	x11ScrollLeft  = C.uint(6)
	x11ScrollRight = C.uint(7)
)

// x11ScrollSession injects an animated X11 scroll as wheel button clicks,
// holding the display and modifiers for the animation. XTEST has no smooth
// scroll axis, so granularity is one notch.
type x11ScrollSession struct {
	display *C.Display
	hold    x11ModifierHold
}

// x11ScrollBackendAvailable reports whether an animated scroll could inject
// here, without opening a connection.
func x11ScrollBackendAvailable() error {
	if os.Getenv("DISPLAY") == "" {
		return derrors.New(
			derrors.CodeNotSupported,
			"DISPLAY is not set, so the X11 action backend is unavailable",
		)
	}

	return nil
}

func newX11ScrollSession(modifiers action.Modifiers) (scrollanim.Session, error) {
	display, err := x11ActionDisplay()
	if err != nil {
		return nil, err
	}

	// One hold for the whole animation.
	return &x11ScrollSession{display: display, hold: x11HoldModifiers(display, modifiers)}, nil
}

func (s *x11ScrollSession) Granularity() float64 { return scrollPixelsPerNotch }

func (s *x11ScrollSession) Inject(deltaX, deltaY float64) error {
	err := s.clickAxis(deltaY, x11ScrollUp, x11ScrollDown)
	if err != nil {
		return err
	}

	return s.clickAxis(deltaX, x11ScrollRight, x11ScrollLeft)
}

func (s *x11ScrollSession) Close() {
	s.hold.release()
	C.neru_ax_close_display(s.display)
}

// clickAxis emits one chunk as wheel clicks. Chunks are whole notches, so
// rounding only absorbs float error.
func (s *x11ScrollSession) clickAxis(delta float64, positive, negative C.uint) error {
	if delta == 0 {
		return nil
	}

	button := positive
	if delta < 0 {
		button = negative
	}

	clicks := int(math.Round(math.Abs(delta) / scrollPixelsPerNotch))

	for range clicks {
		if C.neru_ax_button(s.display, button, 1) == 0 ||
			C.neru_ax_button(s.display, button, 0) == 0 {
			return derrors.New(derrors.CodeActionFailed, "failed scroll event on X11")
		}
	}

	return nil
}

func x11ClickButtonAtPoint(
	point image.Point,
	restoreCursor bool,
	modifiers action.Modifiers,
	button C.uint,
) error {
	display, err := x11ActionDisplay()
	if err != nil {
		return err
	}

	defer C.neru_ax_close_display(display)

	var original image.Point

	restore := false
	if restoreCursor {
		original, restore = x11PointerPosition(display)
	}

	// Released before the display closes (defers run LIFO).
	hold := x11HoldModifiers(display, modifiers)
	defer hold.release()

	if C.neru_ax_move_pointer(display, C.int(point.X), C.int(point.Y)) == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to move X11 pointer to (%d, %d)",
			point.X,
			point.Y,
		)
	}

	if C.neru_ax_button(display, button, 1) == 0 ||
		C.neru_ax_button(display, button, 0) == 0 {
		return derrors.New(
			derrors.CodeActionFailed,
			"failed to dispatch X11 button click",
		)
	}

	if restore {
		_ = C.neru_ax_move_pointer(display, C.int(original.X), C.int(original.Y))
	}

	return nil
}

func x11MouseButtonAtPoint(
	point image.Point,
	modifiers action.Modifiers,
	button C.uint,
	isDown bool,
	restoreCursor bool,
) error {
	display, err := x11ActionDisplay()
	if err != nil {
		return err
	}
	defer C.neru_ax_close_display(display)

	var original image.Point

	restore := false
	if restoreCursor {
		original, restore = x11PointerPosition(display)
	}

	// A press takes the hold and its release picks it up, so the whole drag
	// has the same modifiers. Only a release undoes it.
	var hold x11ModifierHold

	if isDown {
		hold = x11HoldModifiers(display, modifiers)
	} else {
		hold = x11ResumeModifierHold(display, button, modifiers)

		defer hold.release()
	}

	if C.neru_ax_move_pointer(display, C.int(point.X), C.int(point.Y)) == 0 {
		// No release will follow a failed press, so undo the hold here.
		if isDown {
			hold.release()
		}

		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to move X11 pointer to (%d, %d)",
			point.X,
			point.Y,
		)
	}

	pressed := 0
	if isDown {
		pressed = 1
	}

	if C.neru_ax_button(display, button, C.int(pressed)) == 0 {
		// Same as above.
		if isDown {
			hold.release()
		}

		return derrors.New(
			derrors.CodeActionFailed,
			"failed to dispatch X11 mouse button event",
		)
	}

	// The release picks up the hold.
	if isDown {
		hold.keepForRelease(button)
	}

	if restore {
		_ = C.neru_ax_move_pointer(display, C.int(original.X), C.int(original.Y))
	}

	return nil
}

func x11ActionDisplay() (*C.Display, error) {
	if os.Getenv("DISPLAY") == "" {
		return nil, derrors.New(
			derrors.CodeNotSupported,
			"DISPLAY is not set, so the X11 action backend is unavailable",
		)
	}

	display := C.neru_ax_open_display()
	if display == nil {
		return nil, derrors.New(
			derrors.CodeActionFailed,
			"failed to open X11 display for mouse injection",
		)
	}

	return display, nil
}
