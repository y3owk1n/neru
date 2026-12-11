// XKB translation for evdev key codes. On the capture so the mode tap
// (evdev_session_cgo.go) and hotkey listener (global_hotkey_cgo.go) name keys
// the same way on any layout.

//go:build linux && cgo

package linux

/*
#include <stdlib.h>
#include "../../platform/linux/evdev.h"
#include "../../platform/linux/wayland_keymap.h"
*/
import "C"

import (
	"sync/atomic"
	"unsafe"

	"go.uber.org/zap"
)

// waylandKeyboardLayouts is the last layout list a Wayland capture published,
// for neru doctor, which reads it from another goroutine.
var waylandKeyboardLayouts atomic.Pointer[KeyboardLayouts]

// keyName resolves a scan code to the name bindings match, using live
// modifiers in the reference layout (the first ASCII capable one). On us,ru
// with Russian active, the key left of W still matches q. Without a keymap it
// uses the built-in us scan code table.
func (capture *waylandEvdevCapture) keyName(code uint16) string {
	if capture == nil || capture.xkbState == nil {
		return evdevKeyName(code)
	}

	capture.applyRequestedLayout()

	var buf [64]C.char
	if C.neru_xkb_state_key_get_command_name(
		(*C.neru_xkb_state)(capture.xkbState),
		C.uint16_t(code),
		&buf[0],
		C.size_t(len(buf)),
	) == 0 {
		return C.GoString(&buf[0])
	}

	return evdevKeyName(code)
}

// keyText returns the character a scan code types in the reference layout
// with the live modifiers, Shift included, or "" for none or without a keymap.
func (capture *waylandEvdevCapture) keyText(code uint16) string {
	if capture == nil || capture.xkbState == nil {
		return ""
	}

	var buf [16]C.char
	if C.neru_xkb_state_key_get_text(
		(*C.neru_xkb_state)(capture.xkbState),
		C.uint16_t(code),
		&buf[0],
		C.size_t(len(buf)),
	) != 0 {
		return ""
	}

	return C.GoString(&buf[0])
}

// applyRequestedLayout applies general.kb_layout_to_use to the xkb state when
// it changed. Runs before every key, at the cost of one atomic load.
func (capture *waylandEvdevCapture) applyRequestedLayout() {
	requested := requestedKeyboardLayout.Load()
	if requested == capture.appliedLayout {
		return
	}

	capture.appliedLayout = requested

	var name string
	if requested != nil {
		name = *requested
	}

	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))

	state := (*C.neru_xkb_state)(capture.xkbState)
	if C.neru_xkb_state_set_reference_layout(state, cName) == 0 && capture.logger != nil {
		capture.logger.Warn(
			"Configured keyboard layout is not in the compositor's keymap; using automatic selection",
			zap.String("layout_id", name),
			zap.Int("layouts", int(C.neru_xkb_state_layout_count(state))),
		)
	}

	waylandKeyboardLayouts.Store(capture.keyboardLayouts())
}

// keyboardLayouts lists the keymap's layouts by XKB name and marks the
// reference one.
func (capture *waylandEvdevCapture) keyboardLayouts() *KeyboardLayouts {
	state := (*C.neru_xkb_state)(capture.xkbState)
	layouts := &KeyboardLayouts{Unmatched: C.neru_xkb_state_reference_found(state) == 0}

	for layout := range int(C.neru_xkb_state_layout_count(state)) {
		name := C.neru_xkb_state_layout_name(state, C.int(layout))
		if name == nil {
			continue
		}

		layouts.Names = append(layouts.Names, C.GoString(name))
		if int(C.neru_xkb_state_reference_index(state)) == layout {
			layouts.Reference = C.GoString(name)
		}
	}

	return layouts
}

// liveKeyName resolves a scan code in the keyboard's current layout.
// modifierName uses it because a remap like ctrl:swapcaps belongs to that
// layout.
func (capture *waylandEvdevCapture) liveKeyName(code uint16) string {
	var buf [64]C.char
	if C.neru_xkb_state_key_get_name(
		(*C.neru_xkb_state)(capture.xkbState),
		C.uint16_t(code),
		&buf[0],
		C.size_t(len(buf)),
	) != 0 {
		return ""
	}

	return C.GoString(&buf[0])
}

// xkbKeysymName returns the name keyName gives a resolved keysym. It needs no
// keymap. The name is the typed character, or else the folded keysym name.
// The overlay keyboard fallback names keys with the same C function.
func xkbKeysymName(keysym uint32) string {
	var buf [64]C.char
	if C.neru_xkb_keysym_name(C.uint32_t(keysym), &buf[0], C.size_t(len(buf))) != 0 {
		return ""
	}

	return C.GoString(&buf[0])
}

