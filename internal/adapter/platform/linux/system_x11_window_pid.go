//go:build linux

package linux

import (
	"errors"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// x11WindowPIDResult is the outcome of reading _NET_WM_PID off the focused
// window. It mirrors NeruX11WindowPIDResult in x11_system.h, mapped by name in
// x11WindowPIDQuery, split like x11ActiveWindowResult.
type x11WindowPIDResult int

const (
	// x11WindowPIDFound means the property held a pid.
	x11WindowPIDFound x11WindowPIDResult = iota
	// x11WindowPIDAbsent means the window sets no _NET_WM_PID. EWMH doesn't
	// require it, and older toolkits and remote clients omit it.
	x11WindowPIDAbsent
	// x11WindowPIDWindowGone means the window closed after _NET_ACTIVE_WINDOW
	// was read.
	x11WindowPIDWindowGone
	// x11WindowPIDQueryFailed means XGetWindowProperty itself failed.
	x11WindowPIDQueryFailed
	// x11WindowPIDMalformed means the property isn't a 32 bit CARDINAL.
	x11WindowPIDMalformed
)

// errNoWindowPID is wrapped when the focused window has no pid. Separate from
// errNoFocusedWindow so doctor gives the right advice.
var errNoWindowPID = errors.New("the focused window publishes no pid")

// x11WindowPIDError returns the error for result, or nil when a pid was read.
// No pid is CodeNotSupported. Failures are CodeActionFailed, each with its
// own message.
func x11WindowPIDError(result x11WindowPIDResult) error {
	switch result {
	case x11WindowPIDFound:
		return nil

	case x11WindowPIDAbsent:
		return derrors.Wrap(
			errNoWindowPID,
			derrors.CodeNotSupported,
			"the focused X11 window advertises no _NET_WM_PID, which is a "+
				"convention EWMH does not require, and a remote client has no pid "+
				"this machine could use",
		)

	case x11WindowPIDWindowGone:
		return derrors.New(
			derrors.CodeActionFailed,
			"reading _NET_WM_PID drew an X11 protocol error because the window "+
				"_NET_ACTIVE_WINDOW named has closed since it was read",
		)

	case x11WindowPIDQueryFailed:
		return derrors.New(
			derrors.CodeActionFailed,
			"XGetWindowProperty failed reading _NET_WM_PID from the active X11 window",
		)

	case x11WindowPIDMalformed:
		return derrors.New(
			derrors.CodeActionFailed,
			"_NET_WM_PID on the active X11 window is malformed ("+
				"EWMH specifies a single 32-bit CARDINAL value)",
		)

	default:
		return derrors.Newf(
			derrors.CodeActionFailed,
			"unknown _NET_WM_PID query result %d on X11",
			int(result),
		)
	}
}
