//go:build integration && linux && cgo

package linux

import (
	"os"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

// x11HotkeyHold is how long the test holds the activating hotkey after the tap
// starts, past the one second before the tap logs that it's still waiting.
const x11HotkeyHold = 1500 * time.Millisecond

// x11GrabSettle is how long the tap gets to take the keyboard once the hotkey
// comes up.
const x11GrabSettle = 200 * time.Millisecond

// x11KeysWait bounds how long the test waits for the tap to dispatch a key.
const x11KeysWait = 2 * time.Second

func TestEventTap_X11GrabAfterRelease(t *testing.T) {
	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}

	if os.Getenv("DISPLAY") == "" || platform.DetectLinuxBackend().IsWayland() {
		t.Skip("skipping: no X11 session; this drives the X11 keyboard grab")
	}

	release, blocked, err := holdX11GrabbedKey("AC05")
	if err != nil {
		t.Fatalf("holding the hotkey under another client's grab: %v", err)
	}

	if !blocked {
		release()
		t.Fatal(
			"holding a grabbed key did not block a keyboard grab, so this test would prove nothing",
		)
	}

	keys := make(chan string, 64)
	eventTap := NewEventTap(func(key string) { keys <- key }, nil)

	eventTap.Enable()
	defer eventTap.Destroy()

	time.Sleep(x11HotkeyHold)
	release()
	time.Sleep(x11GrabSettle)

	err = pressX11Keys(x11KeyQ)
	if err != nil {
		t.Fatalf("typing into the mode: %v", err)
	}

	select {
	case <-keys:
	case <-time.After(x11KeysWait):
		t.Fatal(
			"the tap dispatched no key after the hotkey came up, so the mode's keys reached the focused window",
		)
	}
}

// TestEventTap_X11StickyFirstTap checks the first modifier tap in a mode
// entered with nothing held is a sticky toggle, also after a mode switch.
func TestEventTap_X11StickyFirstTap(t *testing.T) {
	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}

	if os.Getenv("DISPLAY") == "" || platform.DetectLinuxBackend().IsWayland() {
		t.Skip("skipping: no X11 session; this drives the X11 keyboard grab")
	}

	tests := []struct {
		name string
		// switched sets the sticky toggle again with the tap live, as a mode
		// switch does.
		switched bool
	}{
		{name: "mode entry"},
		{name: "mode switch", switched: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			keys := make(chan string, 64)
			eventTap := NewEventTap(func(key string) { keys <- key }, nil)
			eventTap.SetStickyModifierToggle(true)

			eventTap.Enable()
			defer eventTap.Destroy()

			// Armed at grab start, with nothing held. A switch must come after.
			armDeadline := time.Now().Add(x11KeysWait)
			for !eventTap.stickyDetectionArmed() {
				if time.Now().After(armDeadline) {
					t.Fatal("the tap did not take the keyboard")
				}

				time.Sleep(10 * time.Millisecond)
			}

			if test.switched {
				eventTap.SetStickyModifierToggle(true)
			}

			err := pressX11Keys("LFSH")
			if err != nil {
				t.Fatalf("tapping Shift in the mode: %v", err)
			}

			want := keyvocab.ModifierToggleEvent(evdevModifierShift, true)
			deadline := time.After(x11KeysWait)

			for {
				select {
				case key := <-keys:
					if key == want {
						return
					}
				case <-deadline:
					t.Fatal("the first Shift tap in the mode was not a sticky toggle")
				}
			}
		})
	}
}

// x11NoKeyWait is how long the test waits to be sure the tap dispatched nothing.
// x11YieldedKeys is how many keys it types with the tap aside.
const (
	x11NoKeyWait   = 300 * time.Millisecond
	x11YieldedKeys = 40
)

