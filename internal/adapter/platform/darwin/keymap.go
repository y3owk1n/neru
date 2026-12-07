//go:build darwin

package darwin

/*
#include "keymap.h"
#include <stdlib.h>

extern void keymapLayoutChangeBridge(void);
*/
import "C"

import (
	"slices"
	"strings"
	"unsafe"
)

// KeymapLayoutChangeHandler is called after keyboard layout maps are rebuilt.
type KeymapLayoutChangeHandler func()

var keymapLayoutChangeSlot cgoSlot[KeymapLayoutChangeHandler]

// SetKeymapLayoutChangeHandler registers a callback run after the layout maps
// rebuild, such as on a switch from US to Dvorak. Pass nil to unregister.
func SetKeymapLayoutChangeHandler(handler KeymapLayoutChangeHandler) {
	keymapLayoutChangeSlot.Set(handler)
	if handler != nil {
		C.NeruSetKeymapLayoutChangeCallback2(
			C.KeymapLayoutChangeCallback(C.keymapLayoutChangeBridge),
		)
	} else {
		C.NeruSetKeymapLayoutChangeCallback2(nil)
	}
}

//export keymapLayoutChangeBridge
func keymapLayoutChangeBridge() {
	keymapLayoutChangeSlot.withValidAsync(func(handler KeymapLayoutChangeHandler) {
		handler()
	})
}

// KeyCodeToCharacter returns the key string the event tap produces for a key
// code and CGEventFlags. That is a character ("a", "5", ".") or a named key
// for keys that fold to one (numpad Enter is "Return"), or "" if unresolved.
// For tests.
func KeyCodeToCharacter(keyCode uint16, flags uint64) string {
	cStr := C.NeruCopyKeyCodeToCharacter(C.CGKeyCode(keyCode), C.CGEventFlags(flags))
	if cStr == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(cStr))

	return C.GoString(cStr)
}

// KeyCodeToName returns the layout independent name for a key code ("Return",
// "Escape", "A"), or "" if it has none. For tests.
func KeyCodeToName(keyCode uint16) string {
	cStr := C.NeruCopyKeyCodeToName(C.CGKeyCode(keyCode))
	if cStr == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(cStr))

	return C.GoString(cStr)
}

// SetReferenceKeyboardLayout sets the reference layout for key translation.
// Empty inputSourceID means automatic fallback. Returns false only when a
// non-empty ID couldn't be resolved. If the main queue stalls, the apply stays
// queued and this returns true. The queued apply warns on failure and
// KeyboardLayouts reports it.
func SetReferenceKeyboardLayout(inputSourceID string) bool {
	layoutID := strings.TrimSpace(inputSourceID)
	var cLayoutID *C.char
	if layoutID != "" {
		cLayoutID = C.CString(layoutID)
		defer C.free(unsafe.Pointer(cLayoutID))
	}

	return C.NeruSetReferenceKeyboardLayout(cLayoutID) != 0
}

// KeyboardLayouts returns the enabled layouts by input source ID (the form
// general.kb_layout_to_use takes), the layout keys are named in, and whether
// kb_layout_to_use is unmatched. Unmatched means the resolver couldn't find it,
// or found one that's since been disabled.
//
// Reads on the main thread, as TIS requires. If the main queue doesn't answer
// within 500ms it returns no names and no reference, and unmatched is the
// resolver's last result, false while another apply is queued.
func KeyboardLayouts() ([]string, string, bool) {
	var cIDs, cReference *C.char
	var cResolved C.int

	C.NeruCopyKeyboardLayouts(&cIDs, &cReference, &cResolved)
	defer C.free(unsafe.Pointer(cIDs))
	defer C.free(unsafe.Pointer(cReference))

	var names []string
	if ids := C.GoString(cIDs); ids != "" {
		names = strings.Split(ids, "\n")
	}

	// With no names listed, only the resolver can say the layout is missing.
	reference := C.GoString(cReference)
	unmatched := cResolved == 0 || (len(names) > 0 && !slices.Contains(names, reference))

	return names, reference, unmatched
}
