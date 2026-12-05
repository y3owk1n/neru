package app_test

import (
	"context"
	"testing"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/ports/mocks"
)

// TestSimulation_TrayFollowsTheCLI pins that the tray updates when the CLI
// changes a state it shows. Each command goes through the IPC entry point the
// CLI uses, and the tray reads the change from the app's state.
func TestSimulation_TrayFollowsTheCLI(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	component := sim.app.GetSystrayComponent()
	component.OnReady()
	t.Cleanup(component.OnExit)

	send := func(action string, args ...string) {
		t.Helper()

		resp := sim.app.HandleCommand(
			context.Background(),
			ipc.Command{Action: action, Args: args},
		)
		if !resp.Success {
			t.Fatalf("%s %v = %s (%s)", action, args, resp.Code, resp.Message)
		}
	}

	scroll := sim.trayItem("Invert Scroll")

	send(domain.CommandToggleScrollInvert)
	sim.waitFor("Invert Scroll checked", scroll.Checked)

	send(domain.CommandToggleScrollInvert)
	sim.waitFor("Invert Scroll unchecked", func() bool { return !scroll.Checked() })

	// The daemon refuses the screen share toggle where nothing can hide the
	// overlay, and the tray hides its item there.
	if config.HidesFromScreenShareHere() {
		share := sim.trayItem("Hide from Screen Share")

		send(domain.CommandToggleScreenShare)
		sim.waitFor("Hide from Screen Share checked", share.Checked)
	}

	modes := sim.trayItem("Activate Modes")
	resume := sim.trayItem("Resume Neru")

	send(domain.CommandStop)
	sim.waitFor("Activate Modes greyed out and Resume shown while stopped", func() bool {
		return modes.Disabled() && !resume.Hidden()
	})

	send(domain.CommandStart)
	sim.waitFor("Activate Modes back and Resume hidden once started", func() bool {
		return !modes.Disabled() && resume.Hidden()
	})

	send(domain.CommandConfigSet, "grid.enabled", "false")
	sim.waitFor("Grid greyed out after config set", func() bool {
		for _, child := range modes.Children() {
			if child.Title() == "Grid: Disabled" {
				return child.Disabled()
			}
		}

		return false
	})
}

// trayItem returns the top-level tray item with the given title.
func (h *simHarness) trayItem(title string) *mocks.MockSystrayMenuItem {
	h.t.Helper()

	item := h.tray.FindItem(title)
	if item == nil {
		h.t.Fatalf("the tray has no %q item", title)
	}

	return item
}
