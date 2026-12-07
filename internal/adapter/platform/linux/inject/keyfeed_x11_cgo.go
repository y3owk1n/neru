//go:build linux && cgo

package inject

/*
#cgo linux pkg-config: x11 xtst
#include "../x11_accessibility.h"
*/
import "C"

import "github.com/y3owk1n/neru/internal/domain/action"

// x11KeycodeOffset is the X keycode minus the evdev code, on servers using an
// evdev or libinput keymap.
const x11KeycodeOffset = 8

// x11FeedKey taps evdev code keycode with exactly modifiers held and returns
// once the server has handled it. Modifiers aren't announced to the tap,
// which has yielded.
func x11FeedKey(modifiers action.Modifiers, keycode uint32) error {
	display, err := x11ActionDisplay()
	if err != nil {
		return err
	}

	// Closing syncs with the server.
	defer C.neru_ax_close_display(display)

	hold := x11HoldModifiersFor(display, modifiers, true)
	defer hold.release()

	// ParseFeedKey codes all land in X's 8 to 255.
	code := C.uint(keycode + x11KeycodeOffset)
	C.neru_ax_key_event(display, code, 1)
	C.neru_ax_key_event(display, code, 0)

	return nil
}
