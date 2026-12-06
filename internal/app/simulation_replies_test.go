package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/keyvocab"
)

// TestSimulation_ConfigSetRefusesABadKeyOrValueAsInvalidInput pins that a
// mistyped key or a value that cannot be read is the caller's to fix on both
// paths of config set. It answers ERR_INVALID_INPUT whether or not the change
// is applied at once.
func TestSimulation_ConfigSetRefusesABadKeyOrValueAsInvalidInput(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	for _, args := range [][]string{
		{"hints.no_such_option", "1"},
		{"hints.no_such_option", "1", "--no-reload"},
		{"grid.enabled", "sometimes"},
		{"grid.enabled", "sometimes", "--no-reload"},
	} {
		resp := sim.app.HandleCommand(
			context.Background(),
			ipc.Command{Action: domain.CommandConfigSet, Args: args},
		)
		if resp.Success || resp.Code != ipc.CodeInvalidInput {
			t.Errorf(
				"config-set %v = %s (%s), want %s",
				args,
				resp.Code,
				resp.Message,
				ipc.CodeInvalidInput,
			)
		}
	}
}

// TestSimulation_HealthNamesTheDeclaredMode pins that health reports the mode
// under the name status gives it, the declared name in a declared mode.
func TestSimulation_HealthNamesTheDeclaredMode(t *testing.T) {
	sim := newSimHarness(t, simConfigDeclaringAMode(), nil)

	sim.pressHotkey(customModeHotkey)
	sim.waitMode(domain.ModeCustom)

	resp := sim.app.HandleCommand(context.Background(), ipc.Command{Action: domain.CommandHealth})

	data, _ := resp.Data.(map[string]any)
	if data["mode"] != customModeName {
		t.Errorf("health mode = %v, want %q as status reports it", data["mode"], customModeName)
	}
}

// TestSimulation_HealthReportsAHotkeyThePlatformRefused pins that health
// counts what registration took, not what the config asked for, that a
// backend with no listener running is a failure however many it took, and
// that hotkeys off on purpose while Neru is stopped are not a failure.
func TestSimulation_HealthReportsAHotkeyThePlatformRefused(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	hotkeysRow := func() string {
		resp := sim.app.HandleCommand(
			context.Background(),
			ipc.Command{Action: domain.CommandHealth},
		)
		data, _ := resp.Data.(map[string]any)
		components, _ := data["components"].(map[string]string)

		return components["hotkeys"]
	}

	if got := hotkeysRow(); got != "ok (5 registered)" {
		t.Fatalf("hotkeys = %q with every chord taken, want ok (5 registered)", got)
	}

	sim.app.HandleCommand(context.Background(), ipc.Command{Action: domain.CommandStop})

	if got := hotkeysRow(); got != "ok (off while neru is stopped)" {
		t.Errorf("hotkeys = %q while stopped, want it healthy", got)
	}

	sim.hotkeys.mu.Lock()
	sim.hotkeys.refused = keyvocab.CanonicalHotkeyForPlatform(gridHotkey)
	sim.hotkeys.mu.Unlock()

	sim.app.HandleCommand(context.Background(), ipc.Command{Action: domain.CommandStart})

	if got := hotkeysRow(); !strings.HasPrefix(got, "4 of 5 registered") {
		t.Errorf("hotkeys = %q with one chord refused, want 4 of 5 registered", got)
	}

	sim.hotkeys.mu.Lock()
	sim.hotkeys.listenerDown = true
	sim.hotkeys.mu.Unlock()

	if got := hotkeysRow(); strings.HasPrefix(got, "ok") {
		t.Errorf("hotkeys = %q with no listener running, want it unhealthy", got)
	}
}
