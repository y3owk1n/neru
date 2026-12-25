package app_test

import (
	"context"
	"image"
	"slices"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// refreshHintsKey binds refresh_hints inside hints mode.
const refreshHintsKey = "Ctrl+R"

// refreshHintsConfig binds hintsHotkey to activation and refreshHintsKey to
// refresh_hints.
func refreshHintsConfig(activation string) *config.Config {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{activation}
	cfg.Hints.Hotkeys[refreshHintsKey] = config.StringOrStringArray{"action refresh_hints"}

	return cfg
}

// runRefreshHints sends refresh_hints the way `neru action refresh_hints` does.
func runRefreshHints(sim *simHarness) ipc.Response {
	return sim.app.HandleCommand(context.Background(), ipc.Command{
		Action: domain.CommandAction,
		Args:   []string{"refresh_hints"},
	})
}

func TestSimulation_RefreshHintsNewElements(t *testing.T) {
	save := simElement(t, "save", image.Rect(100, 100, 220, 140), "Save")
	sim := newSimHarness(t, refreshHintsConfig("hints --role button"),
		[]*element.Element{save})

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("one label drawn", func() bool { return len(sim.overlay.lastHintLabels()) == 1 })

	sim.ax.setElements([]*element.Element{
		save,
		simElement(t, "cancel", image.Rect(300, 100, 420, 140), "Cancel"),
	})

	sim.press(refreshHintsKey)
	sim.waitFor("the new element labeled", func() bool {
		return len(sim.overlay.lastHintLabels()) == 2
	})

	if mode := sim.app.CurrentMode(); mode != domain.ModeHints {
		t.Fatalf("refresh left hints for %v", mode)
	}

	filters := sim.ax.scanFilters()
	filtered, refreshed := filters[0].Roles, filters[len(filters)-1].Roles

	if !slices.Equal(refreshed, filtered) {
		t.Fatalf("refresh scanned roles %v, want the session's %v", refreshed, filtered)
	}

	// Without the flag the scan gets the configured roles, which lets the check
	// above tell a kept filter from a dropped one.
	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	resp := sim.app.HandleCommand(context.Background(), ipc.Command{Action: domain.ModeNameHints})
	if !resp.Success {
		t.Fatalf("plain hints activation failed: %s (%s)", resp.Message, resp.Code)
	}

	sim.waitMode(domain.ModeHints)

	filters = sim.ax.scanFilters()
	if unfiltered := filters[len(filters)-1].Roles; slices.Equal(unfiltered, filtered) {
		t.Fatalf(
			"the default scan used the filtered roles %v, so the test cannot tell them apart",
			filtered,
		)
	}
}

func TestSimulation_RefreshHintsStrategy(t *testing.T) {
	sim := newSimHarness(t, refreshHintsConfig("hints --strategy contour,axtree"), nil)
	sim.desktop.focusWindow(image.Rect(100, 100, 900, 700))

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("contour captured on entry", func() bool {
		return len(sim.vision.onScreenAtCaptures()) == 1
	})

	sim.press(refreshHintsKey)
	sim.waitFor("contour captured again on refresh", func() bool {
		return len(sim.vision.onScreenAtCaptures()) == 2
	})

	if mode := sim.app.CurrentMode(); mode != domain.ModeHints {
		t.Fatalf("refresh left hints for %v", mode)
	}
}

func TestSimulation_RefreshHintsErrors(t *testing.T) {
	save := simElement(t, "save", image.Rect(100, 100, 220, 140), "Save")
	sim := newSimHarness(t, refreshHintsConfig("hints"), []*element.Element{save})

	if resp := runRefreshHints(sim); resp.Success {
		t.Fatalf("refresh_hints outside hints mode succeeded: %s", resp.Message)
	}

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	sim.ax.setElements(nil)

	if resp := runRefreshHints(sim); resp.Success {
		t.Fatalf("refresh_hints that found nothing succeeded: %s", resp.Message)
	}

	sim.waitMode(domain.ModeIdle)
}

// TestSimulation_HintsNothingToLabel is the regression test
// for #1982.
func TestSimulation_HintsNothingToLabel(t *testing.T) {
	second := image.Rect(1920, 0, 3840, 1080)

	tests := []struct {
		name     string
		elements []*element.Element
	}{
		{name: "nothing clickable"},
		{
			name: "every element on the other display",
			elements: []*element.Element{
				simElement(t, "save", image.Rect(2000, 100, 2120, 140), "Save"),
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sim := newSimHarnessWithDisplays(t, simConfig(), test.elements, []simDisplay{
				{name: mainDisplayName, bounds: simScreen},
				{name: secondDisplayName, bounds: second},
			})

			resp := sim.app.HandleCommand(
				context.Background(),
				ipc.Command{Action: domain.ModeNameHints},
			)
			if resp.Success || resp.Code != ipc.CodeActionFailed ||
				resp.Message != "no hints found on this screen" {
				t.Fatalf("hints = %+v, want ERR_ACTION_FAILED saying no hints were found", resp)
			}

			if mode := sim.app.CurrentMode(); mode != domain.ModeIdle {
				t.Fatalf("a refused activation left the mode at %v", mode)
			}
		})
	}
}