// TestEventTap_X11YieldKeyboard checks a key Neru types during a mode gets to
// the app. X11 can't tag a key as Neru's, so under the grab it came back to
// the tap and vim mode's typing looped.
func TestEventTap_X11YieldKeyboard(t *testing.T) {
	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}

	if os.Getenv("DISPLAY") == "" || platform.DetectLinuxBackend().IsWayland() {
		t.Skip("skipping: no X11 session; this drives the X11 keyboard grab")
	}

	window, err := openX11FocusedWindow()
	if err != nil {
		t.Fatalf("opening a focused window: %v", err)
	}
	defer window.close()

	keys := make(chan string, 64)
	eventTap := NewEventTap(func(key string) { keys <- key }, nil)

	eventTap.Enable()
	defer eventTap.Destroy()

	time.Sleep(x11GrabSettle)

	err = pressX11Keys(x11KeyQ)
	if err != nil {
		t.Fatalf("typing into the mode: %v", err)
	}

	select {
	case <-keys:
	case <-time.After(x11KeysWait):
		t.Fatal("the tap dispatched no key, so it never held the keyboard")
	}

	// The release follows as a key up.
	time.Sleep(x11NoKeyWait)

	for len(keys) > 0 {
		<-keys
	}

	window.keyPresses()

	// Back to back, as vim mode types a word, so a key can arrive while the tap
	// regrabs after the previous one.
	for range x11YieldedKeys {
		err = eventTap.YieldKeyboard(func() error { return pressX11Keys(x11KeyQ) })
		if err != nil {
			t.Fatalf("typing a key with the tap stepped aside: %v", err)
		}
	}

	if got := window.keyPresses(); got != x11YieldedKeys {
		t.Fatalf("the focused window received %d key presses, want the %d Neru typed",
			got, x11YieldedKeys)
	}

	select {
	case key := <-keys:
		t.Fatalf("the tap dispatched %q, the key Neru typed into the window", key)
	case <-time.After(x11NoKeyWait):
	}

	err = pressX11Keys(x11KeyQ)
	if err != nil {
		t.Fatalf("typing into the mode after the yield: %v", err)
	}

	select {
	case <-keys:
	case <-time.After(x11KeysWait):
		t.Fatal("the tap dispatched no key after the yield, so it never took the keyboard back")
	}

	if got := window.keyPresses(); got != 0 {
		t.Fatalf("the focused window received %d key presses after the yield, want none", got)
	}
}

// x11YieldWait bounds how long a yield may wait for the tap to respond.
const x11YieldWait = time.Second

func TestEventTap_X11YieldWhileHeld(t *testing.T) {
	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}

	if os.Getenv("DISPLAY") == "" || platform.DetectLinuxBackend().IsWayland() {
		t.Skip("skipping: no X11 session; this drives the X11 keyboard grab")
	}

	keys := make(chan string, 64)
	eventTap := NewEventTap(func(key string) { keys <- key }, nil)

	eventTap.Enable()
	defer eventTap.Destroy()

	time.Sleep(x11GrabSettle)

	// The first key's app grabs the keyboard, so the tap can't take it back.
	var release func()

	err := eventTap.YieldKeyboard(func() error {
		var holdErr error

		release, holdErr = holdX11Keyboard()

		return holdErr
	})
	if err != nil {
		t.Fatalf("taking the keyboard while the tap stepped aside: %v", err)
	}

	defer func() {
		if release != nil {
			release()
		}
	}()

	answered := make(chan error, 1)

	go func() { answered <- eventTap.YieldKeyboard(func() error { return nil }) }()

	select {
	case err = <-answered:
		if err != nil {
			t.Fatalf("the second yield failed: %v", err)
		}
	case <-time.After(x11YieldWait):
		t.Fatal("the second yield waited for the tap to take back a keyboard another client holds")
	}

	release()
	release = nil

	time.Sleep(x11GrabSettle)

	err = pressX11Keys(x11KeyQ)
	if err != nil {
		t.Fatalf("typing into the mode once the keyboard was free: %v", err)
	}

	select {
	case <-keys:
	case <-time.After(x11KeysWait):
		t.Fatal("the tap dispatched no key once the other client let go of the keyboard")
	}
}
