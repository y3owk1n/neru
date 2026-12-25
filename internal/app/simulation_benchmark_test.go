package app_test

// Per-keystroke cost of the modes whose overlay narrows as the user types.
// Slower key handling is a regression (AGENTS.md, ADR 0003). These drive the
// real app through the simulation harness, so a keystroke costs what it does
// in production minus the native draw.
//
// One iteration is one keystroke. A reset keystroke (backspace, which runs on a
// goroutine as a mode hotkey) stays outside the timer.
//
// The hints benchmark covers key lookup with per-app hotkey overrides, which
// reads a keymap settled on focus change (ADR 0005). None of these gate CI.
// The call counts the journeys assert are the guarantee.

import (
	"context"
	"image"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
)

// backspaceKey is the key bound to `action backspace` in the default mode
// hotkeys. It clears grid narrowing without leaving the mode.
const backspaceKey = "Backspace"

// benchSettleTimeout bounds the untimed wait for a backspace to land.
const benchSettleTimeout = 2 * time.Second

// benchQuietWindow is how long a count must stay unchanged before
// countBackOutUpdates reads it as final.
const benchQuietWindow = 100 * time.Millisecond

// benchHintElements is the hint set size for the hints benchmark. It exceeds
// the hint alphabet, so labels mix one and two characters.
const benchHintElements = 12

// unmatchedHintKey is a letter outside the default hint alphabet, so it is a
// prefix of no label on screen.
const unmatchedHintKey = "z"

// BenchmarkGridNarrowingKeystroke measures one narrowing keystroke in grid
// mode, from the event tap to the overlay's new prefix.
func BenchmarkGridNarrowingKeystroke(b *testing.B) {
	sim := newSimHarness(b, simConfig(), nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

	key := firstGridLabelKey(sim)
	drawsBefore := sim.overlay.gridDrawCount()

	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		sim.press(key)

		b.StopTimer()
		clearGridNarrowing(sim)
		b.StartTimer()
	}

	b.StopTimer()

	if mode := sim.app.CurrentMode(); mode != domain.ModeGrid {
		b.Fatalf("benchmark left grid mode for %s; the numbers are not grid's",
			domain.ModeString(mode))
	}

	// Narrowing must never redraw the grid, or this measured the wrong path.
	if drawn := sim.overlay.gridDrawCount() - drawsBefore; drawn != 0 {
		b.Fatalf("grid redrawn %d times while narrowing; the keystrokes took the draw path",
			drawn)
	}
}

// BenchmarkGridSelectionKeystroke measures the keystroke that completes a
// cell's label and opens its subgrid. Linux backends paint that into one
// surface (#1492), counted in surface-updates/op.
func BenchmarkGridSelectionKeystroke(b *testing.B) {
	sim := newSimHarness(b, simConfig(), nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

	stopCursorFollowing(sim)

	cells := sim.overlay.lastGrid().Cells()
	if len(cells) == 0 {
		b.Fatal("grid drawn with zero cells")
	}

	label := []rune(cells[0].Coordinate())
	if len(label) < 2 {
		b.Fatalf("grid label %q is one character; it has no keystroke before the selection",
			string(label))
	}

	// Type the prefix once. Backing out of the subgrid returns here, so every
	// iteration starts from it.
	sim.typeLabel(string(label[:len(label)-1]))

	selectionKey := strings.ToLower(string(label[len(label)-1]))
	resetUpdates := countBackOutUpdates(sim, selectionKey)
	subgridsBefore := sim.overlay.subgridCount()

	// Count per iteration, since backing out of the subgrid fires the update
	// callback too. Both reads are outside the timer.
	surfaceUpdates := 0

	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		b.StopTimer()

		updatesBefore := sim.overlay.gridSurfaceUpdates()

		b.StartTimer()

		sim.press(selectionKey)

		b.StopTimer()

		surfaceUpdates += sim.overlay.gridSurfaceUpdates() - updatesBefore

		backOutOfSubgrid(sim, resetUpdates)
		b.StartTimer()
	}

	b.StopTimer()

	if mode := sim.app.CurrentMode(); mode != domain.ModeGrid {
		b.Fatalf("benchmark left grid mode for %s; the numbers are not grid's",
			domain.ModeString(mode))
	}

	// Every timed keystroke must have opened a subgrid.
	if opened := sim.overlay.subgridCount() - subgridsBefore; opened != b.N {
		b.Fatalf("%d subgrids opened for %d keystrokes; some keys selected nothing",
			opened, b.N)
	}

	b.ReportMetric(float64(surfaceUpdates)/float64(b.N), "surface-updates/op")
}

