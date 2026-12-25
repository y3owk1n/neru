package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

func TestSimulation_ConfigSetInvalidInput(t *testing.T) {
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

func TestSimulation_HealthDeclaredMode(t *testing.T) {
	sim := newSimHarness(t, simConfigDeclaringAMode(), nil)

	sim.pressHotkey(customModeHotkey)
	sim.waitMode(domain.ModeCustom)

	resp := sim.app.HandleCommand(context.Background(), ipc.Command{Action: domain.CommandHealth})

	data, _ := resp.Data.(map[string]any)
	if data["mode"] != customModeName {
		t.Errorf("health mode = %v, want %q as status reports it", data["mode"], customModeName)
	}
}

func TestSimulation_HealthRefusedHotkey(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	if got := sim.hotkeysHealth(); got != "ok (5 registered)" {
		t.Fatalf("hotkeys = %q with every chord taken, want ok (5 registered)", got)
	}

	sim.app.HandleCommand(context.Background(), ipc.Command{Action: domain.CommandStop})

	if got := sim.hotkeysHealth(); got != "ok (off while neru is stopped)" {
		t.Errorf("hotkeys = %q while stopped, want it healthy", got)
	}

	sim.hotkeys.mu.Lock()
	sim.hotkeys.refused = keyvocab.CanonicalHotkeyForPlatform(gridHotkey)
	sim.hotkeys.mu.Unlock()

	sim.app.HandleCommand(context.Background(), ipc.Command{Action: domain.CommandStart})

	if got := sim.hotkeysHealth(); !strings.HasPrefix(got, "4 of 5 registered") {
		t.Errorf("hotkeys = %q with one chord refused, want 4 of 5 registered", got)
	}

	sim.hotkeys.mu.Lock()
	sim.hotkeys.listenerDown = true
	sim.hotkeys.mu.Unlock()

	if got := sim.hotkeysHealth(); strings.HasPrefix(got, "ok") {
		t.Errorf("hotkeys = %q with no listener running, want it unhealthy", got)
	}
}