// modifierName returns the modifier name XKB resolves for a scan code, or ""
// for other keys. Remaps like ctrl:swapcaps give the remapped name.
func (capture *waylandEvdevCapture) modifierName(code uint16) string {
	if capture == nil || capture.xkbState == nil {
		return evdevModifierName(code)
	}

	key := capture.liveKeyName(code)
	if key == "" {
		return evdevModifierName(code)
	}

	switch key {
	case "Shift_L", "Shift_R":
		return evdevModifierShift
	case "Control_L", "Control_R":
		return evdevModifierCtrl
	case "Alt_L", "Alt_R":
		return evdevModifierAlt
	case "Meta_L", "Meta_R", "Super_L", "Super_R", "Hyper_L", "Hyper_R":
		return evdevModifierCmd
	}

	return ""
}

// feedKey tells xkb_state a key went down or up, so lock modifiers and the
// layout group stay current.
func (capture *waylandEvdevCapture) feedKey(code uint16, isDown bool) {
	if capture == nil || capture.xkbState == nil {
		return
	}

	down := C.int(0)
	if isDown {
		down = C.int(1)
	}

	C.neru_xkb_state_key((*C.neru_xkb_state)(capture.xkbState), C.uint16_t(code), down)
}

// pollKeymap reads the compositor's updates without blocking and rebuilds the
// state when the keymap changed or the connection dropped. Returns true for a
// fresh state, which has no key history.
func (capture *waylandEvdevCapture) pollKeymap() bool {
	// Already logged once for a state that never came up. Don't repeat it
	// every two seconds.
	if capture == nil || capture.xkbState == nil {
		return false
	}

	// Applied here too, so a forced layout shows in neru doctor without a key
	// press.
	capture.applyRequestedLayout()

	switch C.neru_xkb_state_dispatch((*C.neru_xkb_state)(capture.xkbState)) {
	case 0:
		return false
	case 1:
		// The new keymap may lack the forced layout, or number it differently.
		capture.appliedLayout = nil
		capture.applyRequestedLayout()

		// A fresh state's lock modifiers are stale. Read them off the devices.
		capture.syncLeds()
	default:
		capture.refreshXkbState()
	}

	return true
}

// refreshXkbState rebuilds xkb_state from the compositor's keymap, then syncs
// lock modifiers from the LEDs. Runs at proxy start and when pollKeymap finds
// the connection gone.
func (capture *waylandEvdevCapture) refreshXkbState() {
	if capture == nil {
		return
	}

	if capture.xkbState != nil {
		C.neru_xkb_state_destroy((*C.neru_xkb_state)(capture.xkbState))
	}

	xkb := C.neru_xkb_state_create()
	capture.xkbState = unsafe.Pointer(xkb)
	capture.appliedLayout = nil

	// A failed rebuild leaves no layouts, so neru doctor must not show the old
	// ones.
	waylandKeyboardLayouts.Store(nil)

	if xkb == nil {
		if capture.logger != nil {
			capture.logger.Error(
				"Failed to initialize Wayland xkb_state; XKB options will be ignored, " +
					"falling back to hardcoded evdev key names",
			)
		}

		return
	}

	if C.neru_xkb_state_layout_count(xkb) == 0 && capture.logger != nil {
		capture.logger.Warn(
			"No keymap from the compositor yet, so key names use the " +
				"hardcoded evdev table until one arrives",
		)
	}

	capture.applyRequestedLayout()
	capture.syncLeds()
}

// syncLeds sets the xkb lock modifiers from the device LEDs, the kernel's
// NumLock and CapsLock state when the state has no key history.
func (capture *waylandEvdevCapture) syncLeds() {
	if capture == nil || capture.xkbState == nil {
		return
	}

	numLock := C.int(0)
	capsLock := C.int(0)

	capture.deviceMu.Lock()
	for _, file := range capture.files {
		fd := C.int(file.Fd())
		if C.neru_evdev_led_is_on(fd, C.uint(0)) != 0 {
			numLock = 1
		}

		if C.neru_evdev_led_is_on(fd, C.uint(1)) != 0 {
			capsLock = 1
		}
	}
	capture.deviceMu.Unlock()

	C.neru_xkb_state_sync_leds((*C.neru_xkb_state)(capture.xkbState), numLock, capsLock)
}
