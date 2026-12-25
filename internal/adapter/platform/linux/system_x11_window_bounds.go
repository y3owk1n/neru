//go:build linux

package linux

import "github.com/y3owk1n/neru/v2/internal/derrors"

// x11ShouldReadWindowGeometry reports whether to go on and read the active
// window's geometry, and the error to return if not. An unfocused desktop is
// found=false with nil error (ports.SystemPort.FocusedWindowBounds). Anything
// else is an error (#1495, #1512).
func x11ShouldReadWindowGeometry(result x11ActiveWindowResult) (bool, error) {
	if result == x11ActiveWindowNone {
		return false, nil
	}

	err := x11ActiveWindowQueryError(result)
	if err != nil {
		return false, err
	}

	return true, nil
}

// x11WindowGeometryError is the error when the active window was found but the
// X server wouldn't describe it.
func x11WindowGeometryError() error {
	return derrors.New(
		derrors.CodeActionFailed,
		"failed to read the geometry of the active X11 window. XGetWindowAttributes "+
			"or XTranslateCoordinates did not answer, or the window closed mid-query",
	)
}
