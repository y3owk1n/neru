// Integration test support. Builds a capture with xkb state from the system's
// XKB layouts, with no compositor.

//go:build integration && linux && cgo

package linux

/*
#cgo pkg-config: xkbcommon
#include <stdlib.h>
#include <xkbcommon/xkbcommon.h>
#include "../../platform/linux/wayland_keymap.h"

// neru_test_keymap_text compiles layouts by name the way a compositor does and
// serializes them the way wl_keyboard.keymap sends them. The caller frees it.
static char *neru_test_keymap_text(const char *layout, const char *variant, const char *options) {
	struct xkb_context *ctx = xkb_context_new(XKB_CONTEXT_NO_FLAGS);
	if (!ctx)
		return NULL;

	struct xkb_rule_names names = {.layout = layout, .variant = variant, .options = options};
	struct xkb_keymap *keymap = xkb_keymap_new_from_names(ctx, &names, XKB_KEYMAP_COMPILE_NO_FLAGS);
	xkb_context_unref(ctx);
	if (!keymap)
		return NULL;

	char *text = xkb_keymap_get_as_string(keymap, XKB_KEYMAP_FORMAT_TEXT_V1);
	xkb_keymap_unref(keymap);
	return text;
}

// neru_test_typed is the character evdev code types in layout, with or
// without Shift, read through a fresh xkb_state rather than the level tables.
// 0 for none.
static uint32_t neru_test_typed(const char *layout, const char *variant, int group, uint16_t code, int shift) {
	struct xkb_context *ctx = xkb_context_new(XKB_CONTEXT_NO_FLAGS);
	if (!ctx)
		return 0;

	struct xkb_rule_names names = {.layout = layout, .variant = variant};
	struct xkb_keymap *keymap = xkb_keymap_new_from_names(ctx, &names, XKB_KEYMAP_COMPILE_NO_FLAGS);
	xkb_context_unref(ctx);
	if (!keymap)
		return 0;

	struct xkb_state *state = xkb_state_new(keymap);
	xkb_mod_mask_t mods = shift ? 1u << xkb_keymap_mod_get_index(keymap, XKB_MOD_NAME_SHIFT) : 0;
	xkb_state_update_mask(state, mods, 0, 0, 0, 0, (xkb_layout_index_t)group);
	uint32_t typed = xkb_state_key_get_utf32(state, (xkb_keycode_t)code + 8);

	xkb_state_unref(state);
	xkb_keymap_unref(keymap);
	return typed;
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

var errKeymapRefused = errors.New("xkbcommon could not compile the layouts")

// newTestXkbCapture returns a capture with the xkb state a compositor would
// send for these layouts, variants and options.
func newTestXkbCapture(layout, variant, options string) (*waylandEvdevCapture, error) {
	cLayout := C.CString(layout)
	defer C.free(unsafe.Pointer(cLayout))

	cVariant := C.CString(variant)
	defer C.free(unsafe.Pointer(cVariant))

	cOptions := C.CString(options)
	defer C.free(unsafe.Pointer(cOptions))

	text := C.neru_test_keymap_text(cLayout, cVariant, cOptions)
	if text == nil {
		return nil, errKeymapRefused
	}
	defer C.free(unsafe.Pointer(text))

	state := C.neru_xkb_state_create_from_keymap(text)
	if state == nil {
		return nil, errKeymapRefused
	}

	return &waylandEvdevCapture{xkbState: unsafe.Pointer(state)}, nil
}

func (capture *waylandEvdevCapture) destroyTestXkb() {
	C.neru_xkb_state_destroy((*C.neru_xkb_state)(capture.xkbState))
	capture.xkbState = nil
}

// typed is the character code types in group of the named layouts, with or
// without Shift, from a fresh xkb state. 0 for none.
func typed(layout, variant string, group int, code uint16, shift bool) rune {
	cLayout := C.CString(layout)
	defer C.free(unsafe.Pointer(cLayout))

	cVariant := C.CString(variant)
	defer C.free(unsafe.Pointer(cVariant))

	var cShift C.int
	if shift {
		cShift = 1
	}

	return rune(C.neru_test_typed(cLayout, cVariant, C.int(group), C.uint16_t(code), cShift))
}

// referenceGroup is the layout index keys resolve in, 0 for the live one.
func (capture *waylandEvdevCapture) referenceGroup() int {
	return max(int(C.neru_xkb_state_reference_index((*C.neru_xkb_state)(capture.xkbState))), 0)
}

// codeForChar is the key feeds type char with, and whether it takes Shift.
func (capture *waylandEvdevCapture) codeForChar(char rune) (uint16, bool) {
	var shift C.int

	code := C.neru_xkb_state_code_for_char(
		(*C.neru_xkb_state)(capture.xkbState), C.uint32_t(char), &shift)

	return uint16(code), shift != 0
}