// BenchmarkRecursiveGridKeystroke measures one keystroke in recursive grid
// mode, which unlike grid repaints its whole surface on every key.
func BenchmarkRecursiveGridKeystroke(b *testing.B) {
	sim := newSimHarness(b, simConfig(), nil)

	sim.pressHotkey(recursiveGridHotkey)
	sim.waitMode(domain.ModeRecursiveGrid)
	sim.waitFor("recursive grid drawn", func() bool {
		_, ok := sim.overlay.lastRecursiveGridBounds()

		return ok
	})

	full, _ := sim.overlay.lastRecursiveGridBounds()
	drawsBefore := sim.overlay.recursiveGridDrawCount()

	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		sim.press("r")

		b.StopTimer()
		climbBackOut(sim, full)
		b.StartTimer()
	}

	b.StopTimer()

	if mode := sim.app.CurrentMode(); mode != domain.ModeRecursiveGrid {
		b.Fatalf("benchmark left recursive-grid mode for %s; the numbers are not its",
			domain.ModeString(mode))
	}

	// Every timed keystroke must have zoomed, or the grid ran out of depth.
	if drawn := sim.overlay.recursiveGridDrawCount() - drawsBefore; drawn < b.N {
		b.Fatalf("recursive grid redrawn %d times for %d keystrokes; some did not zoom",
			drawn, b.N)
	}
}

// BenchmarkHintsKeystroke measures one hints keystroke with per-app hotkey
// overrides declared (ADR 0005). The key matches no label, so the drawn set
// stays the same.
func BenchmarkHintsKeystroke(b *testing.B) {
	cfg := simConfig()
	cfg.Hints.AppConfigs = []config.AppConfig{
		perAppHotkeyOverride(simFixtureBundleID, unpressedOverrideKey, "action left_click"),
	}

	sim := newSimHarness(b, cfg, manyButtons(b, benchHintElements))

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	if labeled := len(sim.overlay.lastHintLabels()); labeled != benchHintElements {
		b.Fatalf("hints drawn for %d of %d elements; the fixture is not the one being measured",
			labeled, benchHintElements)
	}

	// Activation may query the focused app. Wait for the mode to take keys so
	// that stays outside the timer.
	sim.waitFor("the mode taking keystrokes", sim.tap.IsEnabled)

	drawsBefore := sim.overlay.hintDrawCount()
	movesBefore := sim.cursor.moveCount()
	queriesBefore := sim.ax.focusedAppQueryCount()

	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		sim.press(unmatchedHintKey)
	}

	b.StopTimer()

	if mode := sim.app.CurrentMode(); mode != domain.ModeHints {
		b.Fatalf("benchmark left hints mode for %s; the numbers are not hints'",
			domain.ModeString(mode))
	}

	// A key matching a label would select and move the cursor, a different
	// path.
	if moved := sim.cursor.moveCount() - movesBefore; moved != 0 {
		b.Fatalf("cursor moved %d times; the keystrokes selected hints instead of missing them",
			moved)
	}

	// Each keystroke repaints the full set exactly once.
	if drawn := sim.overlay.hintDrawCount() - drawsBefore; drawn != b.N {
		b.Fatalf("hints redrawn %d times for %d keystrokes; the keystrokes did not all reach "+
			"the surface", drawn, b.N)
	}

	// The keystroke must not ask the OS for the focused app (ADR 0005).
	if asked := sim.ax.focusedAppQueryCount() - queriesBefore; asked != 0 {
		b.Fatalf("%d keystrokes asked which app is focused %d times, want 0; the keymap was "+
			"resolved on the keystroke rather than settled", b.N, asked)
	}
}

