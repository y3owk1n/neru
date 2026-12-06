package app_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/domain"
)

// TestSimulation_LosingAccessibilityIsAnnouncedAndHotkeysReturnWithIt pins the
// liveness watcher's permission half. Losing Accessibility closes the open
// mode, which macOS stops sending keys to, and shows one notification however
// many checks see it gone. Granting it again registers the hotkeys that
// registration refused while it was gone.
func TestSimulation_LosingAccessibilityIsAnnouncedAndHotkeysReturnWithIt(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)

	sim.accessibility.denied.Store(true)
	sim.app.CheckLiveness()
	sim.app.CheckLiveness()

	sim.waitMode(domain.ModeIdle)

	if got := sim.accessibility.notified(); len(got) != 1 {
		t.Fatalf("notifications = %q after losing the permission, want exactly one", got)
	}

	// A refresh while the permission is gone registers nothing, as the hotkey
	// tap cannot be created.
	sim.app.HandleCommand(context.Background(), ipc.Command{Action: domain.CommandStop})
	sim.app.HandleCommand(context.Background(), ipc.Command{Action: domain.CommandStart})

	if got := sim.hotkeys.registered(); got != 0 {
		t.Fatalf("registered = %d without the permission, want 0", got)
	}

	sim.accessibility.denied.Store(false)
	sim.app.CheckLiveness()

	want := len(simConfig().Hotkeys.Bindings)
	sim.waitFor("every hotkey registered again", func() bool {
		return sim.hotkeys.registered() == want
	})
}

// TestSimulation_AQuickPermissionReturnBringsTheHotkeysBack pins the case a
// permission check every 5 seconds cannot see. The permission goes and comes
// back between two checks, and hotkeys registered in that gap were refused.
// The tap's count of permission returns is what brings them back.
func TestSimulation_AQuickPermissionReturnBringsTheHotkeysBack(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.accessibility.denied.Store(true)
	sim.app.HandleCommand(context.Background(), ipc.Command{Action: domain.CommandStop})
	sim.app.HandleCommand(context.Background(), ipc.Command{Action: domain.CommandStart})
	sim.accessibility.denied.Store(false)
	sim.tap.permissionReturns.Add(1)

	if got := sim.hotkeys.registered(); got != 0 {
		t.Fatalf("registered = %d after the refused refresh, want 0", got)
	}

	sim.app.CheckLiveness()

	want := len(simConfig().Hotkeys.Bindings)
	sim.waitFor("every hotkey registered again", func() bool {
		return sim.hotkeys.registered() == want
	})
}

// TestSimulation_AStoppedHotkeyListenerIsRegisteredAgain covers the watcher's
// hotkey listener check. When the backend's listener stops while hotkeys are
// up, as the Wayland evdev listener does when its devices go away, the watcher
// registers the hotkeys again. With a mode open the watcher waits, so recovery
// never closes the mode.
func TestSimulation_AStoppedHotkeyListenerIsRegisteredAgain(t *testing.T) {
	tests := []struct {
		name         string
		modeOpen     bool
		wantRegister bool
	}{
		{name: "idle", modeOpen: false, wantRegister: true},
		{name: "mode open", modeOpen: true, wantRegister: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sim := newSimHarness(t, simConfig(), nil)

			if test.modeOpen {
				sim.pressHotkey(gridHotkey)
				sim.waitMode(domain.ModeGrid)
			}

			sim.hotkeys.setListenerDown(true)
			before := sim.hotkeys.registrationCount()

			sim.app.CheckLiveness()

			if test.wantRegister {
				sim.waitFor("the hotkeys registered again", func() bool {
					return sim.hotkeys.registrationCount() > before
				})

				return
			}

			sim.neverMode(domain.ModeIdle, 250*time.Millisecond)

			if got := sim.hotkeys.registrationCount() - before; got != 0 {
				t.Errorf("%d registrations with a mode open, want none", got)
			}
		})
	}
}

// TestSimulation_AHotkeyListenerThatStaysDownIsRetriedLessOften pins the
// backoff. A listener that stays stopped, such as one whose last keyboard was
// unplugged, is retried on the first two checks, and the third check skips it.
func TestSimulation_AHotkeyListenerThatStaysDownIsRetriedLessOften(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)
	sim.hotkeys.setListenerDown(true)

	// Each attempt registers every chord on its own goroutine and marks the
	// hotkeys registered after the last one. A check in between would see them
	// unregistered and reset the backoff, so wait for health to report them.
	start := sim.hotkeys.registrationCount()
	chords := sim.hotkeys.registered()
	registeredAgain := fmt.Sprintf("%d registered, but the hotkey listener is not running", chords)

	for attempt := 1; attempt <= 2; attempt++ {
		sim.app.CheckLiveness()

		want := start + attempt*chords
		sim.waitFor("the hotkeys registered again", func() bool {
			return sim.hotkeys.registrationCount() == want && sim.hotkeysHealth() == registeredAgain
		})
	}

	sim.app.CheckLiveness()
	sim.never(250*time.Millisecond, "a registration on the skipped third check", func() bool {
		return sim.hotkeys.registrationCount() > start+2*chords
	})
}
