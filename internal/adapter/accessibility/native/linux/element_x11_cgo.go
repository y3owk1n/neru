//go:build linux && cgo

package linux

/*
#cgo linux pkg-config: x11 xtst
#include <stdlib.h>
#include "../../../platform/linux/x11_accessibility.h"
#include "../../../platform/linux/x11_system.h"
*/
import "C"

import (
	"os"
	"unsafe"

	_ "github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
)

// linuxFocusedApplicationIdentity returns the WM_CLASS and pid of the focused
// X11 window, or ("", 0) when unknown. It goes through the system bridge
// (x11_system.h, #1499). Every failure collapses to ("", 0) since callers
// re-sample on the next focus event.
func linuxFocusedApplicationIdentity() (string, int) {
	if os.Getenv("DISPLAY") == "" {
		return "", 0
	}

	display := C.neru_ax_open_display()
	if display == nil {
		return "", 0
	}
	defer C.neru_ax_close_display(display)

	var window C.Window
	if C.neru_x11_get_active_window(display, &window) != C.int(C.NERU_X11_ACTIVE_WINDOW_OK) {
		return "", 0
	}

	className := C.neru_x11_get_window_class(display, window)

	bundleID := ""
	if className != nil {
		bundleID = C.GoString(className)
		C.free(unsafe.Pointer(className))
	}

	// Pid failures collapse too. system_x11_window_pid.go tells them apart.
	var pid C.ulong
	if C.neru_x11_get_window_pid(display, window, &pid) != C.int(C.NERU_X11_WINDOW_PID_OK) {
		pid = 0
	}

	return bundleID, int(pid)
}
