//go:build darwin

package darwin

/*
#include "overlay.h"
*/
import "C"

// HideSystemCursor hides the system cursor.
func HideSystemCursor() {
	C.NeruHideSystemCursor()
}

// ShowSystemCursor shows the system cursor.
func ShowSystemCursor() {
	C.NeruShowSystemCursor()
}

// RehideSystemCursor shows then hides, keeping the CGDisplayHideCursor count at
// 1. Recovers after Mission Control, Expose, or a space switch shows the cursor.
func RehideSystemCursor() {
	C.NeruRehideSystemCursor()
}
