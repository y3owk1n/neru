//go:build integration && linux && cgo

package linux

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// xpropTimeout bounds the xprop probe so a wedged X server fails fast.
const xpropTimeout = 5 * time.Second

// TestX11FocusedApplicationPID_AWindowManagerIsNeverMistakenForNoWindowManager
// needs a live X server. Openbox in CI's X11 leg sets _NET_ACTIVE_WINDOW only
// once a window takes focus. See #1495.
func TestX11FocusedApplicationPID_AWindowManagerIsNeverMistakenForNoWindowManager(
	t *testing.T,
) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("no X11 display; this asserts a rule about a live root window")
	}

	if !rootHasLiveWindowManager(t) {
		t.Skip("no live EWMH window manager owns this display; nothing to mistake it for")
	}

	_, err := x11FocusedApplicationPID()

	switch {
	case err == nil:
		// A window is focused and exposes its PID, the ordinary path.
	case derrors.IsNotSupported(err):
		// Nothing focused, or the window has no pid. Callers degrade.
	case strings.Contains(err.Error(), wmPIDProperty):
		// The pid property failed to read. Out of scope here.
	default:
		t.Fatalf(
			"a display whose _NET_SUPPORTING_WM_CHECK handshake completes answered %v "+
				"(code %q); under a live window manager the active-window query must not fail",
			err, derrors.GetCode(err),
		)
	}
}

// supportingWMCheck is the property whose self-reference proves a window
// manager is running now.
const supportingWMCheck = "_NET_SUPPORTING_WM_CHECK"

// rootHasLiveWindowManager does the EWMH handshake through xprop, independent
// of the code under test. _NET_SUPPORTED outlives a dead window manager. The
// check window dies with its connection.
func rootHasLiveWindowManager(t *testing.T) bool {
	t.Helper()

	xprop, err := exec.LookPath("xprop")
	if err != nil {
		t.Skip("xprop is not installed; cannot establish the session independently")
	}

	child := windowIDIn(xpropOutput(t, xprop, "-root", supportingWMCheck))
	if child == "" {
		return false
	}

	return windowIDIn(xpropOutput(t, xprop, "-id", child, supportingWMCheck)) == child
}

// xpropOutput runs xprop with args and returns its output, empty when it fails.
func xpropOutput(t *testing.T, xprop string, args ...string) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), xpropTimeout)
	defer cancel()

	out, err := exec.CommandContext(ctx, xprop, args...).CombinedOutput()
	if err != nil {
		return ""
	}

	return string(out)
}

// windowIDIn extracts the "window id # 0x..." xprop prints for a WINDOW
// property, or empty for anything else, including "not found".
func windowIDIn(out string) string {
	_, rest, found := strings.Cut(out, "window id # ")
	if !found {
		return ""
	}

	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return ""
	}

	return fields[0]
}
