//go:build linux

package linux

import (
	"errors"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// x11ActiveWindowResult is the outcome of reading _NET_ACTIVE_WINDOW. It
// mirrors NeruX11ActiveWindowResult in x11_system.h, mapped by name in
// x11ActiveWindowQuery (system_x11_cgo.go). The first two are results and the
// last three are failures (#1495).
type x11ActiveWindowResult int

const (
	// x11ActiveWindowFound means the property held a window id.
	x11ActiveWindowFound x11ActiveWindowResult = iota
	// x11ActiveWindowNone means a live EWMH window manager has nothing
	// focused. Some (openbox) only write the property on first focus, so
	// _NET_SUPPORTING_WM_CHECK decides this.
	x11ActiveWindowNone
	// x11ActiveWindowNoWindowManager means no live EWMH window manager runs on
	// the display. An exited one leaves properties behind, so
	// _NET_SUPPORTING_WM_CHECK decides this.
	x11ActiveWindowNoWindowManager
	// x11ActiveWindowQueryFailed means XGetWindowProperty itself failed.
	x11ActiveWindowQueryFailed
	// x11ActiveWindowMalformed means the property isn't a 32 bit WINDOW.
	x11ActiveWindowMalformed
)

// errNoFocusedWindow is wrapped by every "nothing has focus" answer, X11 and
// wlroots (waylandNoFocusedAppError), so doctor can say to focus a window. A
// focused window with no pid uses errNoWindowPID.
var errNoFocusedWindow = errors.New("no window has focus")

// x11ActiveWindowQueryError returns the error for result, or nil when a window
// was found. An unfocused desktop is CodeNotSupported. Failures are
// CodeActionFailed, each with its own message.
func x11ActiveWindowQueryError(result x11ActiveWindowResult) error {
	switch result {
	case x11ActiveWindowFound:
		return nil

	case x11ActiveWindowNone:
		return derrors.Wrap(
			errNoFocusedWindow,
			derrors.CodeNotSupported,
			"_NET_ACTIVE_WINDOW reports no active window on this X11 display",
		)

	case x11ActiveWindowNoWindowManager:
		return derrors.New(
			derrors.CodeActionFailed,
			"the X11 root window's _NET_SUPPORTING_WM_CHECK handshake does not complete. "+
				"No live EWMH-compliant window manager owns this display, so "+
				"_NET_ACTIVE_WINDOW is unanswerable",
		)

	case x11ActiveWindowQueryFailed:
		return derrors.New(
			derrors.CodeActionFailed,
			"XGetWindowProperty failed reading _NET_ACTIVE_WINDOW from the X11 root window",
		)

	case x11ActiveWindowMalformed:
		return derrors.New(
			derrors.CodeActionFailed,
			"_NET_ACTIVE_WINDOW on the X11 root window is malformed ("+
				"EWMH specifies a single 32-bit WINDOW value)",
		)

	default:
		return derrors.Newf(
			derrors.CodeActionFailed,
			"unknown _NET_ACTIVE_WINDOW query result %d on X11",
			int(result),
		)
	}
}
