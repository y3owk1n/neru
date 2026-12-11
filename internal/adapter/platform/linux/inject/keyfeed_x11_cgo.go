//go:build linux && cgo

package inject

/*
#cgo linux pkg-config: x11 xtst
#include "../x11_accessibility.h"
*/
import "C"

// x11KeycodeOffset is the X keycode minus the evdev code, on servers using an
// evdev or libinput keymap.
const x11KeycodeOffset = 8

// FeedKeyX11 types a key or chord such as "Ctrl+Shift+Space" into the focused
// window through XTest, with the tap yielded for the key. It returns once the
// server has handled the key, so the grab can't come back early. A character
// goes on the key that types it in the active group, looked up before the
// yield. Modifiers share the click hold, so a held modifier isn't pressed
// twice.
func FeedKeyX11(key string) error {
	display, err := x11ActionDisplay()
	if err != nil {
		// A bad key reports itself before a missing display.
		_, _, parseErr := parseX11Chord(key, nil)
		if parseErr != nil {
			return parseErr
		}

		return err
	}

	defer C.neru_ax_close_display(display)

	modifiers, keycode, err := parseX11Chord(key, func(char rune) (uint32, bool, bool) {
		var shift C.int

		code := C.neru_ax_keycode_for_char(display, C.uint(char), &shift)
		if code < x11KeycodeOffset {
			return 0, false, false
		}

		return uint32(code) - x11KeycodeOffset, shift != 0, true
	})
	if err != nil {
		return err
	}

	return YieldKeyboard(func() error {
		hold := x11HoldModifiersFor(display, modifiers, true)

		// ParseFeedKey codes all land in X's 8 to 255.
		code := C.uint(keycode + x11KeycodeOffset)
		C.neru_ax_key_event(display, code, 1)
		C.neru_ax_key_event(display, code, 0)
		hold.release()

		// Sync inside the yield, so the key and the modifier releases land
		// before the tap grabs again.
		C.neru_ax_sync(display)

		return nil
	})
}
