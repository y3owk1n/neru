package app_test

import (
	"context"
	"testing"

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