// clearGridNarrowing empties the grid input without leaving the mode.
// Backspace runs on a goroutine, so this waits for the redraw.
func clearGridNarrowing(sim *simHarness) {
	feedBackspace(sim)

	settle(sim, "grid input cleared", func() bool {
		prefix, narrowed := sim.overlay.lastMatchPrefix()

		return narrowed && prefix == ""
	})
}

// backOutOfSubgrid closes the subgrid and waits for the redraw and all of its
// surface updates. Late ones would count against the next timed keystroke.
func backOutOfSubgrid(sim *simHarness, updates int) {
	drawn := sim.overlay.gridDrawCount()
	updatesBefore := sim.overlay.gridSurfaceUpdates()

	feedBackspace(sim)

	settle(sim, "the subgrid closed", func() bool {
		return sim.overlay.gridDrawCount() > drawn &&
			sim.overlay.gridSurfaceUpdates()-updatesBefore >= updates
	})
}

// countBackOutUpdates opens the subgrid once, backs out, and returns how many
// surface updates the back-out made. Resets wait for that many.
func countBackOutUpdates(sim *simHarness, selectionKey string) int {
	opened := sim.overlay.subgridCount()

	sim.press(selectionKey)
	settle(sim, "the subgrid opened", func() bool { return sim.overlay.subgridCount() > opened })
	waitQuiet(sim, "grid surface updates after opening the subgrid", sim.overlay.gridSurfaceUpdates)

	drawn := sim.overlay.gridDrawCount()
	updatesBefore := sim.overlay.gridSurfaceUpdates()

	feedBackspace(sim)
	settle(sim, "the subgrid closed", func() bool { return sim.overlay.gridDrawCount() > drawn })
	waitQuiet(sim, "grid surface updates after backing out", sim.overlay.gridSurfaceUpdates)

	return sim.overlay.gridSurfaceUpdates() - updatesBefore
}

// waitQuiet returns once count stops changing for benchQuietWindow, and fails
// the benchmark if it is still changing after benchSettleTimeout.
func waitQuiet(sim *simHarness, desc string, count func() int) {
	deadline := time.Now().Add(benchSettleTimeout)
	for time.Now().Before(deadline) {
		before := count()

		time.Sleep(benchQuietWindow)

		if count() == before {
			return
		}
	}

	sim.t.Fatalf("%s kept changing for %v", desc, benchSettleTimeout)
}

// climbBackOut backtracks the recursive grid to the region it started from.
func climbBackOut(sim *simHarness, full image.Rectangle) {
	feedBackspace(sim)

	settle(sim, "recursive grid backtracked", func() bool {
		bounds, drawn := sim.overlay.lastRecursiveGridBounds()

		return drawn && bounds == full
	})
}

// feedBackspace sends backspace like `action feed --mode`. A pressed key would
// hold its single-flight slot and the next press would be dropped as a repeat.
func feedBackspace(sim *simHarness) {
	resp := sim.app.HandleCommand(context.Background(), ipc.Command{
		Action: domain.CommandAction,
		Args:   []string{"feed", "--mode", backspaceKey},
	})
	if !resp.Success {
		sim.t.Fatalf("feeding backspace failed: %s", resp.Message)
	}
}

// settle spins until cond holds. It is the untimed counterpart of waitFor,
// polling far more tightly because a benchmark runs it once per iteration.
func settle(sim *simHarness, desc string, cond func() bool) {
	deadline := time.Now().Add(benchSettleTimeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}

		runtime.Gosched()
	}

	sim.t.Fatalf("timed out waiting for %s", desc)
}
