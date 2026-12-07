//go:build linux

package linux

import "sync/atomic"

// requestedKeyboardLayout is the XKB layout general.kb_layout_to_use forces, or
// "" for automatic. Config reload writes it from another goroutine, so it is
// an atomic pointer.
var requestedKeyboardLayout atomic.Pointer[string]

// RequestedKeyboardLayout returns the forced XKB layout name, or "" for the
// automatic choice.
func RequestedKeyboardLayout() string {
	if requested := requestedKeyboardLayout.Load(); requested != nil {
		return *requested
	}

	return ""
}

// KeyboardLayouts lists the keyboard's layouts as general.kb_layout_to_use
// spells them, and the one keys resolve in.
type KeyboardLayouts struct {
	Names []string
	// Reference is the layout keys are named in, or "" for the active one.
	Reference string
	// Unmatched is true when general.kb_layout_to_use is set to a layout the
	// keymap lacks.
	Unmatched bool
}
