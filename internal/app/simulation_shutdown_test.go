package app_test

// Shutdown journey. Teardown order decides whether a late key draws on a
// freed overlay.

import (
	"testing"
)

// Regression for #1515 (a late key drew on a freed overlay window on macOS).
// The assertions run in a t.Cleanup registered before the harness's, so LIFO
// runs them after the app stops.
func TestSimulation_ShutdownDrainsEventTap(t *testing.T) {
	var (
		sim                 *simHarness
		drained             bool
		overlayAliveAtDrain bool
	)

	t.Cleanup(func() {
		if !drained {
			t.Error("shutdown never tore the event tap down, so nothing was drained")

			return
		}

		if !overlayAliveAtDrain {
			t.Error(
				"a key drained by the event tap's teardown was delivered after the overlay " +
					"had been destroyed",
			)
		}

		if !sim.overlay.isDestroyed() {
			t.Error("shutdown left the overlay unreleased")
		}
	})

	sim = newSimHarness(t, simConfig(), nil)

	// Deliver the key from a goroutine the drain joins, like the real
	// dispatcher. Delivered inline, there's no second goroutine for -race to
	// check.
	sim.tap.drain = func() {
		dispatched := make(chan struct{})

		go func() {
			defer close(dispatched)

			drained = true
			overlayAliveAtDrain = !sim.overlay.isDestroyed()

			sim.press(gridHotkey)
		}()

		<-dispatched
	}
}
