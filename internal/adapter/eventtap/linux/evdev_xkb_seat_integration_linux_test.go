//go:build integration && linux && cgo

package linux

import (
	"os"
	"testing"
	"time"
)

// TestWaylandEvdevCapture_PollKeymap only does work on a seat with no keyboard
// at start (a headless session). Asking such a seat for a keyboard is a
// protocol error that drops the connection.
func TestWaylandEvdevCapture_PollKeymap(t *testing.T) {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("needs a Wayland session")
	}

	capture := &waylandEvdevCapture{}
	capture.refreshXkbState()

	if capture.xkbState == nil {
		t.Fatal("the keymap reader did not come up on this seat")
	}

	t.Cleanup(capture.destroyTestXkb)

	keyboard := addTestSeatKeyboard()
	if keyboard == nil {
		t.Skip("the compositor offers no virtual keyboard")
	}

	t.Cleanup(keyboard.remove)

	// liveKeyName has no fallback, so any name means the compositor keymap is in use.
	deadline := time.Now().Add(5 * time.Second)
	for capture.liveKeyName(evdevKeyQ) == "" {
		if time.Now().After(deadline) {
			t.Fatal("keys never resolved through a keymap after the seat gained a keyboard")
		}

		capture.pollKeymap()
		time.Sleep(50 * time.Millisecond)
	}
}
