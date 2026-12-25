package app_test

// User journey tests. Each drives the real app with key strings, the input
// the native event tap delivers, and checks what was drawn, where the cursor
// went, and what was clicked or scrolled. See simulation_harness_test.go.

import (
	"context"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/app/heldmotion"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

const (
	hintsHotkey  = "Primary+Shift+Space"
	gridHotkey   = "Primary+Shift+G"
	scrollHotkey = "Primary+Shift+S"
)

// Steps more than one journey binds.
const (
	stepScroll            = "scroll"
	stepGrid              = "grid"
	stepHintsRepeatClicks = "hints left_click --repeat"
)

// Fixture apps a journey switches between. The desktop starts focused on the
// first.
const (
	simFixtureAppName   = "Sim Fixture"
	simOtherAppBundleID = "com.example.otherapp"
	simOtherAppName     = "Other App"
)

// threeButtons is a fixture of three well-separated clickable elements.
func threeButtons(t *testing.T) []*element.Element {
	t.Helper()

	return []*element.Element{
		simElement(t, "save", image.Rect(100, 100, 220, 140), "Save"),
		simElement(t, "cancel", image.Rect(300, 100, 420, 140), "Cancel"),
		simElement(t, "search", image.Rect(100, 300, 500, 340), "Search"),
	}
}

func TestSimulation_HintsJourney_Select(t *testing.T) {
	elements := threeButtons(t)
	sim := newSimHarness(t, simConfig(), elements)

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	labels := sim.overlay.lastHintLabels()
	if len(labels) != len(elements) {
		t.Fatalf("expected %d hint labels, got %d (%v)", len(elements), len(labels), labels)
	}

	seen := map[string]bool{}
	for _, l := range labels {
		if l == "" || seen[l] {
			t.Fatalf("hint labels must be unique and non-empty, got %v", labels)
		}

		seen[l] = true
	}

	drawsBefore := sim.overlay.hintDrawCount()
	movesBefore := sim.cursor.moveCount()

	sim.typeLabel(labels[0])

	sim.waitFor("cursor moved to a hinted element", func() bool {
		return sim.cursor.moveCount() > movesBefore
	})

	target := sim.cursor.position()

	centers := make([]image.Point, len(elements))
	found := false

	for i, e := range elements {
		centers[i] = e.Center()
		if target == e.Center() {
			found = true
		}
	}

	if !found {
		t.Fatalf("cursor landed at %v, expected one of the element centers %v", target, centers)
	}

	// No pending action means no click.
	if clicks := sim.ax.recordedClicks(); len(clicks) != 0 {
		t.Fatalf("expected no clicks for actionless hint selection, got %v", clicks)
	}

	// Hints reopen for the next selection.
	sim.waitFor("hints re-drawn after selection", func() bool {
		return sim.overlay.hintDrawCount() > drawsBefore
	})
}

func TestSimulation_HintsJourney_Click(t *testing.T) {
	bindings := map[string]struct {
		binding string
		want    action.Type
	}{
		"positional action":      {"hints left_click", action.TypeLeftClick},
		"positional right click": {"hints right_click", action.TypeRightClick},
		"long flag":              {"hints --action=left_click", action.TypeLeftClick},
		"short flag":             {"hints -a left_click", action.TypeLeftClick},
	}

	for name, testCase := range bindings {
		t.Run(name, func(t *testing.T) {
			cfg := simConfig()
			cfg.Hotkeys.Bindings[hintsHotkey] = []string{testCase.binding}

			save := simElement(t, "save", image.Rect(100, 100, 220, 140), "Save")
			sim := newSimHarness(t, cfg, []*element.Element{save})

			sim.pressHotkey(hintsHotkey)
			sim.waitMode(domain.ModeHints)
			sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

			labels := sim.overlay.lastHintLabels()
			if len(labels) != 1 {
				t.Fatalf("expected exactly one hint label, got %v", labels)
			}

			sim.typeLabel(labels[0])

			sim.waitFor("click recorded", func() bool { return len(sim.ax.recordedClicks()) > 0 })

			clicks := sim.ax.recordedClicks()
			if len(clicks) != 1 {
				t.Fatalf("expected exactly one click, got %d", len(clicks))
			}

			if clicks[0].action != testCase.want {
				t.Fatalf("click action %v, expected %v", clicks[0].action, testCase.want)
			}

			if clicks[0].point != save.Center() {
				t.Fatalf("click landed at %v, expected element center %v",
					clicks[0].point, save.Center())
			}

			if clicks[0].midGlide {
				t.Fatal("clicked while the cursor glide was still running")
			}

			if got := sim.cursor.position(); got != save.Center() {
				t.Fatalf("cursor at %v after click, expected element center %v",
					got, save.Center())
			}

			sim.waitMode(domain.ModeIdle)
		})
	}
}

func TestSimulation_HintsEscape(t *testing.T) {
	sim := newSimHarness(t, simConfig(), threeButtons(t))

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("overlay visible", sim.overlay.isVisible)

	sim.press("Escape")

	sim.waitMode(domain.ModeIdle)
	sim.waitFor("overlay hidden", func() bool { return !sim.overlay.isVisible() })

	if clicks := sim.ax.recordedClicks(); len(clicks) != 0 {
		t.Fatalf("escape must not click, got %v", clicks)
	}
}

// TestSimulation_GridNarrowingNoRedraw tests a rule from ADR 0003.
func TestSimulation_GridNarrowingNoRedraw(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

	cells := sim.overlay.lastGrid().Cells()
	if len(cells) == 0 {
		t.Fatal("grid drawn with zero cells")
	}

	label := cells[len(cells)/2].Coordinate()
	if len([]rune(label)) < 2 {
		t.Fatalf("grid label %q is one character; it cannot be narrowed", label)
	}

	drawsBefore := sim.overlay.gridDrawCount()
	showsBefore := sim.overlay.showCount()

	// Labels are drawn upper case and the user types lower case.
	first := string([]rune(label)[0])
	sim.press(strings.ToLower(first))

	sim.waitFor("grid narrowed to what was typed", func() bool {
		prefix, narrowed := sim.overlay.lastMatchPrefix()

		return narrowed && prefix == first
	})

	if got := sim.overlay.gridDrawCount(); got != drawsBefore {
		t.Errorf("grid draws = %d after one keystroke, want %d: narrowing redrew the grid",
			got, drawsBefore)
	}

	if got := sim.overlay.showCount(); got != showsBefore {
		t.Errorf("overlay shows = %d after one keystroke, want %d: narrowing repeated the "+
			"window sequence", got, showsBefore)
	}

	if hidden, asked := sim.overlay.lastHideUnmatched(); !asked || !hidden {
		t.Errorf("unmatched cells asked to hide = %v (asked = %v), want true: the cells that "+
			"no longer match are still on screen", hidden, asked)
	}

	if !sim.overlay.isVisible() {
		t.Error("the grid left the screen while the user was typing")
	}
}

// stopCursorFollowing turns cursor follow selection off with its key and
// waits for it. The toggle runs on a goroutine, and the pointer refresh it
// triggers shows it ran.
func stopCursorFollowing(sim *simHarness) {
	sim.t.Helper()

	before := sim.overlay.gridSurfaceUpdates()

	sim.press("`")

	sim.waitFor("the cursor stopped following the selection", func() bool {
		return sim.overlay.gridSurfaceUpdates() > before
	})
}

// TestSimulation_GridReopenNoEarlyMatch reopens the grid with a key typed. A
// match update before the frame repaints the old grid, which on Linux is a
// second full overlay paint.
func TestSimulation_GridReopenNoEarlyMatch(t *testing.T) {
	tests := []struct {
		name   string
		hotkey string
		mode   domain.Mode
	}{
		{name: "from idle"},
		{name: "straight from hints", hotkey: hintsHotkey, mode: domain.ModeHints},
		{
			name:   "straight from recursive grid",
			hotkey: recursiveGridHotkey,
			mode:   domain.ModeRecursiveGrid,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			sim := newSimHarness(t, simConfig(), threeButtons(t))

			sim.pressHotkey(gridHotkey)
			sim.waitMode(domain.ModeGrid)
			sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

			label := sim.overlay.lastGrid().Cells()[0].Coordinate()
			sim.press(strings.ToLower(string([]rune(label)[0])))
			sim.waitFor("grid narrowed", func() bool {
				prefix, narrowed := sim.overlay.lastMatchPrefix()

				return narrowed && prefix != ""
			})

			sim.press("Escape")
			sim.waitMode(domain.ModeIdle)

			if testCase.hotkey != "" {
				sim.pressHotkey(testCase.hotkey)
				sim.waitMode(testCase.mode)
			}

			updatesBefore := sim.overlay.matchUpdateCount()
			drawsBefore := sim.overlay.gridDrawCount()

			sim.pressHotkey(gridHotkey)
			sim.waitMode(domain.ModeGrid)
			sim.waitFor(
				"grid drawn again",
				func() bool { return sim.overlay.gridDrawCount() > drawsBefore },
			)

			if got := sim.overlay.matchUpdateCount(); got != updatesBefore {
				t.Errorf("match updates = %d after reopening, want %d: the reopen repainted the "+
					"grid before its frame", got, updatesBefore)
			}
		})
	}
}

func TestSimulation_GridRefreshNarrowing(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

	label := sim.overlay.lastGrid().Cells()[0].Coordinate()
	sim.press(strings.ToLower(string([]rune(label)[0])))
	sim.waitFor("unmatched cells hidden", func() bool {
		hidden, asked := sim.overlay.lastHideUnmatched()

		return asked && hidden
	})

	drawsBefore := sim.overlay.gridDrawCount()

	sim.pressHotkey(gridHotkey)
	sim.waitFor(
		"grid drawn again",
		func() bool { return sim.overlay.gridDrawCount() > drawsBefore },
	)

	if hidden, _ := sim.overlay.lastHideUnmatched(); hidden {
		t.Error("unmatched cells still asked to hide after the refresh")
	}

	if prefix, _ := sim.overlay.lastMatchPrefix(); prefix != "" {
		t.Errorf("match prefix = %q after the refresh, want it cleared", prefix)
	}
}

// TestSimulation_GridSelectionOneUpdate tests a rule from ADR 0003
// and #1492. Only the last key of the label is measured.
func TestSimulation_GridSelectionOneUpdate(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

	stopCursorFollowing(sim)

	cells := sim.overlay.lastGrid().Cells()
	if len(cells) == 0 {
		t.Fatal("grid drawn with zero cells")
	}

	label := []rune(cells[len(cells)/2].Coordinate())
	if len(label) < 2 {
		t.Fatalf("grid label %q is one character; it has no narrowing half", string(label))
	}

	sim.typeLabel(string(label[:len(label)-1]))

	updatesBefore := sim.overlay.gridSurfaceUpdates()
	subgridsBefore := sim.overlay.subgridCount()

	sim.press(strings.ToLower(string(label[len(label)-1])))

	sim.waitFor("the subgrid opened", func() bool {
		return sim.overlay.subgridCount() > subgridsBefore
	})

	if got := sim.overlay.gridSurfaceUpdates() - updatesBefore; got != 1 {
		t.Errorf("the selection keystroke asked the grid surface to change %d times, want 1",
			got)
	}

	// That one call had both. The pointer is on the cell the subgrid opened in.
	pointer, drawn := sim.overlay.lastGridPointer()
	if !drawn || !pointer.Visible {
		t.Errorf("selection pointer = %+v (drawn = %v), want it on screen with the subgrid",
			pointer, drawn)
	}
}

func TestSimulation_GridNoSubgridJourney(t *testing.T) {
	tests := []struct {
		name    string
		binding string
		rounds  int
		repeat  bool
	}{
		{name: "action exits", binding: "grid --no-subgrid --action left_click", rounds: 1},
		{
			name:    "repeat keeps the flag",
			binding: "grid --no-subgrid --action left_click --repeat",
			rounds:  2,
			repeat:  true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := simConfig()
			cfg.Hotkeys.Bindings[gridHotkey] = []string{testCase.binding}
			sim := newSimHarness(t, cfg, nil)

			sim.pressHotkey(gridHotkey)
			sim.waitMode(domain.ModeGrid)
			sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

			cells := sim.overlay.lastGrid().Cells()
			cell := cells[len(cells)/2]

			for round := 1; round <= testCase.rounds; round++ {
				drawsBefore := sim.overlay.gridDrawCount()
				sim.typeLabel(cell.Coordinate())

				sim.waitFor("click recorded", func() bool {
					return len(sim.ax.recordedClicks()) == round
				})

				if testCase.repeat {
					sim.waitFor("grid reopened by --repeat", func() bool {
						return sim.overlay.gridDrawCount() > drawsBefore
					})
				}
			}

			for _, click := range sim.ax.recordedClicks() {
				if click.point != cell.Center() {
					t.Errorf("click at %v, want the cell center %v", click.point, cell.Center())
				}
			}

			if got := sim.overlay.subgridCount(); got != 0 {
				t.Errorf("subgrids opened = %d, want 0 with --no-subgrid", got)
			}

			if !testCase.repeat {
				sim.waitMode(domain.ModeIdle)
			} else if mode := sim.app.CurrentMode(); mode != domain.ModeGrid {
				t.Errorf("mode = %v after a repeat click, want grid", mode)
			}
		})
	}
}

func TestSimulation_GridNoSubgridNoAction(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[gridHotkey] = []string{"grid --no-subgrid"}
	sim := newSimHarness(t, cfg, nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

	cells := sim.overlay.lastGrid().Cells()
	cell := cells[len(cells)/2]
	label := strings.ToUpper(cell.Coordinate())

	sim.typeLabel(label)
	sim.waitFor("cell highlighted by the full label", func() bool {
		prefix, _ := sim.overlay.lastMatchPrefix()

		return prefix == label
	})

	// The cursor follows the selection by default.
	if got := sim.cursor.position(); got != cell.Center() {
		t.Errorf("cursor = %v, want the cell center %v", got, cell.Center())
	}

	sim.press("Backspace")
	sim.waitFor("backspace edits the label", func() bool {
		prefix, _ := sim.overlay.lastMatchPrefix()

		return prefix == label[:len(label)-1]
	})

	if got := sim.overlay.subgridCount(); got != 0 {
		t.Errorf("subgrids opened = %d, want 0 with --no-subgrid", got)
	}

	if clicks := sim.ax.recordedClicks(); len(clicks) != 0 {
		t.Errorf("clicks = %v, want none without --action", clicks)
	}

	if mode := sim.app.CurrentMode(); mode != domain.ModeGrid {
		t.Errorf("mode = %v, want grid still open", mode)
	}
}

// moveCellKey is bound to `move_cell` here. Grid defaults bind the arrows to
// `move_mouse_*`. move_cell goes through the same subgrid callback as a
// selection key.
const moveCellKey = "Right"

// TestSimulation_SubgridMoveOneUpdate is the held
// arrow case from #1492.
func TestSimulation_SubgridMoveOneUpdate(t *testing.T) {
	cfg := simConfig()
	cfg.Grid.Hotkeys[moveCellKey] = config.StringOrStringArray{
		"action move_cell --direction=right",
	}

	sim := newSimHarness(t, cfg, nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

	stopCursorFollowing(sim)

	cells := sim.overlay.lastGrid().Cells()
	if len(cells) == 0 {
		t.Fatal("grid drawn with zero cells")
	}

	// Start on the first cell, which has a neighbor to the right.
	sim.typeLabel(cells[0].Coordinate())

	sim.waitFor("the subgrid opened", func() bool { return sim.overlay.subgridCount() > 0 })

	const presses = 3

	for press := range presses {
		subgridsBefore := sim.overlay.subgridCount()
		updatesBefore := sim.overlay.gridSurfaceUpdates()

		sim.press(moveCellKey)

		sim.waitFor("the subgrid moved", func() bool {
			return sim.overlay.subgridCount() > subgridsBefore
		})

		if got := sim.overlay.gridSurfaceUpdates() - updatesBefore; got != 1 {
			t.Fatalf("press %d asked the grid surface to change %d times, want 1",
				press+1, got)
		}
	}
}

// TestSimulation_GridExitNoRepaint is the teardown case
// from #1492.
func TestSimulation_GridExitNoRepaint(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

	// A visible pointer is the state that would get repainted.
	stopCursorFollowing(sim)

	cells := sim.overlay.lastGrid().Cells()
	if len(cells) == 0 {
		t.Fatal("grid drawn with zero cells")
	}

	sim.typeLabel(cells[len(cells)/2].Coordinate())

	sim.waitFor("the selection is on screen", func() bool {
		pointer, drawn := sim.overlay.lastGridPointer()

		return drawn && pointer.Visible
	})

	updatesBefore := sim.overlay.gridSurfaceUpdates()

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
	sim.waitFor("grid off screen", func() bool {
		return !sim.overlay.isVisible() && len(sim.overlay.drawnModeNames()) == 0
	})

	if got := sim.overlay.gridSurfaceUpdates() - updatesBefore; got != 0 {
		t.Errorf("leaving grid mode asked the grid surface to change %d times, want 0: it was "+
			"repainted on the way to being cleared", got)
	}
}

func TestSimulation_RecursiveGridZoomNoShow(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(recursiveGridHotkey)
	sim.waitMode(domain.ModeRecursiveGrid)
	sim.waitFor("recursive grid drawn", func() bool {
		_, ok := sim.overlay.lastRecursiveGridBounds()

		return ok
	})

	drawsBefore := sim.overlay.recursiveGridDrawCount()
	showsBefore := sim.overlay.showCount()

	sim.press("r")

	sim.waitFor("recursive grid redrawn for the keystroke", func() bool {
		return sim.overlay.recursiveGridDrawCount() > drawsBefore
	})

	if got := sim.overlay.showCount(); got != showsBefore {
		t.Errorf("overlay shows = %d after one keystroke, want %d: zooming repeated the "+
			"window sequence", got, showsBefore)
	}
}

// TestSimulation_ModeIndicatorOnExit reads the last visibility
// the app asked for, because a polling goroutine races mode teardown.
func TestSimulation_ModeIndicatorOnExit(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)

	sim.waitFor("mode indicator shown", func() bool {
		visible, asked := sim.overlay.modeIndicatorVisibility()

		return asked && visible
	})

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	sim.waitFor("mode indicator hidden", func() bool {
		visible, asked := sim.overlay.modeIndicatorVisibility()

		return asked && !visible
	})

	// Nothing may show it again. Polling stops before the hide, so a late tick
	// would show it.
	time.Sleep(4 * indicatorSettleWindow)

	if visible, _ := sim.overlay.modeIndicatorVisibility(); visible {
		t.Fatal("mode indicator was shown again after the mode exited")
	}
}

// indicatorSettleWindow is one indicator poll interval, when a late tick
// could redraw a hidden indicator.
const indicatorSettleWindow = 16 * time.Millisecond

func TestSimulation_HintsWithoutElements(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(hintsHotkey)
	sim.neverMode(domain.ModeHints, 250*time.Millisecond)

	if sim.app.CurrentMode() != domain.ModeIdle {
		t.Fatalf("expected idle after abandoned activation, got %v", sim.app.CurrentMode())
	}

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
}

func TestSimulation_ExcludedApp(t *testing.T) {
	cfg := simConfig()
	cfg.General.ExcludedApps = []string{simFixtureBundleID}

	sim := newSimHarness(t, cfg, threeButtons(t))

	_ = sim.app.ActivateMode(domain.ModeHints)
	sim.neverMode(domain.ModeHints, 250*time.Millisecond)

	if sim.overlay.hintDrawCount() != 0 {
		t.Fatal("hints must not be drawn for an excluded app")
	}
}

func TestSimulation_ExcludedAppsReload(t *testing.T) {
	reload := func(t *testing.T, sim *simHarness, excludedApps string) {
		t.Helper()

		configPath := filepath.Join(t.TempDir(), "config.toml")

		writeErr := os.WriteFile(configPath, fmt.Appendf(nil, `
[general]
excluded_apps = [%s]

[hotkeys]
%q = "hints"
`, excludedApps, hintsHotkey), 0o600)
		if writeErr != nil {
			t.Fatalf("failed to write the reloaded config: %v", writeErr)
		}

		reloadErr := sim.app.ReloadConfig(context.Background(), configPath)
		if reloadErr != nil {
			t.Fatalf("ReloadConfig() error = %v", reloadErr)
		}
	}

	t.Run("an app taken off the list opens hints again", func(t *testing.T) {
		cfg := simConfig()
		cfg.General.ExcludedApps = []string{simFixtureBundleID}

		sim := newSimHarness(t, cfg, threeButtons(t))

		reload(t, sim, "")

		sim.pressHotkey(hintsHotkey)
		sim.waitMode(domain.ModeHints)
	})

	t.Run("an app put on the list no longer opens a mode", func(t *testing.T) {
		sim := newSimHarness(t, simConfig(), threeButtons(t))

		reload(t, sim, fmt.Sprintf("%q", strings.ToUpper(simFixtureBundleID)))

		_ = sim.app.ActivateMode(domain.ModeGrid)
		sim.neverMode(domain.ModeGrid, 250*time.Millisecond)
	})
}

const (
	recursiveGridHotkey = "Primary+Shift+C"
	bisectHotkey        = "Primary+Shift+X"
	bisectWindowHotkey  = "Primary+Shift+V"
	windowScopeHotkey   = "Primary+Shift+W"
)

// manyButtons builds count well separated buttons, enough for multi
// character labels.
func manyButtons(tb testing.TB, count int) []*element.Element {
	tb.Helper()

	elements := make([]*element.Element, 0, count)
	for index := range count {
		col := index % 4
		row := index / 4
		bounds := image.Rect(100+col*200, 100+row*100, 220+col*200, 140+row*100)
		elements = append(
			elements,
			simElement(tb, fmt.Sprintf("btn-%d", index), bounds, fmt.Sprintf("Button %d", index)),
		)
	}

	return elements
}

// TestSimulation_HintsSearchJourney has a second case whose overlay returns
// CodeNotSupported for the search input, as Linux does without a backend for
// that badge (#1328). Capitals are typed the way the Linux and Windows taps
// spell them, "Shift+c".
func TestSimulation_HintsSearchJourney(t *testing.T) {
	overlays := map[string]func(testing.TB, *config.Config, []*element.Element) *simHarness{
		"search input drawn":   newSimHarness,
		"search input refused": newSimHarnessRefusingHintSearch,
	}

	queries := []struct {
		name   string
		keys   []string
		target int
	}{
		{"lowercase", []string{"s", "a", "v"}, 0},       // matches only "Save"
		{"shifted letter", []string{"Shift+c", "a"}, 1}, // matches only "Cancel"
	}

	for name, newHarness := range overlays {
		for _, query := range queries {
			t.Run(name+" "+query.name, func(t *testing.T) {
				elements := threeButtons(t)
				sim := newHarness(t, simConfig(), elements)

				sim.pressHotkey(hintsHotkey)
				sim.waitMode(domain.ModeHints)
				sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

				// "/" opens search asynchronously and keys before that read as labels.
				// Wait on the request (the refusing overlay draws nothing).
				sim.press("/")
				sim.waitFor("search input asked for", func() bool {
					return sim.overlay.searchInputAskCount() > 0
				})

				sim.press(query.keys...)

				sim.waitFor("hints narrowed to the query", func() bool {
					return len(sim.overlay.lastHintLabels()) == 1
				})

				// Return selects the single match within the keystroke.
				sim.press("Return")

				target := elements[query.target].Center()
				if got := sim.cursor.position(); got != target {
					t.Fatalf(
						"cursor after Return = %v, want the searched element at %v",
						got,
						target,
					)
				}
			})
		}
	}
}

func TestSimulation_HintSearchConfirmRepeat(t *testing.T) {
	const searchClickHotkey = "Primary+Shift+S"

	cfg := simConfig()
	cfg.Hotkeys.Bindings[searchClickHotkey] = []string{
		"hints --action left_click --repeat --search",
	}

	elements := threeButtons(t)
	sim := newSimHarness(t, cfg, elements)

	sim.pressHotkey(searchClickHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("search input asked for", func() bool {
		return sim.overlay.searchInputAskCount() > 0
	})

	sim.press("c", "a", "n", "c", "e", "l")
	sim.waitFor("hints narrowed to the query", func() bool {
		return len(sim.overlay.lastHintLabels()) == 1
	})

	sim.press("Return")
	sim.waitFor("the match clicked", func() bool { return len(sim.ax.recordedClicks()) == 1 })

	if got, want := sim.ax.recordedClicks()[0].point, elements[1].Center(); got != want {
		t.Fatalf("click landed at %v, want the searched element at %v", got, want)
	}

	sim.waitFor("hints reopened with every label", func() bool {
		return len(sim.overlay.lastHintLabels()) == len(elements)
	})
}

//nolint:gosmopolitan // The fixture is Chinese text.
func TestSimulation_HintSearchRomanized(t *testing.T) {
	const searchHotkey = "Primary+Shift+S"

	cfg := simConfig()
	cfg.Hotkeys.Bindings[searchHotkey] = []string{"hints --search"}

	elements := []*element.Element{
		simElement(t, "city", image.Rect(100, 100, 220, 140), "深圳"),
		simElement(t, "save", image.Rect(300, 100, 420, 140), "Save"),
	}
	sim := newSimHarness(t, cfg, elements)

	sim.pressHotkey(searchHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("search input asked for", func() bool {
		return sim.overlay.searchInputAskCount() > 0
	})

	sim.press("s", "h", "e", "n", "z", "h", "e", "n")
	sim.waitFor("hints narrowed to 深圳", func() bool {
		return len(sim.overlay.lastHintLabels()) == 1
	})

	sim.press("Escape")
	sim.waitMode(domain.ModeHints)

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	sim.pressHotkey(searchHotkey)
	sim.waitMode(domain.ModeHints)

	sim.press("e", "n")
	sim.waitFor("en matched nothing", func() bool {
		return len(sim.overlay.lastHintLabels()) == 0
	})
}

func TestSimulation_HintSearchTrailingLabel(t *testing.T) {
	elements := threeButtons(t)
	saveCenter, searchCenter := elements[0].Center(), elements[2].Center()

	landed := map[image.Point]bool{}

	for pick := range 2 {
		sim := newSimHarness(t, simConfig(), elements)

		sim.pressHotkey(hintsHotkey)
		sim.waitMode(domain.ModeHints)
		sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

		sim.press("/")
		sim.waitFor("search input asked for", func() bool {
			return sim.overlay.searchInputAskCount() > 0
		})

		sim.press("s")
		sim.waitFor("hints narrowed to the text", func() bool {
			return len(sim.overlay.lastHintLabels()) == 2
		})

		sim.press(keyvocab.KeyNameSpace)

		labels := sim.overlay.lastHintLabels()
		if len(labels) != 2 {
			t.Fatalf("hints after the space = %v, want both text matches kept", labels)
		}

		sim.typeLabel(labels[pick])
		sim.waitFor("hints narrowed to the label", func() bool {
			return len(sim.overlay.lastHintLabels()) == 1
		})

		sim.press("Return")

		landed[sim.cursor.position()] = true
	}

	if len(landed) != 2 || !landed[saveCenter] || !landed[searchCenter] {
		t.Fatalf(
			"cursor landings = %v, want one on Save at %v and one on Search at %v",
			landed,
			saveCenter,
			searchCenter,
		)
	}
}

func TestSimulation_HintSearchHighlightClear(t *testing.T) {
	const searchClickHotkey = "Primary+Shift+S"

	cfg := simConfig()
	cfg.Hotkeys.Bindings[searchClickHotkey] = []string{"hints --action left_click --search"}

	elements := manyButtons(t, 13)
	sim := newSimHarness(t, cfg, elements)

	sim.pressHotkey(searchClickHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("search input asked for", func() bool {
		return sim.overlay.searchInputAskCount() > 0
	})

	// Find a first character shared by several labels.
	starts := map[string][]string{}
	for _, label := range sim.overlay.lastHintLabels() {
		first := label[:1]
		starts[first] = append(starts[first], label)
	}

	var shared []string

	for _, labels := range starts {
		if len(labels) > 1 {
			shared = labels

			break
		}
	}

	if shared == nil {
		t.Fatalf("no two labels share a first character: %v", starts)
	}

	sim.press(keyvocab.KeyNameSpace)
	sim.typeLabel(shared[0][:1])
	sim.waitFor("hints narrowed to the label start", func() bool {
		return len(sim.overlay.lastHintLabels()) == len(shared)
	})

	sim.press("Return")

	for label, prefix := range sim.overlay.lastHintMatchedPrefixes() {
		if prefix != "" {
			t.Fatalf("label %q still highlights %q after the search closed", label, prefix)
		}
	}

	sim.typeLabel(shared[0])
	sim.waitFor("typed label clicked", func() bool { return len(sim.ax.recordedClicks()) == 1 })
}

func TestSimulation_HintSearchConfirmOnLabel(t *testing.T) {
	const confirmHotkey = "Primary+Shift+L"

	cfg := simConfig()
	cfg.Hotkeys.Bindings[confirmHotkey] = []string{
		"hints --action left_click --search --confirm-on-label",
	}

	elements := threeButtons(t)
	sim := newSimHarness(t, cfg, elements)

	sim.pressHotkey(confirmHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("search input asked for", func() bool {
		return sim.overlay.searchInputAskCount() > 0
	})

	sim.typeLabel("cancel")
	sim.waitFor("hints narrowed to the text", func() bool {
		return len(sim.overlay.lastHintLabels()) == 1
	})

	if clicks := sim.ax.recordedClicks(); len(clicks) != 0 {
		t.Fatalf("clicks after a single text match = %+v, want none before Return", clicks)
	}

	for range "cancel" {
		sim.press(keyvocab.KeyNameDelete)
	}

	sim.press("s", keyvocab.KeyNameSpace)
	sim.waitFor("both s matches kept after the space", func() bool {
		return len(sim.overlay.lastHintLabels()) == 2
	})

	sim.typeLabel(sim.overlay.lastHintLabels()[0])

	clicks := sim.ax.recordedClicks()
	if len(clicks) != 1 {
		t.Fatalf("clicks after the label = %+v, want one without Return", clicks)
	}

	if point := clicks[0].point; point != elements[0].Center() && point != elements[2].Center() {
		t.Fatalf("click at %v, want Save or Search, the two s matches", point)
	}
}

func TestSimulation_SearchHintsActionConfirm(t *testing.T) {
	const clickHotkey = "Primary+Shift+L"

	cfg := simConfig()
	cfg.Hotkeys.Bindings[clickHotkey] = []string{"hints --action left_click --repeat"}
	cfg.Hints.Hotkeys["/"] = config.StringOrStringArray{"action search_hints --confirm-on-label"}

	elements := threeButtons(t)
	sim := newSimHarness(t, cfg, elements)

	sim.pressHotkey(clickHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	sim.press("/")
	sim.waitFor("search input asked for", func() bool {
		return sim.overlay.searchInputAskCount() > 0
	})

	sim.press("s", keyvocab.KeyNameSpace)
	sim.waitFor("both s matches kept after the space", func() bool {
		return len(sim.overlay.lastHintLabels()) == 2
	})

	sim.typeLabel(sim.overlay.lastHintLabels()[0])

	sim.waitFor("label clicked without Return", func() bool {
		return len(sim.ax.recordedClicks()) == 1
	})
}

func TestSimulation_HintsTwoCharLabels(t *testing.T) {
	elements := manyButtons(t, 12)
	sim := newSimHarness(t, simConfig(), elements)

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	labels := sim.overlay.lastHintLabels()
	if len(labels) != len(elements) {
		t.Fatalf("expected %d labels, got %d", len(elements), len(labels))
	}

	// 9 hint characters for 12 elements, so the tail gets two character labels.
	label := ""

	for _, candidate := range labels {
		if len(candidate) >= 2 {
			label = strings.ToLower(candidate)

			break
		}
	}

	if label == "" {
		t.Fatalf(
			"expected at least one multi-character label for %d elements, got %v",
			len(elements),
			labels,
		)
	}

	// The first character narrows the drawn hints.
	sim.press(string(label[0]))
	sim.waitFor("hints narrowed by prefix", func() bool {
		remaining := sim.overlay.lastHintLabels()

		return len(remaining) > 0 && len(remaining) < len(elements)
	})

	// Backspace restores the full set.
	sim.press("Backspace")
	sim.waitFor("hints restored after backspace", func() bool {
		return len(sim.overlay.lastHintLabels()) == len(elements)
	})

	// The full label selects an element.
	movesBefore := sim.cursor.moveCount()
	sim.typeLabel(label)
	sim.waitFor("cursor moved to the selected element", func() bool {
		return sim.cursor.moveCount() > movesBefore
	})

	target := sim.cursor.position()
	for _, elem := range elements {
		if target == elem.Center() {
			return
		}
	}

	t.Fatalf("cursor landed at %v, not on any element center", target)
}

func TestSimulation_HintsInModeClick(t *testing.T) {
	save := simElement(t, "save", image.Rect(100, 100, 220, 140), "Save")
	sim := newSimHarness(t, simConfig(), []*element.Element{save})

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	sim.typeLabel(sim.overlay.lastHintLabels()[0])
	sim.waitFor("cursor on element", func() bool {
		return sim.cursor.position() == save.Center()
	})

	sim.press("Shift+L")

	sim.waitFor("click recorded", func() bool { return len(sim.ax.recordedClicks()) > 0 })

	click := sim.ax.recordedClicks()[0]
	if click.action != action.TypeLeftClick {
		t.Fatalf("expected left click, got action type %v", click.action)
	}

	if click.point != save.Center() {
		t.Fatalf("click at %v, expected %v", click.point, save.Center())
	}
}

func TestSimulation_HintsRepeatUnmatched(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{
		"hints --action left_click --repeat --exit-on-unmatched",
	}

	save := simElement(t, "save", image.Rect(100, 100, 220, 140), "Save")
	sim := newSimHarness(t, cfg, []*element.Element{save})

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	drawsBefore := sim.overlay.hintDrawCount()
	sim.typeLabel(sim.overlay.lastHintLabels()[0])

	sim.waitFor("first click recorded", func() bool { return len(sim.ax.recordedClicks()) == 1 })
	sim.waitFor("hints re-armed after repeat click", func() bool {
		return sim.app.CurrentMode() == domain.ModeHints &&
			sim.overlay.hintDrawCount() > drawsBefore
	})

	if clicks := sim.ax.recordedClicks(); len(clicks) != 1 || clicks[0].point != save.Center() {
		t.Fatalf("click recorded at %v, expected %v", clicks, save.Center())
	}

	sim.press("z")
	sim.waitMode(domain.ModeIdle)
}

func TestSimulation_HintsFlaggedBinding(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{
		"hints --action=right_click --modifier=shift --on-exit='action left_click'",
	}

	save := simElement(t, "save", image.Rect(100, 100, 220, 140), "Save")
	sim := newSimHarness(t, cfg, []*element.Element{save})

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	sim.typeLabel(sim.overlay.lastHintLabels()[0])

	// The action runs, then the exit step runs where the selection left the
	// cursor.
	sim.waitFor("the action and its exit step both ran", func() bool {
		return len(sim.ax.recordedClicks()) == 2
	})

	clicks := sim.ax.recordedClicks()

	selection, onExit := clicks[0], clicks[1]

	if selection.action != action.TypeRightClick {
		t.Errorf("--action=right_click produced %v", selection.action)
	}

	if selection.modifiers != action.ModShift {
		t.Errorf("--modifier=shift produced modifiers %v", selection.modifiers)
	}

	if selection.point != save.Center() {
		t.Errorf("click landed at %v, expected element center %v",
			selection.point, save.Center())
	}

	if onExit.action != action.TypeLeftClick {
		t.Errorf("--on-exit='action left_click' produced %v", onExit.action)
	}

	if onExit.point != save.Center() {
		t.Errorf("the exit step clicked at %v, expected the selection %v",
			onExit.point, save.Center())
	}

	sim.waitMode(domain.ModeIdle)
}

func TestSimulation_HintsRunAgainFilters(t *testing.T) {
	save := simElement(t, "save", image.Rect(100, 100, 220, 140), "Save")
	sim := newSimHarness(t, simConfig(), []*element.Element{save})

	for _, args := range [][]string{{"--role=button", "--text=Save"}, nil} {
		resp := sim.app.HandleCommand(context.Background(), ipc.Command{
			Action: domain.ModeNameHints,
			Args:   args,
		})
		if !resp.Success {
			t.Fatalf("hints %v failed: %s (%s)", args, resp.Message, resp.Code)
		}

		sim.waitMode(domain.ModeHints)
	}

	filters := sim.ax.scanFilters()
	if len(filters) != 2 {
		t.Fatalf("got %d scans, want the activation and the re-activation", len(filters))
	}

	opened, rerun := filters[0], filters[1]

	if !slices.Equal(rerun.Roles, opened.Roles) {
		t.Errorf("re-activation scanned roles %v, want the session's %v", rerun.Roles, opened.Roles)
	}

	if rerun.TitleContains != opened.TitleContains {
		t.Errorf("re-activation filtered text %q, want the session's %q",
			rerun.TitleContains, opened.TitleContains)
	}
}

func TestSimulation_HintsMoveMouseThenScroll(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{"hints --action=move_mouse --on-exit=scroll"}

	pane := simElement(t, "pane", image.Rect(100, 100, 220, 140), "Pane")
	sim := newSimHarness(t, cfg, []*element.Element{pane})

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	sim.typeLabel(sim.overlay.lastHintLabels()[0])

	sim.waitMode(domain.ModeScroll)

	if got := sim.cursor.position(); got != pane.Center() {
		t.Errorf("cursor at %v in scroll mode, expected element center %v", got, pane.Center())
	}

	for _, performed := range sim.ax.recordedClicks() {
		if performed.action.IsMouseButton() {
			t.Errorf("move_mouse pressed %v at %v", performed.action, performed.point)
		}
	}
}

func TestSimulation_RefusedBinding(t *testing.T) {
	tests := map[string]struct {
		hotkey  string
		binding string
		mode    domain.Mode
	}{
		"a mistyped flag":                 {hintsHotkey, "hints --sarch", domain.ModeHints},
		"a flag the mode does not accept": {gridHotkey, "grid --search", domain.ModeGrid},
	}

	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			cfg := simConfig()
			cfg.Hotkeys.Bindings[testCase.hotkey] = []string{testCase.binding}

			sim := newSimHarness(t, cfg, threeButtons(t))

			sim.pressHotkey(testCase.hotkey)
			sim.neverMode(testCase.mode, 250*time.Millisecond)

			if sim.overlay.isVisible() {
				t.Errorf("%q showed the overlay; a refused command activates nothing",
					testCase.binding)
			}

			if sim.overlay.hintDrawCount() != 0 || sim.overlay.lastGrid() != nil {
				t.Errorf("%q drew a mode; a refused command activates nothing",
					testCase.binding)
			}
		})
	}
}

func TestSimulation_BisectJourney(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(bisectHotkey)
	sim.waitMode(domain.ModeBisect)

	sim.waitFor("bisect drawn over the whole screen", func() bool {
		frame, ok := sim.overlay.lastBisectFrame()

		return ok && frame.Bounds.Eq(simScreen) && frame.Keys == "yubn"
	})

	sim.waitFor("cursor at the screen center", func() bool {
		return sim.cursor.position() == image.Pt(960, 540)
	})

	// Activation draws once.
	if got := sim.overlay.bisectDrawCount(); got != 1 {
		t.Fatalf("activation drew the region %d times, want 1", got)
	}

	sim.press("l")
	sim.waitFor("cut right kept the right half", func() bool {
		frame, ok := sim.overlay.lastBisectFrame()

		return ok && frame.Bounds.Eq(image.Rect(960, 0, 1920, 1080)) &&
			sim.cursor.position() == image.Pt(1440, 540)
	})

	sim.press("y")
	sim.waitFor("cut up-left kept that quadrant of the half", func() bool {
		frame, ok := sim.overlay.lastBisectFrame()

		return ok && frame.Bounds.Eq(image.Rect(960, 0, 1440, 540))
	})

	sim.press("Backspace")
	sim.waitFor("backspace restored the right half", func() bool {
		frame, ok := sim.overlay.lastBisectFrame()

		return ok && frame.Bounds.Eq(image.Rect(960, 0, 1920, 1080)) &&
			sim.cursor.position() == image.Pt(1440, 540)
	})

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	if got := sim.cursor.position(); got != image.Pt(1440, 540) {
		t.Fatalf("leaving bisect moved the cursor to %v", got)
	}
}

func TestSimulation_BisectFocusedWindow(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[bisectWindowHotkey] = []string{"bisect --capture-scope window"}

	sim := newSimHarness(t, cfg, nil)

	window := image.Rect(400, 200, 1200, 900)
	sim.desktop.focusWindow(window)

	sim.pressHotkey(bisectWindowHotkey)
	sim.waitMode(domain.ModeBisect)

	sim.waitFor("bisect drawn over the focused window where it is", func() bool {
		frame, ok := sim.overlay.lastBisectFrame()

		return ok && frame.Bounds.Eq(window) && sim.cursor.position() == image.Pt(800, 550)
	})

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	sim.pressHotkey(bisectHotkey)
	sim.waitMode(domain.ModeBisect)

	sim.waitFor("the default scope starts from the screen", func() bool {
		frame, ok := sim.overlay.lastBisectFrame()

		return ok && frame.Bounds.Eq(simScreen)
	})

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
}

func TestSimulation_CaptureScopeCycle(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[globalToggleChord] = []string{"bisect --capture-scope window,screen"}

	sim := newSimHarness(t, cfg, nil)

	window := image.Rect(400, 200, 1200, 900)
	sim.desktop.focusWindow(window)

	sim.pressHotkey(globalToggleChord)
	sim.waitMode(domain.ModeBisect)
	sim.waitFor("the mode taking keystrokes", sim.tap.IsEnabled)

	for _, step := range []struct {
		what string
		want image.Rectangle
	}{
		{"entering takes the first entry, the window", window},
		{"the command again steps to the screen", simScreen},
		{"and once more wraps back to the window", window},
	} {
		sim.waitFor(step.what, func() bool {
			frame, ok := sim.overlay.lastBisectFrame()

			return ok && frame.Bounds.Eq(step.want)
		})

		sim.press(globalToggleChord)
	}

	if mode := sim.app.CurrentMode(); mode != domain.ModeBisect {
		t.Fatalf("cycling the scope left bisect for %v", mode)
	}
}

func TestSimulation_CaptureScopeCycleToggle(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[globalToggleChord] = []string{
		"bisect --capture-scope window,screen --toggle",
	}

	sim := newSimHarness(t, cfg, nil)

	window := image.Rect(400, 200, 1200, 900)
	sim.desktop.focusWindow(window)

	for range 2 {
		sim.pressHotkey(globalToggleChord)
		sim.waitMode(domain.ModeBisect)
		sim.waitFor("the mode taking keystrokes", sim.tap.IsEnabled)

		for _, step := range []struct {
			what string
			want image.Rectangle
		}{
			{"entering takes the first entry, the window", window},
			{"the command again steps to the screen", simScreen},
		} {
			sim.waitFor(step.what, func() bool {
				frame, ok := sim.overlay.lastBisectFrame()

				return ok && frame.Bounds.Eq(step.want)
			})

			sim.press(globalToggleChord)
		}

		sim.waitMode(domain.ModeIdle)
	}
}

func TestSimulation_GridFocusedWindow(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[windowScopeHotkey] = []string{"grid --capture-scope window"}

	sim := newSimHarness(t, cfg, nil)

	window := image.Rect(400, 200, 1200, 900)
	sim.desktop.focusWindow(window)

	sim.pressHotkey(windowScopeHotkey)
	sim.waitMode(domain.ModeGrid)

	sim.waitFor("grid drawn over the focused window where it is", func() bool {
		grid := sim.overlay.lastGrid()

		return grid != nil && grid.Bounds().Eq(window)
	})

	cells := sim.overlay.lastGrid().Cells()
	cell := cells[len(cells)/2]

	movesBefore := sim.cursor.moveCount()
	sim.typeLabel(cell.Coordinate())

	sim.waitFor("cursor moved into the selected cell", func() bool {
		return sim.cursor.moveCount() > movesBefore
	})

	if pos := sim.cursor.position(); !pos.In(window) {
		t.Fatalf("cursor at %v landed outside the focused window %v", pos, window)
	}

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)

	sim.waitFor("the default scope covers the screen", func() bool {
		grid := sim.overlay.lastGrid()

		return grid != nil && grid.Bounds().Eq(simScreen)
	})

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
}

func TestSimulation_RecursiveGridWindow(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[windowScopeHotkey] = []string{"recursive_grid --capture-scope window"}

	sim := newSimHarness(t, cfg, nil)

	window := image.Rect(300, 300, 1200, 900)
	sim.desktop.focusWindow(window)

	sim.pressHotkey(windowScopeHotkey)
	sim.waitMode(domain.ModeRecursiveGrid)

	sim.waitFor("recursive grid drawn over the focused window where it is", func() bool {
		bounds, ok := sim.overlay.lastRecursiveGridBounds()

		return ok && bounds.Eq(window)
	})

	// "r" is the top left cell of the default 3x3 layout.
	sim.press("r")

	topLeftThird := image.Rect(
		window.Min.X, window.Min.Y,
		window.Min.X+window.Dx()/3+1, window.Min.Y+window.Dy()/3+1,
	)
	sim.waitFor("grid zoomed into the window's top-left cell", func() bool {
		bounds, ok := sim.overlay.lastRecursiveGridBounds()

		return ok && bounds.In(topLeftThird) && bounds.Min.Eq(window.Min)
	})

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	sim.pressHotkey(recursiveGridHotkey)
	sim.waitMode(domain.ModeRecursiveGrid)

	sim.waitFor("the default scope starts from the screen", func() bool {
		bounds, ok := sim.overlay.lastRecursiveGridBounds()

		return ok && bounds.Eq(simScreen)
	})

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
}

func TestSimulation_BisectHoldMode(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[bisectWindowHotkey] = []string{"bisect --cursor-selection-mode hold"}

	sim := newSimHarness(t, cfg, nil)
	start := sim.cursor.position()

	sim.pressHotkey(bisectWindowHotkey)
	sim.waitMode(domain.ModeBisect)

	sim.press("l")
	sim.waitFor("cut drawn with the pointer stand-in, cursor held", func() bool {
		frame, ok := sim.overlay.lastBisectFrame()

		return ok && frame.Bounds.Eq(image.Rect(960, 0, 1920, 1080)) &&
			frame.Pointer.Visible && frame.Pointer.Position == image.Pt(1440, 540) &&
			sim.cursor.position() == start
	})

	sim.press("`")
	sim.waitFor("toggle brought the cursor onto the selection", func() bool {
		frame, ok := sim.overlay.lastBisectFrame()

		return ok && !frame.Pointer.Visible && sim.cursor.position() == image.Pt(1440, 540)
	})

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
}

func TestSimulation_BisectSecondDisplay(t *testing.T) {
	cfg := simConfig()
	cfg.Bisect.CaptureScope = domain.CaptureScopeWindow

	sim := newSimHarness(t, cfg, nil)

	second := image.Rect(1920, 0, 3840, 1080)
	sim.desktop.set([]simDisplay{
		{name: "main", bounds: simScreen},
		{name: "second", bounds: second},
	})
	sim.cursor.moveTo(image.Pt(2500, 500))

	window := image.Rect(2200, 100, 3000, 700)
	sim.desktop.focusWindow(window)

	sim.pressHotkey(bisectHotkey)
	sim.waitMode(domain.ModeBisect)

	// The frame is in the display's space. The cursor goes to the window's
	// center in global space.
	sim.waitFor("region placed relative to the second display", func() bool {
		frame, ok := sim.overlay.lastBisectFrame()

		return ok && frame.Bounds.Eq(window.Sub(second.Min)) &&
			sim.cursor.position() == image.Pt(2600, 400)
	})

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
}

// The Linux overlay keeps the scroll indicator on the screen it was told
// about. On a fresh daemon nothing has told it yet, so scroll must.
func TestSimulation_ScrollActiveScreen(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)

	sim.waitFor("overlay told the active screen", func() bool {
		return sim.overlay.screen() == simScreen
	})
}

func TestSimulation_ScrollDirections(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)

	keys := []string{"j", "k", "h", "l"}
	for i, key := range keys {
		sim.press(key)

		expected := i + 1
		sim.waitFor("scroll for "+key, func() bool {
			return len(sim.ax.recordedScrolls()) >= expected
		})
	}

	scrolls := sim.ax.recordedScrolls()
	if len(scrolls) < 4 {
		t.Fatalf("expected 4 scrolls, got %d", len(scrolls))
	}

	down, up, left, right := scrolls[0], scrolls[1], scrolls[2], scrolls[3]

	if down.Y == 0 || up.Y == 0 || (down.Y > 0) == (up.Y > 0) {
		t.Fatalf("j and k must scroll vertically in opposite directions, got %v and %v", down, up)
	}

	if left.X == 0 || right.X == 0 || (left.X > 0) == (right.X > 0) {
		t.Fatalf(
			"h and l must scroll horizontally in opposite directions, got %v and %v",
			left,
			right,
		)
	}

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
}

func TestSimulation_ScrollTopSequence(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)

	// gg, then the two smaller upward scrolls it must beat. gg bound to anything
	// but go_top fails.
	for i, keys := range [][]string{{"g", "g"}, {"k"}, {"u"}} {
		sim.press(keys...)

		expected := i + 1
		sim.waitFor("scroll for "+strings.Join(keys, ""), func() bool {
			return len(sim.ax.recordedScrolls()) >= expected
		})
	}

	scrolls := sim.ax.recordedScrolls()
	top, up, pageUp := scrolls[0], scrolls[1], scrolls[2]

	if top.X != 0 || top.Y == 0 || (top.Y > 0) != (up.Y > 0) {
		t.Fatalf("gg must scroll up like k, got %v and %v", top, up)
	}

	if math.Abs(float64(top.Y)) <= math.Abs(float64(pageUp.Y)) {
		t.Fatalf("gg scrolled %v, want further than the page up %v", top, pageUp)
	}
}

func TestSimulation_DisabledModeBinding(t *testing.T) {
	cfg := simConfig()
	cfg.Grid.Enabled = false

	sim := newSimHarness(t, cfg, nil)

	sim.waitFor("hints chord registered", func() bool {
		return sim.hotkeys.callbackFor(keyvocab.CanonicalHotkeyForPlatform(hintsHotkey)) != nil
	})

	if sim.app.ModeEnabled(domain.ModeGrid) {
		t.Fatal("ModeEnabled(grid) must report false when disabled in config")
	}

	if !sim.app.ModeEnabled(domain.ModeHints) {
		t.Fatal("ModeEnabled(hints) must report true by default")
	}

	gridChord := keyvocab.CanonicalHotkeyForPlatform(gridHotkey)
	if sim.hotkeys.callbackFor(gridChord) != nil {
		t.Fatalf("chord %s must not be registered while grid mode is disabled", gridChord)
	}
}

func TestSimulation_StalePassthroughCallback(t *testing.T) {
	cfg := simConfig()
	cfg.General.PassthroughUnboundedKeys = true
	cfg.General.ShouldExitAfterPassthrough = true

	sim := newSimHarness(t, cfg, nil)

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)

	sim.waitFor("scroll passthrough callback registered", func() bool {
		return sim.tap.PassthroughCallback() != nil
	})

	staleCallback := sim.tap.PassthroughCallback()

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)

	staleCallback()
	sim.neverMode(domain.ModeIdle, 150*time.Millisecond)

	if sim.app.CurrentMode() != domain.ModeGrid {
		t.Fatalf("stale passthrough callback changed mode to %v, want grid", sim.app.CurrentMode())
	}

	sim.tap.TriggerPassthrough()
	sim.waitMode(domain.ModeIdle)
}

func TestSimulation_SystrayComponent(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)
	if sim.app.GetSystrayComponent() == nil {
		t.Error("expected systray component when enabled (default)")
	}

	cfg := simConfig()
	cfg.Systray.Enabled = false

	simDisabled := newSimHarness(t, cfg, nil)
	if simDisabled.app.GetSystrayComponent() != nil {
		t.Error("expected no systray component when disabled")
	}
}

const monitorSelectHotkey = "Primary+Shift+M"

// Fixture displays for monitor_select journeys.
const (
	mainDisplayName   = "MainDisplay"
	secondDisplayName = "SecondDisplay"
)

// monitorSelectConfig returns a config with monitor_select enabled and bound.
func monitorSelectConfig() *config.Config {
	cfg := simConfig()
	cfg.MonitorSelect.Enabled = true
	cfg.Hotkeys.Bindings[monitorSelectHotkey] = []string{"monitor_select"}

	return cfg
}

func TestSimulation_MonitorSelectJourney(t *testing.T) {
	cfg := monitorSelectConfig()

	second := image.Rect(1920, 0, 3840, 1080)
	sim := newSimHarnessWithDisplays(t, cfg, nil, []simDisplay{
		{name: mainDisplayName, bounds: simScreen},
		{name: secondDisplayName, bounds: second},
	})

	sim.pressHotkey(monitorSelectHotkey)
	sim.waitMode(domain.ModeMonitorSelect)

	sim.waitFor("monitor panels drawn", func() bool {
		return len(sim.overlay.lastMonitorTargets()) == 2
	})

	secondLabel := ""

	for _, target := range sim.overlay.lastMonitorTargets() {
		if target.Bounds == second {
			secondLabel = target.Label
		}
	}

	if secondLabel == "" {
		t.Fatalf(
			"no monitor target with bounds %v in %v",
			second, sim.overlay.lastMonitorTargets(),
		)
	}

	sim.typeLabel(secondLabel)

	sim.waitMode(domain.ModeIdle)

	secondCenter := image.Point{X: 2880, Y: 540}
	sim.waitFor("cursor on the second monitor", func() bool {
		return sim.cursor.position() == secondCenter
	})

	// Exit must remove the panels.
	sim.waitFor("monitor panels hidden after exit", func() bool {
		return len(sim.overlay.drawnModeNames()) == 0
	})
}

// Mirrored outputs share bounds and get one panel, as move_monitor counts them
// once.
func TestSimulation_MonitorSelectMirror(t *testing.T) {
	cfg := monitorSelectConfig()

	second := image.Rect(1920, 0, 3840, 1080)
	sim := newSimHarnessWithDisplays(t, cfg, nil, []simDisplay{
		{name: mainDisplayName, bounds: simScreen},
		{name: "Mirror", bounds: simScreen},
		{name: secondDisplayName, bounds: second},
	})

	sim.pressHotkey(monitorSelectHotkey)
	sim.waitMode(domain.ModeMonitorSelect)
	sim.waitFor("monitor panels drawn", func() bool {
		return len(sim.overlay.lastMonitorTargets()) > 0
	})

	targets := sim.overlay.lastMonitorTargets()
	if len(targets) != 2 {
		t.Fatalf("drew %d panels %v, want one per distinct display", len(targets), targets)
	}

	if targets[0].Bounds == targets[1].Bounds {
		t.Fatalf("both panels on %v, want the mirror merged", targets[0].Bounds)
	}
}

func TestSimulation_MonitorSelectSharedName(t *testing.T) {
	cfg := monitorSelectConfig()

	const sharedName = "Generic PnP Monitor"

	left := image.Rect(-1600, 0, 0, 2560)
	sim := newSimHarnessWithDisplays(t, cfg, nil, []simDisplay{
		{name: sharedName, bounds: simScreen},
		{name: sharedName, bounds: left},
	})

	sim.pressHotkey(monitorSelectHotkey)
	sim.waitMode(domain.ModeMonitorSelect)

	sim.waitFor("one panel per display", func() bool {
		return len(sim.overlay.lastMonitorTargets()) == 2
	})

	leftLabel := ""

	for _, target := range sim.overlay.lastMonitorTargets() {
		if target.Bounds == left {
			leftLabel = target.Label
		}
	}

	if leftLabel == "" {
		t.Fatalf(
			"no panel on the left display %v in %v",
			left, sim.overlay.lastMonitorTargets(),
		)
	}

	sim.typeLabel(leftLabel)
	sim.waitMode(domain.ModeIdle)

	leftCenter := image.Point{X: -800, Y: 1280}
	sim.waitFor("cursor on the left display", func() bool {
		return sim.cursor.position() == leftCenter
	})
}

func TestSimulation_MonitorNextSharedName(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[moveMonitorHotkey] = []string{moveMonitorBinding}

	const sharedName = "Generic PnP Monitor"

	left := image.Rect(-1600, 0, 0, 2560)
	sim := newSimHarnessWithDisplays(t, cfg, nil, []simDisplay{
		{name: sharedName, bounds: simScreen},
		{name: sharedName, bounds: left},
	})

	sim.pressHotkey(moveMonitorHotkey)

	leftCenter := image.Point{X: -800, Y: 1280}
	sim.waitFor("cursor on the left display", func() bool {
		return sim.cursor.position() == leftCenter
	})

	sim.pressHotkey(moveMonitorHotkey)

	mainCenter := image.Point{
		X: simScreen.Min.X + simScreen.Dx()/2,
		Y: simScreen.Min.Y + simScreen.Dy()/2,
	}
	sim.waitFor("cursor back on the first display", func() bool {
		return sim.cursor.position() == mainCenter
	})
}

// move_monitor cycles in monitor_select's order, top to bottom then left to
// right, not in the order the OS lists the displays. A mirror counts once.
func TestSimulation_MonitorNextSpatialOrder(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[moveMonitorHotkey] = []string{moveMonitorBinding}

	below := image.Rect(0, 1080, 1920, 2160)
	sim := newSimHarnessWithDisplays(t, cfg, nil, []simDisplay{
		{name: mainDisplayName, bounds: simScreen},
		{name: "Below", bounds: below},
		{name: "Mirror", bounds: below},
		{name: secondDisplayName, bounds: image.Rect(1920, 0, 3840, 1080)},
	})

	for _, want := range []image.Point{
		{X: 2880, Y: 540}, // the second display, on the top row
		{X: 960, Y: 1620}, // below
		{X: 960, Y: 540},  // back to the first, past the mirror
	} {
		sim.pressHotkey(moveMonitorHotkey)
		sim.waitFor(fmt.Sprintf("cursor at %v", want), func() bool {
			return sim.cursor.position() == want
		})
	}
}

// move_mouse_relative steps in apparent units, so at 200% it moves twice the
// pixels, as far as the same step on macOS.
func TestSimulation_MoveRelativeScaled(t *testing.T) {
	for _, testCase := range []struct {
		name  string
		scale float64
		want  image.Point
	}{
		{name: "100%", scale: 1, want: image.Point{X: 1010, Y: 520}},
		{name: "200%", scale: 2, want: image.Point{X: 1060, Y: 500}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			sim := newSimHarnessWithDisplays(t, simConfig(), nil, []simDisplay{
				{name: mainDisplayName, bounds: simScreen, scale: testCase.scale},
			})

			if moved := sim.action("move_mouse_relative", "--dx=50", "--dy=-20"); !moved.Success {
				t.Fatalf("move_mouse_relative failed: %s (%s)", moved.Message, moved.Code)
			}

			sim.waitFor(fmt.Sprintf("cursor at %v", testCase.want), func() bool {
				return sim.cursor.position() == testCase.want
			})
		})
	}
}

func TestSimulation_MonitorSelectUnsupported(t *testing.T) {
	sim := newSimHarnessHeadlessOverlay(t, monitorSelectConfig(), []simDisplay{
		{name: mainDisplayName, bounds: simScreen},
		{name: secondDisplayName, bounds: image.Rect(1920, 0, 3840, 1080)},
	})

	sim.pressHotkey(monitorSelectHotkey)
	sim.neverMode(domain.ModeMonitorSelect, 250*time.Millisecond)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
}

func TestSimulation_StickyModifierClick(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{"hints left_click"}

	save := simElement(t, "save", image.Rect(100, 100, 220, 140), "Save")
	sim := newSimHarness(t, cfg, []*element.Element{save})

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	// A quick tap, down then up with no key between, arms sticky Shift.
	sim.press("__modifier_shift_down", "__modifier_shift_up")

	sim.waitFor("sticky indicator drawn", func() bool {
		return sim.overlay.stickyIndicatorDrawCount() > 0
	})

	// Sticky posts Shift physically, so the label key arrives as a Shift chord.
	// Neru strips it for label matching.
	sim.press("Shift+" + strings.ToUpper(sim.overlay.lastHintLabels()[0]))

	sim.waitFor("click recorded", func() bool { return len(sim.ax.recordedClicks()) > 0 })

	click := sim.ax.recordedClicks()[0]
	if !click.modifiers.Has(action.ModShift) {
		t.Fatalf("expected the click to carry the sticky Shift modifier, got %v", click.modifiers)
	}

	if click.point != save.Center() {
		t.Fatalf("click at %v, expected %v", click.point, save.Center())
	}
}

func TestSimulation_StickyModifierScroll(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)

	sim.press("__modifier_ctrl_down", "__modifier_ctrl_up")

	sim.waitFor("sticky indicator drawn", func() bool {
		return sim.overlay.stickyIndicatorDrawCount() > 0
	})

	// Sticky posts ctrl physically, so the scroll key arrives as a ctrl chord
	// that Neru strips for binding lookup.
	sim.press("Ctrl+j")

	sim.waitFor("scroll recorded", func() bool { return len(sim.ax.recordedScrolls()) > 0 })

	if mods := sim.ax.recordedScrollModifiers()[0]; !mods.Has(action.ModCtrl) {
		t.Fatalf("expected the scroll to carry the sticky Ctrl modifier, got %v", mods)
	}
}

func TestSimulation_HeldRepeatScroll(t *testing.T) {
	const (
		repeatDelayMS    = 5
		repeatIntervalMS = 5
		// scrollsAwaited is enough repeats to show the engine is running.
		scrollsAwaited = 4
		// stopSampleWindow is how long the stop check waits between its two
		// samples.
		stopSampleWindow = 100 * time.Millisecond
	)

	cfg := simConfig()
	cfg.HeldRepeat.Enabled = true
	cfg.HeldRepeat.InitialDelay = repeatDelayMS
	cfg.HeldRepeat.Interval = repeatIntervalMS

	sim := newSimHarness(t, cfg, nil)

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)

	// Key down with no release starts the repeat engine.
	sim.press("j")

	// The first scroll comes after the initial delay and later ones each
	// interval. Add that time to the headroom.
	repeatRunUp := repeatDelayMS*time.Millisecond +
		(scrollsAwaited-1)*repeatIntervalMS*time.Millisecond

	sim.waitForWithin(
		simWaitHeadroom+repeatRunUp,
		fmt.Sprintf("held key repeated at least %d scrolls", scrollsAwaited),
		func() bool {
			return len(sim.ax.recordedScrolls()) >= scrollsAwaited
		},
	)

	// Wait for two equal samples a stopSampleWindow apart. The budget allows one
	// sample that catches a scroll sent before the release.
	sim.press("__keyup_j")

	sim.waitForWithin(
		simWaitHeadroom+2*stopSampleWindow,
		"repeat stopped after key release",
		func() bool {
			before := len(sim.ax.recordedScrolls())

			time.Sleep(stopSampleWindow)

			return len(sim.ax.recordedScrolls()) == before
		},
	)

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
}

// sleepingBindingKey is bound only by the journey below and isn't a grid
// label key, so a press runs the binding.
const sleepingBindingKey = "Ctrl+Shift+P"

func TestSimulation_SleepingBindingRepress(t *testing.T) {
	// sleepStep is the binding's duration and settleWindow how long the quiet
	// check samples. Both go on top of the headroom.
	const (
		sleepStep    = 150 * time.Millisecond
		settleWindow = 250 * time.Millisecond
		nudgePixels  = 20
		// movesPerRun is the cursor cost of one run, the relative move and the
		// restore.
		movesPerRun = 2
	)

	cfg := simConfig()
	cfg.Grid.Hotkeys[sleepingBindingKey] = config.StringOrStringArray{
		"action save_cursor_pos",
		"action move_mouse_relative --dx=" + strconv.Itoa(nudgePixels) + " --dy=0",
		"action sleep " + sleepStep.String(),
		"action restore_cursor_pos",
	}

	sim := newSimHarness(t, cfg, nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

	start := sim.cursor.position()
	movesBefore := sim.cursor.moveCount()

	// Two presses back to back. The second comes during the first run's sleep
	// and is dropped.
	sim.press(sleepingBindingKey, sleepingBindingKey)

	sim.waitForWithin(
		simWaitHeadroom+sleepStep,
		"the sequence ran once and put the cursor back where it started",
		func() bool {
			return sim.cursor.moveCount() == movesBefore+movesPerRun &&
				sim.cursor.position().Eq(start)
		},
	)

	movesAfter := sim.cursor.moveCount()

	// Nothing ran after. A second copy would still be sleeping here and would
	// move the cursor again when it woke.
	sim.waitForWithin(
		simWaitHeadroom+2*settleWindow,
		"no second copy ran behind the first",
		func() bool {
			before := sim.cursor.moveCount()

			time.Sleep(settleWindow)

			return sim.cursor.moveCount() == before
		},
	)

	// After the run the binding works again, so the key wasn't stuck.
	sim.press(sleepingBindingKey)

	sim.waitForWithin(
		simWaitHeadroom+sleepStep,
		"the binding ran again once its first run ended",
		func() bool {
			return sim.cursor.moveCount() == movesAfter+movesPerRun &&
				sim.cursor.position().Eq(start)
		},
	)

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
}

func TestSimulation_HeldMotionDiagonal(t *testing.T) {
	// stopSampleWindow is how long the stop check waits between its two
	// samples.
	const stopSampleWindow = 100 * time.Millisecond

	cfg := simConfig()
	cfg.HeldRepeat.Enabled = true

	sim := newSimHarness(t, cfg, nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)

	start := sim.cursor.position()

	// Right and Down are bound to relative mouse movement and together steer one
	// diagonal glide. The repeated Right is OS autorepeat for a held key.
	sim.press("Right")
	sim.press("Down")
	sim.press("Right")

	sim.waitFor("cursor glided down-right", func() bool {
		pos := sim.cursor.position()

		return pos.X > start.X && pos.Y > start.Y
	})

	sim.press("__keyup_Right")
	sim.press("__keyup_Down")

	sim.waitForWithin(
		simWaitHeadroom+2*stopSampleWindow,
		"glide stopped after both keys were released",
		func() bool {
			before := sim.cursor.moveCount()

			time.Sleep(stopSampleWindow)

			return sim.cursor.moveCount() == before
		},
	)

	// A tick can move one axis alone, and a late tick moves at most
	// MaxTickDelta's share of a step. A leaked autorepeat moves a whole step.
	_, step, _ := cfg.HeldRepeat.HeldMotion([]string{config.CmdMoveMouseRight})
	tickShare := heldmotion.MaxTickDelta.Seconds() / cfg.HeldRepeat.Ramp().Interval.Seconds()
	strayTick := int(math.Ceil(float64(step) * tickShare))

	end := sim.cursor.position()
	if drift := (end.X - start.X) - (end.Y - start.Y); drift < -strayTick || drift > strayTick {
		t.Fatalf("diagonal drifted: start %v, end %v", start, end)
	}

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
}

func TestSimulation_HeldMotionGridSelection(t *testing.T) {
	cfg := simConfig()
	cfg.HeldRepeat.Enabled = true

	sim := newSimHarness(t, cfg, nil)

	sim.pressHotkey(recursiveGridHotkey)
	sim.waitMode(domain.ModeRecursiveGrid)

	sim.waitFor("recursive grid drawn", func() bool {
		_, ok := sim.overlay.lastRecursiveGridBounds()

		return ok
	})

	movesBefore := sim.cursor.moveCount()

	// "r" selects the top left cell and centers the cursor on it.
	sim.press("r")

	sim.waitFor("cursor moved onto the selected region", func() bool {
		return sim.cursor.moveCount() > movesBefore
	})

	selected := sim.cursor.position()

	sim.press("Right")

	sim.waitFor("cursor glided right", func() bool {
		return sim.cursor.position().X > selected.X
	})

	sim.press("__keyup_Right")

	sim.press("Shift+L") // left_click

	sim.waitFor("click recorded", func() bool {
		return len(sim.ax.recordedClicks()) >= 1
	})

	got := sim.ax.recordedClicks()[0]
	if got.action != action.TypeLeftClick {
		t.Fatalf("expected a left click, got %+v", got)
	}

	if got.point.Y != selected.Y || got.point.X <= selected.X {
		t.Fatalf("click at %v, expected to the right of the grid selection %v", got.point, selected)
	}

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
}

func TestSimulation_DragJourney(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)

	start := sim.cursor.position()

	sim.press("Shift+I") // left_mouse_down

	sim.waitFor("mouse down recorded", func() bool {
		return len(sim.ax.recordedClicks()) >= 1
	})

	if got := sim.ax.recordedClicks()[0]; got.action != action.TypeLeftMouseDown ||
		got.point != start {
		t.Fatalf("expected left mouse down at %v, got %+v", start, got)
	}

	// Move while held. Down is bound to relative mouse movement.
	sim.press("Down")

	sim.waitFor("cursor dragged downward", func() bool {
		pos := sim.cursor.position()

		return pos.Y > start.Y && pos.X == start.X
	})

	sim.press("Shift+U") // left_mouse_up

	sim.waitFor("mouse up recorded", func() bool {
		return len(sim.ax.recordedClicks()) >= 2
	})

	dragEnd := sim.cursor.position()

	if got := sim.ax.recordedClicks()[1]; got.action != action.TypeLeftMouseUp ||
		got.point != dragEnd {
		t.Fatalf("expected left mouse up at %v, got %+v", dragEnd, got)
	}

	if dragEnd == start {
		t.Fatal("drag must end at a different point than it started")
	}
}

func TestSimulation_ReleaseHeldButtonsOnExit(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)

	sim.press("Shift+I") // left_mouse_down

	sim.waitFor("mouse down recorded", func() bool {
		return len(sim.ax.recordedClicks()) >= 1
	})

	releasesBefore := sim.ax.releaseCount()

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	sim.waitFor("held buttons released on mode exit", func() bool {
		return sim.ax.releaseCount() > releasesBefore
	})
}

// Escape with a modifier held leaves the mode unless the chord is bound.
func TestSimulation_ModifiedEscape(t *testing.T) {
	tests := []struct {
		name  string
		setup func(cfg *config.Config)
		mode  domain.Mode
		check func(t *testing.T, sim *simHarness)
	}{
		{
			name: "ends a drag",
			mode: domain.ModeGrid,
			check: func(t *testing.T, sim *simHarness) {
				t.Helper()

				sim.press("Shift+I")
				sim.waitFor("mouse down recorded", func() bool {
					return len(sim.ax.recordedClicks()) >= 1
				})

				releasesBefore := sim.ax.releaseCount()

				sim.press("Shift+Escape")
				sim.waitMode(domain.ModeIdle)
				sim.waitFor("held button released", func() bool {
					return sim.ax.releaseCount() > releasesBefore
				})
			},
		},
		{
			name: "Ctrl held",
			mode: domain.ModeGrid,
			check: func(t *testing.T, sim *simHarness) {
				t.Helper()

				sim.press("Ctrl+Escape")
				sim.waitMode(domain.ModeIdle)
			},
		},
		{
			name: "a binding wins",
			setup: func(cfg *config.Config) {
				cfg.Grid.Hotkeys["Shift+Escape"] = config.StringOrStringArray{config.CmdRightClick}
			},
			mode: domain.ModeGrid,
			check: func(t *testing.T, sim *simHarness) {
				t.Helper()

				sim.press("Shift+Escape")
				sim.waitFor("right click recorded", func() bool {
					clicks := sim.ax.recordedClicks()

					return len(clicks) == 1 && clicks[0].action == action.TypeRightClick
				})
				sim.neverMode(domain.ModeIdle, 200*time.Millisecond)
			},
		},
		{
			name: "a global chord wins",
			setup: func(cfg *config.Config) {
				cfg.Hotkeys.Bindings["Ctrl+Escape"] = []string{config.CmdRightClick}
			},
			mode: domain.ModeGrid,
			check: func(t *testing.T, sim *simHarness) {
				t.Helper()

				sim.press("Ctrl+Escape")
				sim.waitFor("right click recorded", func() bool {
					clicks := sim.ax.recordedClicks()

					return len(clicks) == 1 && clicks[0].action == action.TypeRightClick
				})
				sim.neverMode(domain.ModeIdle, 200*time.Millisecond)
			},
		},
		{
			name: "held repeat",
			setup: func(cfg *config.Config) {
				cfg.HeldRepeat.Enabled = true
				cfg.HeldRepeat.InitialDelay = 5
				cfg.HeldRepeat.Interval = 5
				cfg.Grid.Hotkeys[config.KeyDisplayEscape] = config.StringOrStringArray{
					"action scroll_down",
				}
			},
			mode: domain.ModeGrid,
			check: func(t *testing.T, sim *simHarness) {
				t.Helper()

				sim.press("Shift+Escape")
				sim.waitFor("held Escape repeated", func() bool {
					return len(sim.ax.recordedScrolls()) >= 3
				})

				sim.press("__keyup_Escape")
				sim.waitFor("repeat stopped after key release", func() bool {
					before := len(sim.ax.recordedScrolls())

					time.Sleep(50 * time.Millisecond)

					return len(sim.ax.recordedScrolls()) == before
				})
			},
		},
		{
			name: "Escape disabled",
			setup: func(cfg *config.Config) {
				cfg.Grid.Hotkeys[config.KeyDisplayEscape] = config.StringOrStringArray{
					config.DisabledSentinel,
				}
			},
			mode: domain.ModeGrid,
			check: func(t *testing.T, sim *simHarness) {
				t.Helper()

				sim.press("Shift+Escape")
				sim.neverMode(domain.ModeIdle, 200*time.Millisecond)
			},
		},
		{
			name: "vim",
			mode: domain.ModeVim,
			check: func(t *testing.T, sim *simHarness) {
				t.Helper()

				sim.press("Shift+Escape")
				sim.waitMode(domain.ModeIdle)
			},
		},
		{
			name: "vim typing",
			mode: domain.ModeVim,
			check: func(t *testing.T, sim *simHarness) {
				t.Helper()

				sim.press("0", "w", "c", "i", "w")
				vimFrameShows(sim, "typing into the app", func(f ports.VimFrame) bool {
					return f.Status.Mode == vimInsertMode
				})

				sim.press("Shift+Escape")
				vimFrameShows(sim, "back in normal mode", func(f ports.VimFrame) bool {
					return f.Status.Mode == vimNormalMode
				})
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var sim *simHarness

			hotkey := gridHotkey
			if test.mode == domain.ModeVim {
				hotkey = vimHotkey
				sim = vimHarness(t, map[string]image.Rectangle{
					vimWordFile: image.Rect(100, 100, 160, 130),
					vimWordEdit: image.Rect(200, 100, 260, 130),
				})
			} else {
				cfg := simConfig()
				if test.setup != nil {
					test.setup(cfg)
				}

				sim = newSimHarness(t, cfg, nil)
			}

			sim.pressHotkey(hotkey)
			sim.waitMode(test.mode)

			test.check(t, sim)
		})
	}
}

// TestSimulation_ModeSwitchKeyboard is the test for a Linux
// regression. Switching from scroll to recursive grid released the keyboard
// until the new mode drew, and grid keys went to the focused app. No disable
// may reach the tap between the two activations.
func TestSimulation_ModeSwitchKeyboard(t *testing.T) {
	sim := newSimHarness(t, simConfig(), threeButtons(t))

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)
	sim.waitFor("the mode taking keystrokes", sim.tap.IsEnabled)

	// Record from here. The calls on the way into scroll don't count.
	var (
		releasedMu sync.Mutex
		released   bool
	)

	sim.tap.SetOnCall(func(label string) {
		if label != "disable" {
			return
		}

		releasedMu.Lock()
		defer releasedMu.Unlock()

		released = true
	})

	// Every mode to mode pair shares the exit, so walk the non scroll pairs too.
	for _, step := range []struct {
		hotkey string
		mode   domain.Mode
	}{
		{recursiveGridHotkey, domain.ModeRecursiveGrid},
		{gridHotkey, domain.ModeGrid},
		{hintsHotkey, domain.ModeHints},
	} {
		sim.pressHotkey(step.hotkey)
		sim.waitMode(step.mode)

		releasedMu.Lock()
		dropped := released
		releasedMu.Unlock()

		if dropped {
			t.Fatalf(
				"the keyboard was released on the way into %s: "+
					"everything typed in that window reaches the focused application instead of Neru",
				domain.ModeString(step.mode),
			)
		}

		if !sim.tap.IsEnabled() {
			t.Fatalf("%s is active with no keyboard capture", domain.ModeString(step.mode))
		}
	}
}

// TestSimulation_KeyDuringModeSwitch depends on activation holding h.mu
// through the overlay draw, the lock HandleKeyPress takes. press() calls
// HandleKeyPress directly, so this tests delivery only (capture is
// TestSimulation_ModeSwitchKeyboard). A key the tap reads before activation
// takes h.mu still goes to the old mode. See exitModeForTransition.
func TestSimulation_KeyDuringModeSwitch(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)
	sim.waitFor("the mode taking keystrokes", sim.tap.IsEnabled)

	var (
		activationParked = make(chan struct{})
		releaseGate      = make(chan struct{})
		parkOnce         sync.Once
	)

	sim.overlay.setShowFrameGate(func(frame ports.Frame) {
		if _, isRecursiveGrid := frame.(ports.RecursiveGridFrame); !isRecursiveGrid {
			return
		}

		parkOnce.Do(func() {
			close(activationParked)
			<-releaseGate
		})
	})

	go sim.pressHotkey(recursiveGridHotkey)

	<-activationParked

	// The activation holds h.mu in the draw, and this press waits for recursive
	// grid. "r" is the top left cell of the default 3x3 layout.
	keyDelivered := make(chan struct{})

	go func() {
		defer close(keyDelivered)

		sim.press("r")
	}()

	// Give scroll time to wrongly handle the press before the activation
	// finishes.
	time.Sleep(simPollInterval)
	close(releaseGate)

	sim.waitMode(domain.ModeRecursiveGrid)
	<-keyDelivered

	sim.overlay.setShowFrameGate(nil)

	topLeftThird := image.Rect(0, 0, simScreen.Dx()/3+1, simScreen.Dy()/3+1)
	sim.waitFor("the key pressed mid-switch zoomed the new mode's grid", func() bool {
		bounds, ok := sim.overlay.lastRecursiveGridBounds()

		return ok && bounds.In(topLeftThird)
	})
}

// TestSimulation_AbandonedModeSwitch opens hints from grid on a screen with
// nothing clickable. Hints give up after the exit kept the capture, and idle
// must release the keyboard.
func TestSimulation_AbandonedModeSwitch(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("the mode taking keystrokes", sim.tap.IsEnabled)

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeIdle)

	sim.waitFor("the keyboard given back", func() bool { return !sim.tap.IsEnabled() })
}

// TestSimulation_ThemeChangeOverlay tests the redraw. The colors
// are tested in TestStyleResolver_RefreshNewTheme.
func TestSimulation_ThemeChangeOverlay(t *testing.T) {
	sim := newSimHarness(t, simConfig(), threeButtons(t))

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	refreshesBefore := sim.overlay.styleRefreshCount()
	drawsBeforeThemeChange := sim.overlay.hintDrawCount()

	sim.switchToDarkMode()

	sim.waitFor("hints redrawn after the theme change", func() bool {
		return sim.overlay.hintDrawCount() > drawsBeforeThemeChange
	})

	if got := sim.overlay.styleRefreshCount(); got <= refreshesBefore {
		t.Errorf(
			"the overlay was asked to re-resolve its styles %d times, was %d before the theme change; it kept the old appearance",
			got,
			refreshesBefore,
		)
	}

	if !sim.overlay.isVisible() {
		t.Error("the overlay was hidden by the theme change")
	}

	if got := sim.app.CurrentMode(); got != domain.ModeHints {
		t.Errorf("mode after the theme change = %v, want hints", got)
	}
}

func TestSimulation_ConfigReloadOverlay(t *testing.T) {
	sim := newSimHarness(t, simConfig(), threeButtons(t))

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	const reloadedTextColor = "#ABCDEF"

	configPath := filepath.Join(t.TempDir(), "config.toml")

	writeErr := os.WriteFile(configPath, fmt.Appendf(nil, `
[hotkeys]
%q = "hints"

[hints.ui]
text_color = %q
`, hintsHotkey, reloadedTextColor), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to write the reloaded config: %v", writeErr)
	}

	reloadErr := sim.app.ReloadConfig(context.Background(), configPath)
	if reloadErr != nil {
		t.Fatalf("ReloadConfig() error = %v", reloadErr)
	}

	applied, reached := sim.overlay.lastAppliedConfig()
	if !reached {
		t.Fatal("the reload never reached the overlay")
	}

	if applied.Hints.UI.TextColor.Light != reloadedTextColor {
		t.Errorf("the overlay was handed hint text color %q, want %q",
			applied.Hints.UI.TextColor.Light, reloadedTextColor)
	}

	drawsBeforeReactivation := sim.overlay.hintDrawCount()

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints redrawn after the reload", func() bool {
		return sim.overlay.hintDrawCount() > drawsBeforeReactivation
	})
}

func TestSimulation_ConfigReloadEnablesHints(t *testing.T) {
	writeConfig := func(t *testing.T, enabled bool) string {
		t.Helper()

		configPath := filepath.Join(t.TempDir(), "config.toml")

		writeErr := os.WriteFile(configPath, fmt.Appendf(nil, `
[hotkeys]
%q = "hints"

[hints]
enabled = %t
`, hintsHotkey, enabled), 0o600)
		if writeErr != nil {
			t.Fatalf("failed to write the reloaded config: %v", writeErr)
		}

		return configPath
	}

	tests := []struct {
		name            string
		enabledAtLaunch bool
		reloads         []bool
	}{
		{name: "disabled at launch", enabledAtLaunch: false, reloads: []bool{true}},
		{
			name:            "disabled by a reload, then enabled again",
			enabledAtLaunch: true,
			reloads:         []bool{false, true},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := simConfig()
			cfg.Hints.Enabled = test.enabledAtLaunch

			sim := newSimHarness(t, cfg, threeButtons(t))

			for _, enabled := range test.reloads {
				reloadErr := sim.app.ReloadConfig(context.Background(), writeConfig(t, enabled))
				if reloadErr != nil {
					t.Fatalf("ReloadConfig(enabled = %t) error = %v", enabled, reloadErr)
				}
			}

			sim.pressHotkey(hintsHotkey)
			sim.waitMode(domain.ModeHints)
			sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })
		})
	}
}

// TestSimulation_HintsNarrowingNoShow tests a rule from ADR
// 0003. On macOS a show queues window level, collection behavior and ordering
// work on the main thread.
func TestSimulation_HintsNarrowingNoShow(t *testing.T) {
	elements := manyButtons(t, 12)
	sim := newSimHarness(t, simConfig(), elements)

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	labels := sim.overlay.lastHintLabels()

	prefix := ""

	for _, candidate := range labels {
		if len(candidate) >= 2 {
			prefix = strings.ToLower(candidate[:1])

			break
		}
	}

	if prefix == "" {
		t.Fatalf("expected a multi-character label for %d elements, got %v", len(elements), labels)
	}

	showsAfterActivation := sim.overlay.showCount()
	if showsAfterActivation == 0 {
		t.Fatal("entering hints never put the overlay on screen")
	}

	drawsBefore := sim.overlay.hintDrawCount()

	sim.press(prefix)

	if got := len(sim.overlay.lastHintLabels()); got == 0 || got >= len(elements) {
		t.Fatalf("labels on screen after the narrowing key returned = %d, want between 1 and %d",
			got, len(elements)-1)
	}

	if got := sim.overlay.hintDrawCount(); got <= drawsBefore {
		t.Fatalf("hint draws after narrowing = %d, want more than %d", got, drawsBefore)
	}

	if got := sim.overlay.showCount(); got != showsAfterActivation {
		t.Errorf(
			"overlay shown %d times after narrowing, want %d: a keystroke is paying for the window sequence",
			got,
			showsAfterActivation,
		)
	}
}

func TestSimulation_ModeTransitionOneDrawn(t *testing.T) {
	cfg := monitorSelectConfig()
	cfg.Hotkeys.Bindings[recursiveGridHotkey] = []string{"recursive_grid"}

	sim := newSimHarnessWithDisplays(t, cfg, threeButtons(t), []simDisplay{
		{name: mainDisplayName, bounds: simScreen},
		{name: secondDisplayName, bounds: image.Rect(1920, 0, 3840, 1080)},
	})

	transitions := []struct {
		hotkey string
		mode   domain.Mode
	}{
		{gridHotkey, domain.ModeGrid},
		{hintsHotkey, domain.ModeHints},
		{recursiveGridHotkey, domain.ModeRecursiveGrid},
		{monitorSelectHotkey, domain.ModeMonitorSelect},
		{gridHotkey, domain.ModeGrid},
	}

	for _, transition := range transitions {
		drawn := domain.ModeString(transition.mode)

		sim.pressHotkey(transition.hotkey)
		sim.waitMode(transition.mode)

		sim.waitFor(drawn+" on screen", func() bool {
			names := sim.overlay.drawnModeNames()

			return len(names) == 1 && names[0] == drawn
		})
	}
}

// TestSimulation_MonitorSelectToScroll tests the one transition without the
// common cleanup. The monitor picker draws on separate panels that clearing
// the shared surface leaves up.
func TestSimulation_MonitorSelectToScroll(t *testing.T) {
	sim := newSimHarnessWithDisplays(t, monitorSelectConfig(), nil, []simDisplay{
		{name: mainDisplayName, bounds: simScreen},
		{name: secondDisplayName, bounds: image.Rect(1920, 0, 3840, 1080)},
	})

	sim.pressHotkey(monitorSelectHotkey)
	sim.waitMode(domain.ModeMonitorSelect)
	sim.waitFor("monitor panels drawn", func() bool {
		return len(sim.overlay.drawnModeNames()) == 1
	})

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)

	sim.waitFor("nothing left on screen", func() bool {
		return len(sim.overlay.drawnModeNames()) == 0
	})
}

// moveMonitorHotkey runs the move monitor action and opens no mode.
const moveMonitorHotkey = "Primary+Shift+N"

// moveMonitorBinding is the step moveMonitorHotkey is bound to.
const moveMonitorBinding = "action move_monitor"

func TestSimulation_MonitorMoveRedraws(t *testing.T) {
	cfg := simConfig()
	cfg.Grid.MaxLabelLength = 2
	cfg.Hotkeys.Bindings[moveMonitorHotkey] = []string{
		"action move_monitor --name " + secondDisplayName,
	}

	second := image.Rect(1920, 0, 3840, 1080)
	sim := newSimHarnessWithDisplays(t, cfg, nil, []simDisplay{
		{name: mainDisplayName, bounds: simScreen},
		{name: secondDisplayName, bounds: second},
	})

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid on screen", func() bool {
		return sim.overlay.isVisible() && len(sim.overlay.drawnModeNames()) == 1
	})

	sim.pressHotkey(moveMonitorHotkey)

	secondCenter := image.Point{X: 2880, Y: 540}
	sim.waitFor("cursor on the second display", func() bool {
		return sim.cursor.position() == secondCenter
	})

	sim.waitFor("grid back on screen after the move", func() bool {
		names := sim.overlay.drawnModeNames()

		return sim.overlay.isVisible() &&
			len(names) == 1 &&
			names[0] == domain.ModeString(domain.ModeGrid)
	})

	if sim.app.CurrentMode() != domain.ModeGrid {
		t.Fatalf("mode after monitor move = %v, want grid", sim.app.CurrentMode())
	}

	if got := sim.overlay.lastGrid().MaxLabelLength(); got != cfg.Grid.MaxLabelLength {
		t.Errorf("grid label limit after monitor move = %d, want %d", got, cfg.Grid.MaxLabelLength)
	}
}

func TestSimulation_MonitorMoveCaptureHints(t *testing.T) {
	const contourHintsHotkey = "Primary+Shift+O"

	cfg := simConfig()
	cfg.Hotkeys.Bindings[contourHintsHotkey] = []string{"hints --strategy contour"}
	cfg.Hotkeys.Bindings[moveMonitorHotkey] = []string{
		"action move_monitor --name " + secondDisplayName,
	}

	second := image.Rect(1920, 0, 3840, 1080)
	sim := newSimHarnessWithDisplays(t, cfg, nil, []simDisplay{
		{name: mainDisplayName, bounds: simScreen},
		{name: secondDisplayName, bounds: second},
	})

	sim.desktop.focusWindow(image.Rect(100, 100, 900, 700))

	sim.pressHotkey(contourHintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn on the first display", func() bool {
		screen, drawn := sim.overlay.lastHintScreen()

		return drawn && screen == simScreen
	})

	sim.pressHotkey(moveMonitorHotkey)

	sim.waitFor("hints drawn on the second display", func() bool {
		screen, drawn := sim.overlay.lastHintScreen()

		return drawn && screen == second
	})

	if got := sim.app.CurrentMode(); got != domain.ModeHints {
		t.Fatalf("mode after the monitor move = %v, want hints", got)
	}
}

// TestSimulation_CaptureExcludesOldLabels runs with and without Neru's windows
// in the capture. On Linux and Windows they are in it, so the old labels come
// down before the scan. On macOS they stay up.
func TestSimulation_CaptureExcludesOldLabels(t *testing.T) {
	const contourHintsHotkey = "Primary+Shift+O"

	for _, testCase := range []struct {
		name               string
		excludesOwnWindows bool
		wantLabelsInFrame  bool
	}{
		{name: "capture includes Neru's windows", excludesOwnWindows: false, wantLabelsInFrame: false},
		{name: "capture leaves Neru out", excludesOwnWindows: true, wantLabelsInFrame: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := simConfig()
			cfg.Hotkeys.Bindings[contourHintsHotkey] = []string{"hints --strategy contour"}

			sim := newSimHarness(t, cfg, nil)
			sim.vision.ExcludesOwnWindows = testCase.excludesOwnWindows

			sim.desktop.focusWindow(image.Rect(100, 100, 900, 700))

			sim.pressHotkey(contourHintsHotkey)
			sim.waitMode(domain.ModeHints)
			sim.waitFor(
				"the first labels drawn",
				func() bool { return sim.overlay.hintDrawCount() >= 1 },
			)

			sim.pressHotkey(contourHintsHotkey)
			sim.waitFor(
				"the refresh scan",
				func() bool { return len(sim.vision.onScreenAtCaptures()) >= 2 },
			)

			refresh := sim.vision.onScreenAtCaptures()[1]
			if got := slices.Contains(
				refresh,
				domain.ModeNameHints,
			); got != testCase.wantLabelsInFrame {
				t.Errorf(
					"hint labels on screen during the refresh capture = %t, want %t (on screen: %v)",
					got,
					testCase.wantLabelsInFrame,
					refresh,
				)
			}

			sim.waitFor(
				"the refreshed labels drawn",
				func() bool { return sim.overlay.hintDrawCount() >= 2 },
			)
		})
	}
}

func TestSimulation_MissionControlReload(t *testing.T) {
	sim := newSimHarness(t, simConfig(), threeButtons(t))

	for _, detect := range []bool{true, false} {
		configPath := filepath.Join(t.TempDir(), "config.toml")

		writeErr := os.WriteFile(configPath, fmt.Appendf(nil, `
[hints]
include_dock_hints = true
detect_mission_control = %t

[hotkeys]
%q = "hints"
`, detect, hintsHotkey), 0o600)
		if writeErr != nil {
			t.Fatalf("failed to write the reloaded config: %v", writeErr)
		}

		reloadErr := sim.app.ReloadConfig(context.Background(), configPath)
		if reloadErr != nil {
			t.Fatalf("ReloadConfig() error = %v", reloadErr)
		}

		assertMissionControlDetection(t, sim, detect, "reloading")

		setErr := sim.app.SetConfigField(context.Background(),
			"hints.detect_mission_control", strconv.FormatBool(!detect))
		if setErr != nil {
			t.Fatalf("SetConfigField() error = %v", setErr)
		}

		assertMissionControlDetection(t, sim, !detect, "setting")
	}
}

func assertMissionControlDetection(t *testing.T, sim *simHarness, want bool, how string) {
	t.Helper()

	if got := sim.watcher.MCDetectionEnabled(); got != want {
		t.Errorf("watcher detection after %s detect_mission_control = %t is %t", how, want, got)
	}

	if got := sim.ax.missionControlDetection(); got != want {
		t.Errorf("hint scan detection after %s detect_mission_control = %t is %t", how, want, got)
	}
}

func TestSimulation_ScreenChangeIdle(t *testing.T) {
	sim := newSimHarness(t, simConfig(), threeButtons(t))

	if sim.app.CurrentMode() != domain.ModeIdle {
		t.Fatalf("the app started in mode %v, want idle", sim.app.CurrentMode())
	}

	showsBefore := sim.overlay.showCount()

	sim.changeScreen(simDisplayResized())

	if sim.overlay.isVisible() {
		t.Error("the screen change put the overlay on screen while the app was idle")
	}

	if drawn := sim.overlay.drawnModeNames(); len(drawn) != 0 {
		t.Errorf("the screen change drew %v while the app was idle, want nothing", drawn)
	}

	if got := sim.overlay.showCount(); got != showsBefore {
		t.Errorf("overlay shows = %d after an idle screen change, want %d", got, showsBefore)
	}

	if got := sim.app.CurrentMode(); got != domain.ModeIdle {
		t.Errorf("mode after an idle screen change = %v, want idle", got)
	}
}

func TestSimulation_ScreenChangeHints(t *testing.T) {
	sim := newSimHarness(t, simConfig(), threeButtons(t))

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	if got := len(sim.overlay.lastHintLabels()); got != 3 {
		t.Fatalf("hints drawn for %d elements before the screen change, want 3", got)
	}

	drawsBefore := sim.overlay.hintDrawCount()
	cursorBefore := sim.cursor.position()
	movesBefore := sim.cursor.moveCount()

	// The display change moved the windows. One of the three buttons is gone.
	sim.ax.setElements([]*element.Element{
		simElement(t, "save", image.Rect(100, 100, 220, 140), "Save"),
		simElement(t, "cancel", image.Rect(300, 100, 420, 140), "Cancel"),
	})

	sim.changeScreen(simDisplayResized())

	sim.waitFor("hints redrawn after the screen change", func() bool {
		return sim.overlay.hintDrawCount() > drawsBefore
	})

	if got := len(sim.overlay.lastHintLabels()); got != 2 {
		t.Errorf(
			"hints drawn for %d elements after the screen change, want 2: the collection was not regenerated",
			got,
		)
	}

	screen, drawn := sim.overlay.lastHintScreen()
	if !drawn || screen != simScreenResized {
		t.Errorf("hints drawn against screen %v (drawn = %v), want %v",
			screen, drawn, simScreenResized)
	}

	if !sim.overlay.isVisible() {
		t.Error("the screen change left the hints overlay off the screen")
	}

	// A display change must leave the pointer where the user put it.
	if got := sim.cursor.moveCount(); got != movesBefore {
		t.Errorf(
			"the cursor was moved %d times by the screen change, from %v to %v; it must stay where the user left it",
			got-movesBefore,
			cursorBefore,
			sim.cursor.position(),
		)
	}

	if got := sim.app.CurrentMode(); got != domain.ModeHints {
		t.Errorf("mode after the screen change = %v, want hints", got)
	}
}

func TestSimulation_ScreenChangeGrid(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

	if got, want := sim.overlay.lastGrid().Bounds(), localBounds(simScreen); got != want {
		t.Fatalf("grid drawn over %v before the screen change, want %v", got, want)
	}

	sim.press("`") // stop the cursor following the selection

	cells := sim.overlay.lastGrid().Cells()
	if len(cells) == 0 {
		t.Fatal("grid drawn with zero cells")
	}

	sim.typeLabel(cells[len(cells)/2].Coordinate())

	sim.waitFor("the selection is on screen", func() bool {
		pointer, drawn := sim.overlay.lastGridPointer()

		return drawn && pointer.Visible
	})

	drawsBefore := sim.overlay.gridDrawCount()

	sim.changeScreen(simDisplayResized())

	sim.waitFor("grid redrawn after the screen change", func() bool {
		return sim.overlay.gridDrawCount() > drawsBefore
	})

	if got, want := sim.overlay.lastGrid().Bounds(), localBounds(simScreenResized); got != want {
		t.Errorf("grid drawn over %v after the screen change, want %v: it was not rebuilt",
			got, want)
	}

	if pointer, _ := sim.overlay.lastGridPointer(); pointer.Visible {
		t.Errorf(
			"the selection at %v survived the screen change; it points at a place on a display that is gone",
			pointer.Position,
		)
	}

	if !sim.overlay.isVisible() {
		t.Error("the screen change left the grid off the screen")
	}

	if got := sim.app.CurrentMode(); got != domain.ModeGrid {
		t.Errorf("mode after the screen change = %v, want grid", got)
	}
}

func TestSimulation_ScreenChangeZoom(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(recursiveGridHotkey)
	sim.waitMode(domain.ModeRecursiveGrid)
	sim.waitFor("recursive grid drawn", func() bool {
		_, ok := sim.overlay.lastRecursiveGridBounds()

		return ok
	})

	// "r" is the top left cell of the default 3x3 layout.
	sim.press("r")

	topLeftThird := image.Rect(0, 0, simScreen.Dx()/3+1, simScreen.Dy()/3+1)
	sim.waitFor("grid zoomed into the top-left cell", func() bool {
		bounds, ok := sim.overlay.lastRecursiveGridBounds()

		return ok && bounds.In(topLeftThird)
	})

	zoomed, _ := sim.overlay.lastRecursiveGridBounds()
	drawsBefore := sim.overlay.recursiveGridDrawCount()

	sim.changeScreen(simDisplayResized())

	sim.waitFor("recursive grid redrawn after the screen change", func() bool {
		return sim.overlay.recursiveGridDrawCount() > drawsBefore
	})

	remapped, drawn := sim.overlay.lastRecursiveGridBounds()
	if !drawn {
		t.Fatal("the recursive grid was never drawn")
	}

	if remapped.Empty() {
		t.Fatalf("the zoomed region collapsed to %v; there is nothing left to pick from", remapped)
	}

	// Same fraction of the display on both axes, within a pixel of rounding.
	expected := image.Rect(
		scaleAxis(zoomed.Min.X, simScreen.Dx(), simScreenResized.Dx()),
		scaleAxis(zoomed.Min.Y, simScreen.Dy(), simScreenResized.Dy()),
		scaleAxis(zoomed.Max.X, simScreen.Dx(), simScreenResized.Dx()),
		scaleAxis(zoomed.Max.Y, simScreen.Dy(), simScreenResized.Dy()),
	)

	if !boundsWithin(remapped, expected, 1) {
		t.Errorf(
			"the region zoomed to %v on a %v screen came back as %v on a %v one, want about %v",
			zoomed, localBounds(simScreen), remapped, localBounds(simScreenResized), expected,
		)
	}

	if !sim.overlay.isVisible() {
		t.Error("the screen change left the recursive grid off the screen")
	}

	if got := sim.app.CurrentMode(); got != domain.ModeRecursiveGrid {
		t.Errorf("mode after the screen change = %v, want recursive grid", got)
	}
}

func TestSimulation_ScreenChangeEmpty(t *testing.T) {
	sim := newSimHarness(t, simConfig(), threeButtons(t))

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints on screen", func() bool {
		return sim.overlay.hintDrawCount() > 0 && sim.overlay.isVisible()
	})

	// The window the hints belonged to went with the display.
	sim.ax.setElements(nil)

	sim.changeScreen(simDisplayResized())

	sim.waitMode(domain.ModeIdle)

	sim.waitFor("the overlay came down with the mode", func() bool {
		return !sim.overlay.isVisible() && len(sim.overlay.drawnModeNames()) == 0
	})

	// The app still works. A mode that needs no elements still activates.
	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
}

// The four journeys below change the display while the mode is inactive.
// Each activation reads the current arrangement. Scroll is left out since it
// draws no Frame.

func TestSimulation_GridChangedDisplay(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

	if got, want := sim.overlay.lastGrid().Bounds(), localBounds(simScreen); got != want {
		t.Fatalf("grid drawn over %v before the display change, want %v", got, want)
	}

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	drawsBefore := sim.overlay.gridDrawCount()

	sim.changeScreen(simDisplayResized())

	// Off screen, the change draws nothing. Activation does the rebuild.
	if got := sim.overlay.gridDrawCount(); got != drawsBefore {
		t.Errorf("the grid was drawn %d times by a display change it was not open for",
			got-drawsBefore)
	}

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn again", func() bool {
		return sim.overlay.gridDrawCount() > drawsBefore
	})

	if got, want := sim.overlay.lastGrid().Bounds(), localBounds(simScreenResized); got != want {
		t.Errorf(
			"the grid came back over %v, want %v: it was built for the display that is gone",
			got, want,
		)
	}

	if !sim.overlay.isVisible() {
		t.Error("the grid was rebuilt but never put on screen")
	}
}

func TestSimulation_HintsChangedDisplay(t *testing.T) {
	sim := newSimHarness(t, simConfig(), threeButtons(t))

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	if got := len(sim.overlay.lastHintLabels()); got != 3 {
		t.Fatalf("hints drawn for %d elements before the display change, want 3", got)
	}

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	drawsBefore := sim.overlay.hintDrawCount()

	// The display change moved the windows. One of the three buttons is gone.
	sim.ax.setElements([]*element.Element{
		simElement(t, "save", image.Rect(100, 100, 220, 140), "Save"),
		simElement(t, "cancel", image.Rect(300, 100, 420, 140), "Cancel"),
	})

	sim.changeScreen(simDisplayResized())

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("hints drawn again", func() bool {
		return sim.overlay.hintDrawCount() > drawsBefore
	})

	if got := len(sim.overlay.lastHintLabels()); got != 2 {
		t.Errorf(
			"hints came back with %d labels, want 2: the collection was not regenerated",
			got,
		)
	}

	screen, drawn := sim.overlay.lastHintScreen()
	if !drawn || screen != simScreenResized {
		t.Errorf("hints came back drawn against screen %v (drawn = %v), want %v",
			screen, drawn, simScreenResized)
	}

	if !sim.overlay.isVisible() {
		t.Error("hints were regenerated but never put on screen")
	}
}

// TestSimulation_RecursiveGridComesBackOnTheDisplayThatChangedWhileItWasInactive
// expects the whole new display. Only a region left open across the change is
// kept (TestSimulation_ScreenChangeZoom).
func TestSimulation_RecursiveGridComesBackOnTheDisplayThatChangedWhileItWasInactive(
	t *testing.T,
) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(recursiveGridHotkey)
	sim.waitMode(domain.ModeRecursiveGrid)
	sim.waitFor("recursive grid drawn", func() bool {
		_, ok := sim.overlay.lastRecursiveGridBounds()

		return ok
	})

	// "r" is the top left cell of the default 3x3 layout. The user narrowed once
	// before leaving.
	sim.press("r")

	topLeftThird := image.Rect(0, 0, simScreen.Dx()/3+1, simScreen.Dy()/3+1)
	sim.waitFor("grid zoomed into the top-left cell", func() bool {
		bounds, ok := sim.overlay.lastRecursiveGridBounds()

		return ok && bounds.In(topLeftThird)
	})

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	drawsBefore := sim.overlay.recursiveGridDrawCount()

	sim.changeScreen(simDisplayResized())

	sim.pressHotkey(recursiveGridHotkey)
	sim.waitMode(domain.ModeRecursiveGrid)
	sim.waitFor("recursive grid drawn again", func() bool {
		return sim.overlay.recursiveGridDrawCount() > drawsBefore
	})

	bounds, drawn := sim.overlay.lastRecursiveGridBounds()
	if !drawn {
		t.Fatal("the recursive grid was never drawn")
	}

	if want := localBounds(simScreenResized); bounds != want {
		t.Errorf(
			"the recursive grid came back over %v, want %v: the whole of the display as it now is",
			bounds, want,
		)
	}

	if !sim.overlay.isVisible() {
		t.Error("the recursive grid was rebuilt but never put on screen")
	}
}

func TestSimulation_MonitorSelectComesBackOnTheDisplaysThatChangedWhileItWasInactive(
	t *testing.T,
) {
	second := image.Rect(1920, 0, 3840, 1080)
	sim := newSimHarnessWithDisplays(t, monitorSelectConfig(), nil, []simDisplay{
		{name: mainDisplayName, bounds: simScreen},
		{name: secondDisplayName, bounds: second},
	})

	sim.pressHotkey(monitorSelectHotkey)
	sim.waitMode(domain.ModeMonitorSelect)
	sim.waitFor("monitor panels drawn", func() bool {
		return len(sim.overlay.lastMonitorTargets()) == 2
	})

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	drawsBefore := sim.overlay.monitorDrawCount()

	// The second display came back at a new resolution while the picker was
	// closed.
	rearranged := image.Rect(1920, 0, 3200, 900)
	sim.changeScreen(
		simDisplay{name: mainDisplayName, bounds: simScreen},
		simDisplay{name: secondDisplayName, bounds: rearranged},
	)

	sim.pressHotkey(monitorSelectHotkey)
	sim.waitMode(domain.ModeMonitorSelect)
	sim.waitFor("monitor panels drawn again", func() bool {
		return sim.overlay.monitorDrawCount() > drawsBefore
	})

	targets := sim.overlay.lastMonitorTargets()
	if len(targets) != 2 {
		t.Fatalf("the picker came back with %d panels, want 2", len(targets))
	}

	// Check both displays by bounds. A count of two would pass with the
	// rearranged display drawn twice.
	drawnFor := make(map[image.Rectangle]bool, len(targets))
	for _, target := range targets {
		drawnFor[target.Bounds] = true
	}

	for _, want := range []image.Rectangle{simScreen, rearranged} {
		if !drawnFor[want] {
			t.Errorf("no panel for the display at %v in %v", want, targets)
		}
	}

	if drawnFor[second] {
		t.Errorf(
			"the picker came back with a panel for %v, the display's bounds before the change",
			second,
		)
	}
}

func TestSimulation_ThemeChangeMonitorSelect(t *testing.T) {
	sim := newSimHarnessWithDisplays(t, monitorSelectConfig(), nil, []simDisplay{
		{name: mainDisplayName, bounds: simScreen},
		{name: secondDisplayName, bounds: image.Rect(1920, 0, 3840, 1080)},
	})

	sim.pressHotkey(monitorSelectHotkey)
	sim.waitMode(domain.ModeMonitorSelect)
	sim.waitFor("monitor panels drawn", func() bool {
		return len(sim.overlay.lastMonitorTargets()) == 2
	})

	drawsBefore := sim.overlay.monitorDrawCount()

	sim.switchToDarkMode()

	sim.waitFor("the monitor picker redrawn after the theme change", func() bool {
		return sim.overlay.monitorDrawCount() > drawsBefore
	})

	if got := len(sim.overlay.lastMonitorTargets()); got != 2 {
		t.Errorf("the picker came back with %d panels, want 2", got)
	}

	if got := sim.app.CurrentMode(); got != domain.ModeMonitorSelect {
		t.Errorf("mode after the theme change = %v, want monitor select", got)
	}
}

// TestSimulation_KeystrokeFocusedApp tests ADR 0005. On macOS that
// question is a message to another app, which can hang while the handler holds
// the key lock.
func TestSimulation_KeystrokeFocusedApp(t *testing.T) {
	tests := []struct {
		name string
		cfg  func() *config.Config
		want int
	}{
		{
			name: "mode declares per-app overrides",
			cfg: func() *config.Config {
				cfg := simConfig()
				cfg.Grid.AppConfigs = []config.AppConfig{
					perAppHotkeyOverride(
						simFixtureBundleID,
						unpressedOverrideKey,
						"action left_click",
					),
				}

				return cfg
			},
			want: 0,
		},
		{
			name: "mode declares none",
			cfg:  simConfig,
			want: 0,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			sim := newSimHarness(t, testCase.cfg(), nil)

			sim.pressHotkey(gridHotkey)
			sim.waitMode(domain.ModeGrid)
			sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

			// Entering the mode may ask once while it resolves the keymap. Wait for
			// the event tap too, so the count starts after activation.
			sim.waitFor("the mode taking keystrokes", sim.tap.IsEnabled)

			queriesBefore := sim.ax.focusedAppQueryCount()

			sim.press(firstGridLabelKey(sim))

			sim.waitFor("grid narrowed to what was typed", func() bool {
				prefix, narrowed := sim.overlay.lastMatchPrefix()

				return narrowed && prefix != ""
			})

			if got := sim.ax.focusedAppQueryCount() - queriesBefore; got != testCase.want {
				t.Errorf(
					"one keystroke asked which app is focused %d times, want %d",
					got, testCase.want,
				)
			}
		})
	}
}

// TestSimulation_FocusWatchOrder is the regression test for #1348 (ADR 0005).
// It checks the order because hitting the race depends on the machine.
func TestSimulation_FocusWatchOrder(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	// The harness already waits for this. Asking again keeps the check below
	// from passing vacuously.
	registered, started := sim.watcher.ActivateCallbacksAtStart()
	if !started {
		t.Fatal("the app watcher was never started")
	}

	if registered == 0 {
		t.Error(
			"the app watcher was started before anything registered for activations: " +
				"an application switch reported in that window is dropped and never " +
				"retried, so per-app hotkey overrides go on binding to the application " +
				"the mode was opened in",
		)
	}
}

func TestSimulation_AppSwitchStopsWarming(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	// err is the warmup context's Err, which reports whether it stopped.
	type warmup struct {
		bundleID string
		err      func() error
	}

	started := make(chan warmup, 8)
	sim.ax.setPrime(func(ctx context.Context, bundleID string) (bool, error) {
		started <- warmup{bundleID, ctx.Err}

		<-ctx.Done()

		return false, ctx.Err()
	})

	waitWarmup := func(bundleID string) func() error {
		t.Helper()

		timeout := time.After(simWaitHeadroom)
		for {
			select {
			case w := <-started:
				if w.bundleID == bundleID {
					return w.err
				}
			case <-timeout:
				t.Fatalf("no tree warmup started for %s", bundleID)
			}
		}
	}

	sim.focusApp(simOtherAppName, simOtherAppBundleID)
	previous := waitWarmup(simOtherAppBundleID)

	sim.focusApp("Fixture", simFixtureBundleID)
	current := waitWarmup(simFixtureBundleID)

	sim.waitFor("the previous app's warmup to stop", func() bool {
		return previous() != nil
	})

	if current() != nil {
		t.Error("switching applications stopped the warmup of the application now in front")
	}
}

func TestSimulation_FocusChangeRebinds(t *testing.T) {
	const sharedKey = "j"

	// The two apps bind the same key to different modes. The mode that opens
	// shows whose overrides applied.
	cfg := simConfig()
	cfg.Grid.AppConfigs = []config.AppConfig{
		perAppHotkeyOverride(simFixtureBundleID, sharedKey, config.ModeNameScroll),
		perAppHotkeyOverride(simOtherAppBundleID, sharedKey, config.ModeNameRecursiveGrid),
	}

	sim := newSimHarness(t, cfg, nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

	sim.focusApp(simOtherAppName, simOtherAppBundleID)

	sim.press(sharedKey)

	// A mode to mode switch runs on a goroutine and passes through idle. Wait
	// for whichever mode the binding opens.
	sim.waitFor("a binding for the shared key to open a mode", func() bool {
		mode := sim.app.CurrentMode()

		return mode != domain.ModeGrid && mode != domain.ModeIdle
	})

	if got := sim.app.CurrentMode(); got != domain.ModeRecursiveGrid {
		t.Fatalf(
			"pressing %q after switching to %s entered %s, want %s: the key still means what "+
				"it meant in the application the mode was opened in",
			sharedKey,
			simOtherAppName,
			domain.ModeString(got),
			domain.ModeString(domain.ModeRecursiveGrid),
		)
	}
}

// TestSimulation_FocusChangePassthrough is the
// regression test for #1252.
func TestSimulation_FocusChangePassthrough(t *testing.T) {
	const (
		fixtureChord = "Cmd+Ctrl+G"
		otherChord   = "Cmd+Ctrl+H"
	)

	canonical := keyvocab.CanonicalHotkeyForPlatform

	cfg := simConfig()
	cfg.General.PassthroughUnboundedKeys = true
	cfg.Grid.AppConfigs = []config.AppConfig{
		perAppHotkeyOverride(simFixtureBundleID, fixtureChord, config.ModeNameScroll),
		perAppHotkeyOverride(simOtherAppBundleID, otherChord, config.ModeNameRecursiveGrid),
	}

	sim := newSimHarness(t, cfg, nil)

	sim.focusApp(simFixtureAppName, simFixtureBundleID)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)

	sim.waitFor("the fixture application's chord to be intercepted", func() bool {
		return slices.Contains(sim.tap.InterceptedModifierKeys(), canonical(fixtureChord))
	})

	sim.focusApp(simOtherAppName, simOtherAppBundleID)

	sim.waitFor("the newly focused application's chord to be intercepted", func() bool {
		return slices.Contains(sim.tap.InterceptedModifierKeys(), canonical(otherChord))
	})

	if got := sim.tap.InterceptedModifierKeys(); slices.Contains(got, canonical(fixtureChord)) {
		t.Errorf(
			"the intercepted chords are %v after switching to %s, want %q gone: "+
				"nothing binds it there and the mode still swallows it",
			got, simOtherAppName, canonical(fixtureChord),
		)
	}

	_, blacklist := sim.tap.ModifierPassthrough()
	if !slices.Contains(blacklist, canonical(otherChord)) {
		t.Errorf(
			"the passthrough blacklist is %v after switching to %s, want %q among them: "+
				"the chord it binds is passed to it instead of reaching the mode",
			blacklist, simOtherAppName, canonical(otherChord),
		)
	}
}

// localBounds is a display in the overlay's screen local space, where grid
// surfaces are drawn.
func localBounds(screen image.Rectangle) image.Rectangle {
	return image.Rect(0, 0, screen.Dx(), screen.Dy())
}

// scaleAxis maps a coordinate from a display of size from to one of size to.
func scaleAxis(value, from, to int) int {
	return value * to / from
}

// boundsWithin reports whether every edge of got is within tolerance pixels of
// the same edge of want.
func boundsWithin(got, want image.Rectangle, tolerance int) bool {
	within := func(a, b int) bool { return a-b <= tolerance && b-a <= tolerance }

	return within(got.Min.X, want.Min.X) && within(got.Min.Y, want.Min.Y) &&
		within(got.Max.X, want.Max.X) && within(got.Max.Y, want.Max.Y)
}

// TestSimulation_ConfigSetRelabelsGrid is the regression test
// for #1268. An empty grid.row_labels is inferred from grid.characters at load.
func TestSimulation_ConfigSetRelabelsGrid(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	setErr := sim.app.SetConfigField(context.Background(), "grid.characters", "asdf")
	if setErr != nil {
		t.Fatalf("config set grid.characters failed: %v", setErr)
	}

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })

	grid := sim.overlay.lastGrid()

	if got := grid.RowLabels(); got != "ASDF" {
		t.Errorf("drawn grid RowLabels() = %q, want %q", got, "ASDF")
	}

	if got := grid.ColLabels(); got != "ASDF" {
		t.Errorf("drawn grid ColLabels() = %q, want %q", got, "ASDF")
	}

	cells := grid.Cells()
	if len(cells) == 0 {
		t.Fatal("grid drawn with zero cells")
	}

	// Check the drawn labels, since a coordinate outside the new characters
	// can't be typed.
	for _, cell := range cells {
		if strings.ContainsFunc(cell.Coordinate(), func(r rune) bool {
			return !strings.ContainsRune("ASDF", r)
		}) {
			t.Fatalf("cell labeled %q, which the new characters cannot spell", cell.Coordinate())
		}
	}
}

// The reported --toggle case: a global chord bound to the toggle, and the
// scroll mode key that switches to recursive grid.
const (
	globalToggleChord    = "Ctrl+Alt+;"
	scrollToRecursiveKey = "Space"
)

// TestSimulation_GlobalHotkeyToggleOther presses the chord through the in mode
// capture, the only way it arrives on Linux. The evdev grab silences the
// listener, and the handler resolves the global table
// (internal/app/modes/keymap.go, settledKeymaps).
func TestSimulation_GlobalHotkeyToggleOther(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[globalToggleChord] = []string{"recursive_grid --toggle"}
	cfg.Scroll.Hotkeys[scrollToRecursiveKey] = config.StringOrStringArray{
		config.ModeNameRecursiveGrid,
	}

	sim := newSimHarness(t, cfg, nil)

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)
	sim.waitFor("the mode taking keystrokes", sim.tap.IsEnabled)

	// Enter recursive grid from scroll through scroll's binding, never the
	// global chord.
	sim.press(scrollToRecursiveKey)
	sim.waitMode(domain.ModeRecursiveGrid)

	sim.press(globalToggleChord)

	sim.waitFor("the global chord toggling the mode it named back to idle", func() bool {
		return sim.app.CurrentMode() == domain.ModeIdle
	})
}

// TestSimulation_GlobalFunctionKeyInMode presses a modifier-less global
// binding through the in-mode capture, as on Linux and Windows. A function key
// types nothing, so it runs the binding instead of reaching the mode.
func TestSimulation_GlobalFunctionKeyInMode(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings["F13"] = []string{"grid --toggle"}

	sim := newSimHarness(t, cfg, nil)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("the mode taking keystrokes", sim.tap.IsEnabled)

	sim.press("F13")

	sim.waitFor("F13 toggling grid back to idle", func() bool {
		return sim.app.CurrentMode() == domain.ModeIdle
	})
}

func TestSimulation_GlobalHotkeyToggleOwn(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[globalToggleChord] = []string{"recursive_grid --toggle"}

	sim := newSimHarness(t, cfg, nil)

	sim.pressHotkey(recursiveGridHotkey)
	sim.waitMode(domain.ModeRecursiveGrid)
	sim.waitFor("the mode taking keystrokes", sim.tap.IsEnabled)

	sim.press(globalToggleChord)

	sim.waitFor("the global chord toggling the mode it opened back to idle", func() bool {
		return sim.app.CurrentMode() == domain.ModeIdle
	})
}

// TestSimulation_ModeHotkeyModifierOrder is the
// regression test for #1733. Linux evdev spells "Ctrl+Shift+X" as
// "Shift+Ctrl+x".
func TestSimulation_ModeHotkeyModifierOrder(t *testing.T) {
	cfg := simConfig()
	cfg.RecursiveGrid.Hotkeys["Ctrl+Shift+X"] = config.StringOrStringArray{config.ModeNameScroll}

	sim := newSimHarness(t, cfg, nil)

	sim.pressHotkey(recursiveGridHotkey)
	sim.waitMode(domain.ModeRecursiveGrid)
	sim.waitFor("the mode taking keystrokes", sim.tap.IsEnabled)

	sim.press("Shift+Ctrl+x")
	sim.waitMode(domain.ModeScroll)
}

func TestSimulation_StopPausesEverything(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)

	sim.app.SetEnabled(false)

	sim.waitMode(domain.ModeIdle)
	sim.waitFor("hotkeys unregistered", func() bool {
		return sim.hotkeys.callbackFor(keyvocab.CanonicalHotkeyForPlatform(scrollHotkey)) == nil
	})

	_ = sim.app.ActivateMode(domain.ModeScroll)
	sim.neverMode(domain.ModeScroll, 250*time.Millisecond)

	sim.app.SetEnabled(true)

	// pressHotkey waits for the chord to be registered again. No focus change
	// happens, so start did the registration.
	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
}

// simWords sets what vision reads from the screen, one line per word.
func simWords(t *testing.T, sim *simHarness, words map[string]image.Rectangle) {
	t.Helper()

	sim.vision.ReadLinesFunc = func(
		context.Context, image.Rectangle, ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		lines := make([][]ports.TextPiece, 0, len(words))
		for text, bounds := range words {
			lines = append(lines, []ports.TextPiece{{Text: text, Bounds: bounds}})
		}

		return lines, nil
	}
}

// Words and keys the vim journeys use.
const (
	vimWordFile      = "File"
	vimWordEdit      = "Edit"
	vimWordExit      = "Exit"
	vimKeyReturn     = "Return"
	vimKeyExtend     = "Shift+Right"
	vimKeyExtendBack = "Shift+Left"
)

func TestSimulation_VimJourney(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[vimHotkey] = []string{domain.ModeNameVim}

	sim := newSimHarness(t, cfg, nil)
	simWords(t, sim, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
		vimWordExit: image.Rect(100, 200, 160, 230),
	})

	cursorOn := func(want image.Rectangle) func() bool {
		return func() bool {
			frame, ok := sim.overlay.lastVimFrame()

			return ok && frame.Cursor == want
		}
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g", "0")
	sim.waitFor("cursor on the F of File", cursorOn(image.Rect(100, 100, 115, 130)))

	sim.press("w")
	sim.waitFor("cursor on the E of Edit", cursorOn(image.Rect(200, 100, 215, 130)))

	sim.press("/", "x", "i")
	sim.waitFor("the match typed is highlighted", func() bool {
		frame, ok := sim.overlay.lastVimFrame()

		return ok && len(frame.Matches) == 1 && frame.Current == 0
	})

	sim.press("Return")
	sim.waitFor("cursor on the x of Exit", cursorOn(image.Rect(115, 200, 130, 230)))

	sim.press("Return")
	sim.waitFor("click recorded", func() bool { return len(sim.ax.recordedClicks()) > 0 })

	if got, want := sim.ax.recordedClicks()[0].point, image.Pt(122, 215); got != want {
		t.Fatalf("click landed at %v, want the x of Exit at %v", got, want)
	}

	if got := sim.app.CurrentMode(); got != domain.ModeVim {
		t.Fatalf("mode after the click = %v, want vim", got)
	}
}

func TestSimulation_VimJProportionalText(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		"iiiiiiiiii": image.Rect(100, 100, 150, 130),
		"mmmmmmmmmm": image.Rect(100, 140, 350, 170),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g", "0", "9", "l")
	vimFrameShows(sim, "cursor on the tenth i", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(145, 100, 150, 130)
	})

	sim.press("j")
	vimFrameShows(sim, "cursor on the second m, below the tenth i", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(125, 140, 150, 170)
	})
}

func TestSimulation_VimBlockRectangle(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		"iiiiiiiiii": image.Rect(100, 100, 150, 130),
		"ok":         image.Rect(100, 140, 120, 170),
		"mmmmmmmmmm": image.Rect(100, 180, 350, 210),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g", "0", "9", "l", "Ctrl+v", "j", "j")
	vimFrameShows(sim, "three i over the second m, none on ok", func(f ports.VimFrame) bool {
		return slices.Equal(f.Selection, []image.Rectangle{
			image.Rect(135, 100, 150, 130),
			image.Rect(125, 180, 150, 210),
		})
	})
}

func TestSimulation_VimClicks(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordExit: image.Rect(100, 200, 160, 230),
	})

	var reads atomic.Int32

	read := sim.vision.ReadLinesFunc
	sim.vision.ReadLinesFunc = func(
		ctx context.Context, region image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if level == ports.TextFast {
			reads.Add(1)
		}

		return read(ctx, region, level)
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g", "0")
	vimFrameShows(sim, "cursor on the F of File", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 100, 115, 130)
	})

	onFile, onExit := image.Pt(107, 115), image.Pt(107, 215)

	clicks := func(what string, keys []string, want ...simClick) {
		t.Helper()

		before, readsBefore := len(sim.ax.recordedClicks()), reads.Load()

		sim.press(keys...)
		sim.waitFor(what, func() bool {
			return len(sim.ax.recordedClicks()) == before+len(want) && reads.Load() > readsBefore
		})

		for index, got := range sim.ax.recordedClicks()[before:] {
			if got.action != want[index].action || got.point != want[index].point {
				t.Fatalf("%s: click %d = %v at %v, want %v at %v", what, index,
					got.action, got.point, want[index].action, want[index].point)
			}
		}

		if got := sim.app.CurrentMode(); got != domain.ModeVim {
			t.Fatalf("%s: mode after = %v, want vim", what, got)
		}
	}

	left := simClick{action: action.TypeLeftClick, point: onFile}
	right := simClick{action: action.TypeRightClick, point: onFile}

	clicks("Return clicks once", []string{vimKeyReturn}, left)
	clicks("2gc double clicks", []string{"2", "g", "c"}, left, left)
	clicks("3 Return triple clicks", []string{"3", vimKeyReturn}, left, left, left)
	clicks("5gc clicks three times", []string{"5", "g", "c"}, left, left, left)
	clicks("gr right clicks", []string{"g", "r"}, right)
	clicks(":leftclick 2 double clicks", vimExKeys("leftclick 2"), left, left)
	clicks(":rightclick right clicks once", vimExKeys("rightclick"), right)
	// A press reads nothing. The screen changes on release.
	readsBefore := reads.Load()

	sim.press(vimExKeys("leftdown")...)
	sim.waitFor(":leftdown presses", func() bool {
		recorded := sim.ax.recordedClicks()
		last := recorded[len(recorded)-1]

		return last.action == action.TypeLeftMouseDown && last.point == onFile
	})

	sim.press("j")
	vimFrameShows(sim, "cursor on the E of Exit", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 200, 115, 230)
	})

	if got := reads.Load(); got != readsBefore {
		t.Fatalf("a press read the screen %d times, want none", got-readsBefore)
	}

	clicks(":leftup releases where the cursor moved", vimExKeys("leftup"),
		simClick{action: action.TypeLeftMouseUp, point: onExit})
}

func TestSimulation_VimExCompletion(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	status := func(what, want string, keys ...string) {
		t.Helper()

		sim.press(keys...)
		vimFrameShows(sim, what, func(f ports.VimFrame) bool {
			return strings.Contains(f.Status.Text, want)
		})
	}

	status(
		"the first match",
		":leftclick▏   [leftclick] leftdown leftup",
		"Shift+;",
		"l",
		"e",
		"f",
		"Tab",
	)
	status("the next match", ":leftdown▏   leftclick [leftdown] leftup", "Tab")
	status("back a match", ":leftclick▏   [leftclick] leftdown leftup", "Shift+Tab")
	status(
		"the name typed after the last",
		":lef▏   leftclick leftdown leftup",
		"Tab",
		"Tab",
		"Tab",
	)

	sim.press("Tab", vimKeyReturn)
	sim.waitFor(
		"the completed command clicked",
		func() bool { return len(sim.ax.recordedClicks()) == 1 },
	)
}

func TestSimulation_VimGHMovesCursor(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[vimHotkey] = []string{"vim --cursor-selection-mode hold"}

	sim := newSimHarness(t, cfg, nil)
	simWords(t, sim, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	held := sim.cursor.position()

	sim.press("0", "w")
	vimFrameShows(sim, "cursor on the E of Edit", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(200, 100, 215, 130)
	})

	if got := sim.cursor.position(); got != held {
		t.Fatalf("w moved the held cursor to %v, want it at %v", got, held)
	}

	sim.press("g", "h")
	sim.waitFor("the real cursor on the E of Edit", func() bool {
		return sim.cursor.position() == image.Pt(207, 115)
	})

	sim.press("0")
	vimFrameShows(sim, "cursor on the F of File", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 100, 115, 130)
	})

	sim.press(vimExKeys("movemouse")...)
	sim.waitFor("the real cursor on the F of File", func() bool {
		return sim.cursor.position() == image.Pt(107, 115)
	})

	if clicks := sim.ax.recordedClicks(); len(clicks) != 0 {
		t.Fatalf("moving the cursor clicked %v", clicks)
	}

	if got := sim.app.CurrentMode(); got != domain.ModeVim {
		t.Fatalf("mode after the moves = %v, want vim", got)
	}
}

// vimExKeys types line on vim's command line and runs it.
func vimExKeys(line string) []string {
	keys := []string{"Shift+;"}

	for _, r := range line {
		if r == ' ' {
			keys = append(keys, "Space")
		} else {
			keys = append(keys, string(r))
		}
	}

	return append(keys, vimKeyReturn)
}

func TestSimulation_VimEscape(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[vimHotkey] = []string{domain.ModeNameVim}

	sim := newSimHarness(t, cfg, nil)
	simWords(t, sim, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("y")
	sim.waitFor("operator pending", func() bool {
		frame, ok := sim.overlay.lastVimFrame()

		return ok && frame.Pending
	})

	sim.press("Escape")
	sim.waitFor("operator canceled", func() bool {
		frame, ok := sim.overlay.lastVimFrame()

		return ok && !frame.Pending
	})

	if got := sim.app.CurrentMode(); got != domain.ModeVim {
		t.Fatalf("mode after the first Escape = %v, want vim", got)
	}

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	if clicks := sim.ax.recordedClicks(); len(clicks) != 0 {
		t.Fatalf("escape must not click, got %v", clicks)
	}
}

// Status bar chips for vim's normal mode and for typing into the app.
const (
	vimNormalMode = "NORMAL"
	vimInsertMode = "INSERT"
)

// vimHarness opens a harness with a vim binding and the screen reading words.
func vimHarness(t *testing.T, words map[string]image.Rectangle) *simHarness {
	t.Helper()

	cfg := simConfig()
	cfg.Hotkeys.Bindings[vimHotkey] = []string{domain.ModeNameVim}

	sim := newSimHarness(t, cfg, nil)
	simWords(t, sim, words)

	return sim
}

const vimHotkey = "Primary+Shift+V"

// vimFrameShows waits for a vim frame cond accepts.
func vimFrameShows(sim *simHarness, what string, cond func(ports.VimFrame) bool) {
	sim.waitFor(what, func() bool {
		frame, ok := sim.overlay.lastVimFrame()

		return ok && cond(frame)
	})
}

// TestSimulation_VimNoScreenRead uses a vision port that
// reads no lines, like a platform with no screen capture.
func TestSimulation_VimNoScreenRead(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[vimHotkey] = []string{domain.ModeNameVim}

	sim := newSimHarness(t, cfg, nil)

	sim.pressHotkey(vimHotkey)
	sim.neverMode(domain.ModeVim, 250*time.Millisecond)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
}

// TestSimulation_VimDropsFrame checks that no screen frame stays in memory
// once vim is closed or an activation that read the screen is given up.
func TestSimulation_VimDropsFrame(t *testing.T) {
	word := map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)}

	tests := map[string]struct {
		words     map[string]image.Rectangle
		noOverlay bool
		opens     bool
	}{
		"closed":     {words: word, opens: true},
		"no text":    {},
		"no overlay": {words: word, noOverlay: true},
	}

	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			cfg := simConfig()
			cfg.Hotkeys.Bindings[vimHotkey] = []string{domain.ModeNameVim}

			sim := newSimHarness(t, cfg, nil)
			if testCase.noOverlay {
				sim = newSimHarnessHeadlessOverlay(
					t, cfg, []simDisplay{{name: mainDisplayName, bounds: simScreen}},
				)
			}

			simWords(t, sim, testCase.words)

			var read atomic.Bool

			readLines := sim.vision.ReadLinesFunc
			sim.vision.ReadLinesFunc = func(
				ctx context.Context, region image.Rectangle, level ports.TextLevel,
			) ([][]ports.TextPiece, error) {
				read.Store(read.Load() || !region.Empty())

				return readLines(ctx, region, level)
			}

			sim.pressHotkey(vimHotkey)

			if testCase.opens {
				sim.waitMode(domain.ModeVim)
				sim.press("Escape")
				sim.waitMode(domain.ModeIdle)
			} else {
				sim.neverMode(domain.ModeVim, 250*time.Millisecond)
			}

			if !read.Load() {
				t.Fatal("vim never read the screen")
			}

			if sim.vision.HoldsLastRead() {
				t.Error("the frame of the last read is still held")
			}
		})
	}
}

// TestSimulation_VimNoCapturePrompt uses a platform that can't read lines and
// lacks screen capture permission, like a Linux portal desktop.
func TestSimulation_VimNoCapturePrompt(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[vimHotkey] = []string{domain.ModeNameVim}

	sim := newSimHarness(t, cfg, nil)

	var asked atomic.Int32

	sim.system.CheckScreenCapturePermissionFunc = func(context.Context) bool { return false }
	sim.system.RequestScreenCapturePermissionFunc = func(context.Context) ports.ScreenCaptureConsent {
		asked.Add(1)

		return ports.ScreenCaptureCanceled
	}

	sim.pressHotkey(vimHotkey)
	sim.neverMode(domain.ModeVim, 250*time.Millisecond)

	if asked.Load() != 0 {
		t.Fatalf("the screen capture permission was asked for %d times, want none", asked.Load())
	}
}

// TestSimulation_OnePermissionDialog presses hotkeys that need the missing
// screen capture permission while its dialog is open. The last press gets the
// answer.
func TestSimulation_OnePermissionDialog(t *testing.T) {
	const hintsHotkey = "Cmd+Shift+Y"

	cfg := simConfig()
	cfg.Hotkeys.Bindings[vimHotkey] = []string{domain.ModeNameVim}
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{"hints --strategy segment"}

	sim := newSimHarness(t, cfg, nil)
	simWords(t, sim, nil)
	sim.vision.DetectSegmentsFunc = func(
		context.Context, image.Rectangle, config.HintsSegmentConfig,
	) ([]*element.Element, error) {
		found, err := element.NewElement(
			"button", image.Rect(100, 100, 140, 140), element.RoleButton,
		)

		return []*element.Element{found}, err
	}
	sim.screenCapture.denied.Store(true)

	for range 3 {
		sim.pressHotkey(vimHotkey)
		sim.pressHotkey(hintsHotkey)
	}

	sim.neverMode(domain.ModeVim, 250*time.Millisecond)

	if got := sim.screenCapture.requests.Load(); got != 1 {
		t.Fatalf("%d permission dialogs opened, want 1", got)
	}

	// Answered, so the next press may ask again.
	sim.screenCapture.consents <- ports.ScreenCaptureCanceled

	deadline := time.Now().Add(2 * time.Second)
	for sim.screenCapture.requests.Load() != 2 {
		if time.Now().After(deadline) {
			t.Fatal("no dialog opened after the first was answered")
		}

		sim.pressHotkey(vimHotkey)
		time.Sleep(simPollInterval)
	}

	sim.pressHotkey(hintsHotkey)
	sim.neverMode(domain.ModeHints, 250*time.Millisecond)

	sim.screenCapture.consents <- ports.ScreenCaptureGranted

	sim.waitMode(domain.ModeHints)
}

func TestSimulation_VimNoOverlay(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[vimHotkey] = []string{domain.ModeNameVim}

	sim := newSimHarnessHeadlessOverlay(
		t,
		cfg,
		[]simDisplay{{name: mainDisplayName, bounds: simScreen}},
	)
	simWords(t, sim, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	sim.pressHotkey(vimHotkey)
	sim.neverMode(domain.ModeVim, 250*time.Millisecond)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
}

func TestSimulation_VimChangeTypes(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("0", "w", "c", "i", "w")
	vimFrameShows(sim, "typing into the app", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimInsertMode
	})

	sim.press("x")
	sim.waitFor("Edit selected and x typed over it", func() bool {
		return slices.Equal(sim.keyFeed.FedKeys(),
			[]string{vimKeyExtend, vimKeyExtend, vimKeyExtend, vimKeyExtend, "x"})
	})

	clicks := sim.ax.recordedClicks()
	if len(clicks) != 1 || clicks[0].action != action.TypeLeftClick ||
		clicks[0].point != image.Pt(200, 115) {
		t.Fatalf("the change did not click the caret before Edit: %v", clicks)
	}

	sim.press("Escape")
	vimFrameShows(sim, "back to normal mode", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimNormalMode
	})

	if got := sim.app.CurrentMode(); got != domain.ModeVim {
		t.Fatalf("mode after Escape from typing = %v, want vim", got)
	}
}

func TestSimulation_VimSubstitutes(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	keys := vimExKeys("s/i/I/g")

	sim.press(keys[:len(keys)-1]...)
	vimFrameShows(sim, "both i highlighted and counted", func(f ports.VimFrame) bool {
		return strings.Contains(f.Status.Right, "2 to change") &&
			slices.Equal(f.Matches, []image.Rectangle{
				image.Rect(115, 100, 130, 130), image.Rect(230, 100, 245, 130),
			})
	})

	// Back over the typed I, the le, the gap read as three spaces, and the Ed.
	back := slices.Repeat([]string{"Left"}, 8)

	sim.press(vimKeyReturn)
	sim.waitFor("both i typed over", func() bool {
		return slices.Equal(sim.keyFeed.FedKeys(),
			slices.Concat([]string{vimKeyExtend, "I"}, back, []string{vimKeyExtendBack, "I"}))
	})

	clicks := sim.ax.recordedClicks()
	if len(clicks) != 1 || clicks[0].point != image.Pt(230, 115) {
		t.Fatalf("the substitute clicked %v, want once before the i of Edit", clicks)
	}
}

//nolint:gosmopolitan // The fixture is Chinese and Thai text.
func TestSimulation_VimSubstituteRomanized(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		"深圳":  image.Rect(100, 100, 130, 130),
		"กิน": image.Rect(100, 200, 130, 230),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g", "0")
	vimFrameShows(sim, "cursor on 深", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 100, 115, 130)
	})

	keys := vimExKeys("s/sh/X/")
	sim.press(keys[:len(keys)-1]...)
	vimFrameShows(sim, "all of 深 highlighted", func(f ports.VimFrame) bool {
		return slices.Equal(f.Matches, []image.Rectangle{image.Rect(100, 100, 115, 130)})
	})

	sim.press(vimKeyReturn)
	sim.waitFor("深 typed over", func() bool {
		return slices.Equal(sim.keyFeed.FedKeys(), []string{vimKeyExtend, "X"})
	})

	sim.press("j")
	vimFrameShows(sim, "cursor on กิ", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 200, 115, 230)
	})

	keys = vimExKeys("s/ki/Y/")
	sim.press(keys[:len(keys)-1]...)
	vimFrameShows(sim, "all of กิ highlighted", func(f ports.VimFrame) bool {
		return slices.Equal(f.Matches, []image.Rectangle{image.Rect(100, 200, 115, 230)})
	})

	sim.press(vimKeyReturn)
	sim.waitFor("กิ typed over", func() bool {
		return slices.Equal(sim.keyFeed.FedKeys(), []string{vimKeyExtend, "X", vimKeyExtend, "Y"})
	})
}

// vimSubstituteHarness opens vim over two lines, what and whom. The screen
// shows whom changed to zom once landed is set.
func vimSubstituteHarness(t *testing.T, landed *atomic.Bool) *simHarness {
	t.Helper()

	first, second := image.Rect(100, 100, 160, 130), image.Rect(100, 200, 160, 230)

	sim := vimHarness(t, map[string]image.Rectangle{"what": first, "whom": second})
	sim.vision.ReadLinesFunc = func(
		context.Context, image.Rectangle, ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		changed := "whom"
		if landed.Load() {
			changed = "zom"
		}

		return [][]ports.TextPiece{
			{{Text: "what", Bounds: first}},
			{{Text: changed, Bounds: second}},
		}, nil
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	return sim
}

// TestSimulation_VimSubstituteWaits is for apps such as
// browsers, which can apply a click ahead of earlier keys.
func TestSimulation_VimSubstituteWaits(t *testing.T) {
	var landed atomic.Bool

	sim := vimSubstituteHarness(t, &landed)

	// The screen shows the change a while after the keys, while the :s key is
	// still being handled.
	clicksBeforeLanding := make(chan int, 1)

	go func() {
		for len(sim.keyFeed.FedKeys()) < 3 {
			time.Sleep(5 * time.Millisecond)
		}

		time.Sleep(200 * time.Millisecond)

		clicksBeforeLanding <- len(sim.ax.recordedClicks())

		landed.Store(true)
	}()

	sim.press(vimExKeys("1,2s/wh/z/")...)
	sim.waitFor("what typed over once whom showed", func() bool {
		return len(sim.keyFeed.FedKeys()) == 6
	})

	if got := <-clicksBeforeLanding; got != 1 {
		t.Fatalf("%d clicks before the screen showed whom changed, want 1", got)
	}

	if clicks := sim.ax.recordedClicks(); len(clicks) != 2 || clicks[1].point.Y != 115 {
		t.Fatalf("clicks %v, want the second on the line of what", clicks)
	}
}

func TestSimulation_VimSubstituteTimeout(t *testing.T) {
	var landed atomic.Bool

	sim := vimSubstituteHarness(t, &landed)

	sim.press(vimExKeys("1,2s/wh/z/")...)
	vimFrameShows(sim, "the status says it stopped", func(f ports.VimFrame) bool {
		return strings.Contains(f.Status.Text, "stopped with 1 left")
	})

	if clicks, keys := sim.ax.recordedClicks(), sim.keyFeed.FedKeys(); len(clicks) != 1 ||
		len(keys) != 3 {
		t.Fatalf("clicks %v and keys %v, want the second line's only", clicks, keys)
	}
}

func TestSimulation_VimJoinsThreeLines(t *testing.T) {
	const one, two, three = "one", "two", "three"

	oneBox, twoBox := image.Rect(100, 100, 145, 130), image.Rect(100, 200, 145, 230)
	threeBox := image.Rect(100, 300, 175, 330)

	sim := vimHarness(t, map[string]image.Rectangle{one: oneBox, two: twoBox, three: threeBox})
	sim.vision.ReadLinesFunc = func(
		context.Context, image.Rectangle, ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		// Each join selects its line break and types a space over it.
		if len(sim.keyFeed.FedKeys()) >= 2 {
			return [][]ports.TextPiece{
				{{Text: one, Bounds: oneBox}},
				{
					{Text: two, Bounds: twoBox},
					{Text: three, Bounds: image.Rect(160, 200, 235, 230)},
				},
			}, nil
		}

		return [][]ports.TextPiece{
			{{Text: one, Bounds: oneBox}},
			{{Text: two, Bounds: twoBox}},
			{{Text: three, Bounds: threeBox}},
		}, nil
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g", "3", "J")
	sim.waitFor("both line breaks typed over", func() bool {
		return len(sim.ax.recordedClicks()) == 2 && len(sim.keyFeed.FedKeys()) == 4
	})

	if clicks := sim.ax.recordedClicks(); clicks[1].point.Y >= 300 {
		t.Fatalf("clicks %v, want the second above the line of three", clicks)
	}
}

func TestSimulation_VimRereadExitsVisual(t *testing.T) {
	sim := vimHarness(t, nil)

	var scrolled atomic.Bool

	sim.vision.ReadLinesFunc = func(
		context.Context, image.Rectangle, ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if scrolled.Load() {
			return [][]ports.TextPiece{{{Text: "x", Bounds: image.Rect(100, 100, 115, 130)}}}, nil
		}

		return [][]ports.TextPiece{
			{
				{Text: "alpha", Bounds: image.Rect(100, 100, 175, 130), Word: 0},
				{Text: "bravo", Bounds: image.Rect(190, 100, 265, 130), Word: 1},
			},
			{
				{Text: "charlie", Bounds: image.Rect(100, 135, 205, 165), Word: 0},
				{Text: "delta", Bounds: image.Rect(220, 135, 295, 165), Word: 1},
			},
		}, nil
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("G", "Shift+4")
	vimFrameShows(sim, "the cursor on the last line", func(f ports.VimFrame) bool {
		return f.Cursor.Min.Y == 135
	})

	scrolled.Store(true)
	sim.press("v", "j")
	vimFrameShows(sim, "normal mode over the shorter screen", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimNormalMode && len(f.Selection) == 0 && f.Cursor.Min.Y == 100
	})

	sim.waitMode(domain.ModeVim)
}

func TestSimulation_VimJumpLongerLowercase(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		"İSTANBUL": image.Rect(100, 100, 220, 130),
		"ab":       image.Rect(235, 100, 265, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("s", "a")
	vimFrameShows(sim, "the A and the a matched", func(f ports.VimFrame) bool {
		return len(f.Matches) == 2 &&
			slices.Contains(f.Matches, image.Rect(145, 100, 160, 130)) &&
			slices.Contains(f.Matches, image.Rect(235, 100, 250, 130))
	})
}

//nolint:gosmopolitan // The fixture is Chinese text.
func TestSimulation_VimJumpRomanized(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		"深圳":   image.Rect(100, 100, 130, 130),
		"café": image.Rect(200, 100, 260, 130),
		"กิน":  image.Rect(300, 100, 330, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("s", "z", "h", "Return")
	vimFrameShows(sim, "cursor on the 圳", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(115, 100, 130, 130)
	})

	sim.press("s", "e")
	vimFrameShows(sim, "only the é matched", func(f ports.VimFrame) bool {
		return len(f.Matches) == 1 && f.Matches[0] == image.Rect(245, 100, 260, 130)
	})

	sim.press("Escape", "s", "k", "i")
	vimFrameShows(sim, "ki matched the whole of กิ", func(f ports.VimFrame) bool {
		return len(f.Matches) == 1 && f.Matches[0] == image.Rect(300, 100, 315, 130)
	})

	sim.press("Escape", "s", "i", "n")
	vimFrameShows(sim, "in matched nothing", func(f ports.VimFrame) bool {
		return strings.Contains(f.Status.Text, "sin") && len(f.Matches) == 0
	})
}

func TestSimulation_VimJumpAccent(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		"nyár": image.Rect(100, 100, 160, 130),
		"nap":  image.Rect(200, 100, 245, 130),
		"Árak": image.Rect(300, 100, 360, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("s", "a")
	vimFrameShows(sim, "a matched every a and á", func(f ports.VimFrame) bool {
		return len(f.Matches) == 4
	})

	sim.press("Escape", "s", "á")
	vimFrameShows(sim, "á matched only the á and Á", func(f ports.VimFrame) bool {
		return len(f.Matches) == 2 &&
			slices.Contains(f.Matches, image.Rect(130, 100, 145, 130)) &&
			slices.Contains(f.Matches, image.Rect(300, 100, 315, 130))
	})

	sim.press("Escape", "s", "Á")
	vimFrameShows(sim, "Á matched only the Á", func(f ports.VimFrame) bool {
		return len(f.Matches) == 1 && f.Matches[0] == image.Rect(300, 100, 315, 130)
	})

	sim.press("Escape", "s", "á", "p")
	vimFrameShows(sim, "áp matched nothing", func(f ports.VimFrame) bool {
		return strings.Contains(f.Status.Text, "sáp") && len(f.Matches) == 0
	})
}

func TestSimulation_VimSearchAccent(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		"nyár": image.Rect(100, 100, 160, 130),
		"nap":  image.Rect(200, 100, 245, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g", "0", "/", "a")
	vimFrameShows(sim, "a highlighted the á and the a", func(f ports.VimFrame) bool {
		return len(f.Matches) == 2
	})

	sim.press("Escape", "/", "á")
	vimFrameShows(sim, "á highlighted only the á", func(f ports.VimFrame) bool {
		return len(f.Matches) == 1 && f.Matches[0] == image.Rect(130, 100, 145, 130)
	})

	sim.press("Return", "n")
	vimFrameShows(sim, "n stayed on the á", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(130, 100, 145, 130)
	})
}

//nolint:gosmopolitan // The fixture is Chinese text.
func TestSimulation_VimSearchRomanized(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		"深圳":  image.Rect(100, 100, 130, 130),
		"深圳市": image.Rect(200, 100, 245, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g", "0")
	vimFrameShows(sim, "cursor on the first 深", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 100, 115, 130)
	})

	sim.press("/", "z", "h")
	vimFrameShows(sim, "both 圳 highlighted", func(f ports.VimFrame) bool {
		return len(f.Matches) == 2
	})

	sim.press("Return")
	vimFrameShows(sim, "cursor on the first 圳", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(115, 100, 130, 130)
	})

	sim.press("n")
	vimFrameShows(sim, "cursor on the second 圳", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(215, 100, 230, 130)
	})

	sim.press("/", "e", "n")
	vimFrameShows(sim, "en matched nothing", func(f ports.VimFrame) bool {
		return strings.Contains(f.Status.Text, "/en") && len(f.Matches) == 0
	})
}

//nolint:gosmopolitan // The fixture is Chinese text.
func TestSimulation_VimJumpInitials(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		copyTextTitle: image.Rect(100, 100, 160, 130),
		"As":          image.Rect(175, 100, 205, 130),
		"深圳":          image.Rect(300, 100, 330, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("s", "s", "z", "Return")
	vimFrameShows(sim, "cursor on the 深", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(300, 100, 315, 130)
	})

	sim.press("s", "s", "a", "s")
	vimFrameShows(sim, "one match from Save to As", func(f ports.VimFrame) bool {
		return len(f.Matches) == 1 && f.Matches[0].Min.X == 100 && f.Matches[0].Max.X == 205
	})
}

//nolint:gosmopolitan // The fixture is Chinese text.
func TestSimulation_VimJumpAccurateRead(t *testing.T) {
	sim := vimHarness(t, nil)

	latin := []ports.TextPiece{{Text: "Shenzhen", Bounds: image.Rect(100, 100, 220, 130)}}
	release := make(chan struct{})

	sim.vision.ReadLinesFunc = func(
		ctx context.Context, _ image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if level != ports.TextAccurate {
			return [][]ports.TextPiece{latin}, nil
		}

		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}

		return [][]ports.TextPiece{
			latin,
			{{Text: "深圳", Bounds: image.Rect(300, 100, 330, 130)}},
		}, nil
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("s", "z", "h")
	vimFrameShows(sim, "zh matched in Shenzhen alone, no labels yet", func(f ports.VimFrame) bool {
		return len(f.Matches) == 1 && len(f.Labels) == 0
	})

	sim.press("a")
	vimFrameShows(sim, "a typed into the jump", func(f ports.VimFrame) bool {
		return f.Status.Text == "szha" && len(f.Matches) == 0
	})

	sim.press("Backspace")
	close(release)

	var city ports.VimLabel

	vimFrameShows(sim, "zh matched in 圳 too, both labeled", func(f ports.VimFrame) bool {
		if len(f.Matches) != 2 || len(f.Labels) != 2 {
			return false
		}

		for _, label := range f.Labels {
			if label.Bounds.Min.X >= 300 {
				city = label
			}
		}

		return city.Text != ""
	})

	sim.press(city.Text)
	vimFrameShows(sim, "cursor on the 圳", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(315, 100, 330, 130)
	})
}

func TestSimulation_VimKAfterGG(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(100, 140, 160, 170),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("G", "g", "g", "k")
	sim.waitFor("k scrolled the app", func() bool {
		return len(sim.ax.recordedScrolls()) == 1
	})
}

func TestSimulation_VimCombinedCountCap(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("9", "9", "y", "1", "0", "1", "0", "2")
	vimFrameShows(sim, "the count that passes 9999 dropped", func(f ports.VimFrame) bool {
		return f.Status.Text == "99y101"
	})

	sim.press("Escape", "9", "9", "9", "9", "f", "9")
	vimFrameShows(sim, "the f target typed", func(f ports.VimFrame) bool {
		return f.Status.Text == ""
	})
}

// TestSimulation_VimPutTypes runs ddp. dd doesn't write the
// clipboard, so a paste in the app would put the wrong text.
func TestSimulation_VimPutTypes(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(100, 140, 160, 170),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g", "d", "d")
	sim.waitFor("dd made in the app", func() bool {
		return slices.Contains(sim.keyFeed.FedKeys(), "Delete")
	})

	deleted := len(sim.keyFeed.FedKeys())

	sim.press("p")
	sim.waitFor("File typed", func() bool {
		typed := strings.Join(sim.keyFeed.FedKeys()[deleted:], " ")

		return strings.Contains(typed, "F i l e")
	})

	if slices.Contains(sim.keyFeed.FedKeys(), "Primary+v") {
		t.Fatalf("keys %v, want the put typed without the app's paste", sim.keyFeed.FedKeys())
	}
}

func TestSimulation_VimDeleteLastLine(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(100, 140, 160, 170),
		vimWordExit: image.Rect(100, 400, 160, 430),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g", "j", "d", "d")
	sim.waitFor("Edit and the break above it erased", func() bool {
		return slices.Equal(sim.keyFeed.FedKeys(),
			append(slices.Repeat([]string{vimKeyExtendBack}, len("\nEdit")), "Delete"))
	})

	if clicks := sim.ax.recordedClicks(); len(clicks) != 1 || clicks[0].point.Y != 155 ||
		clicks[0].point.X < 155 {
		t.Fatalf("clicks %v, want one at the end of Edit", clicks)
	}
}

func TestSimulation_VimScrollReadFails(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	var failing atomic.Bool

	read := sim.vision.ReadLinesFunc
	sim.vision.ReadLinesFunc = func(
		ctx context.Context, region image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if failing.Load() && level == ports.TextFast && !region.Empty() {
			return nil, derrors.New(derrors.CodeActionFailed, "capture failed")
		}

		return read(ctx, region, level)
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	failing.Store(true)
	sim.press("Ctrl+d", "x")
	vimFrameShows(sim, "x dropped", func(f ports.VimFrame) bool {
		return strings.Contains(f.Status.Text, "could not read")
	})

	if keys := sim.keyFeed.FedKeys(); len(keys) != 0 {
		t.Fatalf("keys %v, want none sent on the screen before the scroll", keys)
	}

	failing.Store(false)
	sim.press("x")
	sim.waitFor("x made once the screen read", func() bool {
		return slices.Contains(sim.keyFeed.FedKeys(), "Delete")
	})
}

func TestSimulation_VimCaretClickFails(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.ax.failClicks(derrors.New(derrors.CodeActionFailed, "click refused"))

	for _, keys := range [][]string{{"d", "w"}, {"i"}} {
		sim.press(keys...)
		vimFrameShows(sim, strings.Join(keys, "")+" stopped", func(f ports.VimFrame) bool {
			return f.Status.Mode == vimNormalMode && strings.Contains(f.Status.Text, "click")
		})

		sim.press("Escape")
	}

	if keys := sim.keyFeed.FedKeys(); len(keys) != 0 {
		t.Fatalf("keys %v, want none sent after a failed click", keys)
	}
}

func TestSimulation_VimSubstituteTooLong(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press(vimExKeys("s/i/" + strings.Repeat("x", 1000) + "/g")...)
	vimFrameShows(sim, "the substitute refused", func(f ports.VimFrame) bool {
		return strings.Contains(f.Status.Text, "too much to change")
	})

	if keys, clicks := sim.keyFeed.FedKeys(), sim.ax.recordedClicks(); len(keys) != 0 ||
		len(clicks) != 0 {
		t.Fatalf("%d keys and %d clicks, want nothing sent to the app", len(keys), len(clicks))
	}
}

func TestSimulation_VimPutUntypeable(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{"café": image.Rect(100, 100, 160, 130)})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("y", "i", "w", "Shift+p")
	vimFrameShows(sim, "the put refused", func(f ports.VimFrame) bool {
		return strings.Contains(f.Status.Text, "cannot type")
	})

	if keys, clicks := sim.keyFeed.FedKeys(), sim.ax.recordedClicks(); len(keys) != 0 ||
		len(clicks) != 0 {
		t.Fatalf("keys %v and clicks %v, want nothing sent to the app", keys, clicks)
	}
}

func TestSimulation_VimOIndented(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordExit: image.Rect(145, 200, 205, 230),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("G", "o")
	vimFrameShows(sim, "typing into the app", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimInsertMode
	})

	sim.press("x", "Escape")
	vimFrameShows(sim, "back in normal mode", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimNormalMode && !strings.Contains(f.Status.Text, "one edit")
	})

	sim.press("w")
	vimFrameShows(sim, "still in normal mode after w", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimNormalMode
	})

	if got, want := sim.keyFeed.FedKeys(), []string{vimKeyReturn, "x"}; !slices.Equal(got, want) {
		t.Fatalf(
			"typed %v, want %v: a new line and what was typed on it, with no indent",
			got,
			want,
		)
	}
}

func TestSimulation_VimOTypesOnLine(t *testing.T) {
	file, exit, typed := image.Rect(
		100,
		100,
		160,
		130,
	), image.Rect(
		100,
		145,
		160,
		175,
	), image.Rect(
		100,
		190,
		130,
		220,
	)

	t.Run("o", func(t *testing.T) {
		sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: file, vimWordExit: exit})
		sim.vision.ReadLinesFunc = func(
			context.Context, image.Rectangle, ports.TextLevel,
		) ([][]ports.TextPiece, error) {
			lines := [][]ports.TextPiece{
				{{Text: vimWordFile, Bounds: file}},
				{{Text: vimWordExit, Bounds: exit}},
			}
			if slices.Contains(sim.keyFeed.FedKeys(), "y") {
				lines = append(lines, []ports.TextPiece{{Text: "xy", Bounds: typed}})
			}

			return lines, nil
		}

		sim.pressHotkey(vimHotkey)
		sim.waitMode(domain.ModeVim)

		sim.press("G", "o", "x", "y", "Escape")
		vimFrameShows(sim, "cursor on the y typed on the new line", func(f ports.VimFrame) bool {
			return f.Status.Mode == vimNormalMode &&
				f.Cursor == image.Rect(115, 190, 130, 220)
		})
	})

	t.Run("O", func(t *testing.T) {
		sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: file, vimWordExit: exit})

		sim.pressHotkey(vimHotkey)
		sim.waitMode(domain.ModeVim)

		sim.press("G", "O", "x", "y")
		sim.waitFor("typed onto the new line above", func() bool {
			return slices.Equal(sim.keyFeed.FedKeys(), []string{vimKeyReturn, "Left", "x", "y"})
		})
	})
}

func TestSimulation_VimDeleteGap(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("0", "e", "l", "x")
	sim.waitFor("the gap deleted", func() bool {
		return slices.Contains(sim.keyFeed.FedKeys(), "Delete")
	})

	clicks := sim.ax.recordedClicks()
	if len(clicks) != 1 || clicks[0].point != image.Pt(160, 115) {
		t.Fatalf("x on the gap clicked %v, want the gap's left edge at (160,115)", clicks)
	}
}

func TestSimulation_VimDeletePadding(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordExit: image.Rect(145, 200, 205, 230),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("G", "0")
	vimFrameShows(sim, "cursor on the padding before Exit", func(f ports.VimFrame) bool {
		return f.Cursor.Min.Y == 200 && f.Cursor.Max.X <= 145
	})

	sim.press("d", "w")
	vimFrameShows(sim, "back in normal mode", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimNormalMode
	})

	if keys, clicks := sim.keyFeed.FedKeys(), sim.ax.recordedClicks(); len(keys) != 0 ||
		len(clicks) != 0 {
		t.Fatalf("deleting padding sent keys %v and clicks %v, want nothing", keys, clicks)
	}
}

func TestSimulation_VimHotkeysNotWhileTyping(t *testing.T) {
	const shared = "Primary+Shift+K"

	cfg := simConfig()
	cfg.Hotkeys.Bindings[vimHotkey] = []string{domain.ModeNameVim}
	cfg.Hotkeys.Bindings[shared] = []string{"action left_click"}
	cfg.Vim.Hotkeys = map[string]config.StringOrStringArray{
		"x":    {config.CmdIdle},
		shared: {config.CmdIdle},
	}

	sim := newSimHarness(t, cfg, nil)
	simWords(t, sim, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("0", "w", "c", "i", "w")
	vimFrameShows(sim, "typing into the app", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimInsertMode
	})

	sim.press("x")
	sim.waitFor("x typed into the app", func() bool {
		keys := sim.keyFeed.FedKeys()

		return len(keys) > 0 && keys[len(keys)-1] == "x"
	})

	if got := sim.app.CurrentMode(); got != domain.ModeVim {
		t.Fatalf("mode after typing a bound key = %v, want vim", got)
	}

	clicks := len(sim.ax.recordedClicks())

	sim.pressHotkey(shared)
	sim.waitFor("the global binding clicked", func() bool {
		return len(sim.ax.recordedClicks()) == clicks+1
	})

	if got := sim.app.CurrentMode(); got != domain.ModeVim {
		t.Fatalf("mode after the shared chord while typing = %v, want vim", got)
	}

	sim.press("Escape")
	vimFrameShows(sim, "back to normal mode", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimNormalMode
	})

	sim.press("x")
	sim.waitMode(domain.ModeIdle)
}

func TestSimulation_VimEscapeAfterTyping(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("0", "w", "c", "i", "w")
	vimFrameShows(sim, "typing into the app", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimInsertMode
	})

	sim.press("a", "b", "Escape")
	vimFrameShows(sim, "the cursor on Edit's second character", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimNormalMode && f.Cursor.Min.X == 215
	})
}

// A key the Windows tap can't name reaches the mode as a nameless press. Vim
// must not type it into the app.
func TestSimulation_VimUnnamedKeyWhileTyping(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("0", "w", "c", "i", "w")
	vimFrameShows(sim, "typing into the app", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimInsertMode
	})

	sim.press(keyvocab.UnnamedKeyEvent, "a")
	sim.waitFor("a typed", func() bool { return slices.Contains(sim.keyFeed.FedKeys(), "a") })

	if slices.Contains(sim.keyFeed.FedKeys(), keyvocab.UnnamedKeyEvent) {
		t.Fatalf("fed %q, want the unnamed key left out", sim.keyFeed.FedKeys())
	}
}

// TestSimulation_VimTypingUnreachable fakes Linux Wayland without the keyboard
// proxy, where typed keys come back to Neru's overlay.
func TestSimulation_VimTypingUnreachable(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	const reason = "typed keys cannot reach the app"

	sim.keyFeed.ReachesAppFunc = func() error {
		return derrors.New(derrors.CodeNotSupported, reason)
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	for _, keys := range [][]string{{"0", "w", "c", "i", "w"}, {"i"}, {"u"}} {
		sim.press(keys...)
		vimFrameShows(
			sim,
			strings.Join(keys, "")+" refused in normal mode",
			func(f ports.VimFrame) bool {
				return f.Status.Mode == vimNormalMode && strings.Contains(f.Status.Text, reason)
			},
		)
	}

	if fed := sim.keyFeed.FedKeys(); len(fed) != 0 {
		t.Fatalf("refused changes typed %v into the app", fed)
	}

	if clicks := sim.ax.recordedClicks(); len(clicks) != 0 {
		t.Fatalf("refused changes clicked the app: %v", clicks)
	}
}

func TestSimulation_VimDeleteLineInField(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 140, 260, 170),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g", "j", "d", "d")
	sim.waitFor("Edit and the line break before it selected backwards and erased", func() bool {
		return slices.Equal(sim.keyFeed.FedKeys(), []string{
			vimKeyExtendBack, vimKeyExtendBack, vimKeyExtendBack, vimKeyExtendBack,
			vimKeyExtendBack, "Delete",
		})
	})

	clicks := sim.ax.recordedClicks()
	if len(clicks) != 1 || clicks[0].point != image.Pt(262, 155) {
		t.Fatalf("dd did not click the end of Edit: %v", clicks)
	}
}

// TestSimulation_VimShiftVSelectsLines uses the Windows tap's spelling,
// "shift+v".
func TestSimulation_VimShiftVSelectsLines(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(100, 140, 160, 170),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g", "shift+v", "j")
	vimFrameShows(sim, "both lines selected in linewise visual mode", func(f ports.VimFrame) bool {
		return f.Status.Mode == "V-LINE" && len(f.Selection) == 2
	})
}

func TestSimulation_VimYank(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordEdit: image.Rect(200, 100, 260, 130)})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("y", "i", "w")
	sim.waitFor("the word copied", func() bool {
		return slices.Equal(sim.clipboard.Written(), []string{vimWordEdit})
	})
	vimFrameShows(sim, "the copy said in the status bar", func(f ports.VimFrame) bool {
		return strings.Contains(f.Status.Text, "copied 4 characters")
	})

	if keys, clicks := sim.keyFeed.FedKeys(), sim.ax.recordedClicks(); len(keys) != 0 ||
		len(clicks) != 0 {
		t.Fatalf("yank touched the app: keys %v, clicks %v", keys, clicks)
	}
}

func TestSimulation_VimStaleCopyFlash(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordEdit: image.Rect(200, 100, 260, 130)})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("y", "i", "w", "Escape")
	sim.waitMode(domain.ModeIdle)

	drawn := sim.overlay.vimDrawCount()

	time.Sleep(vimFlashForTest)

	if got := sim.overlay.vimDrawCount(); got != drawn {
		t.Fatalf("the flash timer drew %d vim frames after the session closed", got-drawn)
	}
}

// vimFlashForTest outlasts a yank's flash.
const vimFlashForTest = 400 * time.Millisecond

// TestSimulation_VimStaleAccurateRead finishes a slow accurate read after its
// session closed and a new one opened. The old read must not replace the new
// text.
func TestSimulation_VimStaleAccurateRead(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	release := make(chan struct{})
	first := true

	var firstMu sync.Mutex

	sim.vision.ReadLinesFunc = func(
		ctx context.Context, region image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		firstMu.Lock()

		stale := level == ports.TextAccurate && first
		if stale {
			first = false
		}
		firstMu.Unlock()

		if stale {
			<-release

			return [][]ports.TextPiece{
				{{Text: "Stale", Bounds: image.Rect(500, 500, 575, 530)}},
			}, nil
		}

		return [][]ports.TextPiece{
			{{Text: vimWordFile, Bounds: image.Rect(100, 100, 160, 130)}},
		}, nil
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)
	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)
	vimFrameShows(sim, "the new session read", func(f ports.VimFrame) bool {
		return !strings.Contains(f.Status.Right, "reading")
	})

	close(release)
	sim.press("l")
	vimFrameShows(sim, "the cursor still on File", func(f ports.VimFrame) bool {
		return f.Cursor.In(image.Rect(100, 100, 160, 130))
	})
}

// TestSimulation_VimPreparesWhenBound binds vim in the config.
// On macOS, preparing at startup keeps the first session after an install or
// update from waiting for Vision to compile models.
func TestSimulation_VimPreparesWhenBound(t *testing.T) {
	bound := vimHarness(t, nil)
	if n := bound.vision.PrepareCallCount(); n != 1 {
		t.Fatalf("a config binding vim prepared accurate reads %d times at start, want 1", n)
	}

	unbound := newSimHarness(t, simConfig(), nil)
	if n := unbound.vision.PrepareCallCount(); n != 0 {
		t.Fatalf(
			"a config that never opens vim prepared accurate reads %d times at start, want 0",
			n,
		)
	}
}

// TestSimulation_VimPreparingNotice activates before accurate
// reads are prepared (Vision compiling models on macOS). A card says so, and
// the read waits for the preparation without compiling again. The card goes
// when preparation ends, while the read still runs.
func TestSimulation_VimPreparingNotice(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	var accurate atomic.Int32

	release := make(chan struct{})

	read := sim.vision.ReadLinesFunc
	sim.vision.ReadLinesFunc = func(
		ctx context.Context, region image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if level == ports.TextAccurate {
			accurate.Add(1)

			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		return read(ctx, region, level)
	}

	preparing := make(chan struct{})
	sim.vision.Preparing = preparing

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)
	vimFrameShows(sim, "the preparation said on screen", func(f ports.VimFrame) bool {
		return strings.HasPrefix(f.Notice, "Preparing text recognition")
	})

	if n := accurate.Load(); n != 0 {
		t.Fatalf("%d accurate reads started before text recognition was prepared", n)
	}

	close(preparing)
	vimFrameShows(sim, "the notice gone while the read runs", func(f ports.VimFrame) bool {
		return f.Notice == "" && strings.Contains(f.Status.Right, "reading")
	})

	close(release)
	vimFrameShows(sim, "the read landed", func(f ports.VimFrame) bool {
		return !strings.Contains(f.Status.Right, "reading")
	})

	if n := accurate.Load(); n != 1 {
		t.Fatalf("got %d accurate reads once text recognition was prepared, want 1", n)
	}
}

func TestSimulation_VimScrollWhilePreparing(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	var accurate atomic.Int32

	read := sim.vision.ReadLinesFunc
	sim.vision.ReadLinesFunc = func(
		ctx context.Context, region image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if level == ports.TextAccurate {
			accurate.Add(1)
		}

		return read(ctx, region, level)
	}

	preparing := make(chan struct{})
	sim.vision.Preparing = preparing

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	asked := sim.vision.PrepareCallCount()

	sim.press("Ctrl+d")
	sim.waitFor("the scrolled screen's read waiting on the preparation", func() bool {
		return sim.vision.PrepareCallCount() > asked
	})
	vimFrameShows(sim, "the preparation still said on screen", func(f ports.VimFrame) bool {
		return strings.HasPrefix(f.Notice, "Preparing text recognition")
	})

	close(preparing)
	vimFrameShows(sim, "the read landed", func(f ports.VimFrame) bool {
		return f.Notice == "" && !strings.Contains(f.Status.Right, "reading")
	})
	time.Sleep(vimScrollGapForTest)

	if n := accurate.Load(); n != 1 {
		t.Fatalf("got %d accurate reads, want only the scrolled screen's", n)
	}
}

func TestSimulation_VimSilentSlowRead(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	var accurate atomic.Int32

	release := make(chan struct{})

	sim.vision.ReadLinesFunc = func(
		ctx context.Context, _ image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if level == ports.TextAccurate {
			accurate.Add(1)

			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		return [][]ports.TextPiece{
			{{Text: vimWordFile, Bounds: image.Rect(100, 100, 160, 130)}},
		}, nil
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)
	sim.waitFor("the accurate read started", func() bool { return accurate.Load() == 1 })
	time.Sleep(vimSlowReadForTest)

	frame, ok := sim.overlay.lastVimFrame()
	if !ok || frame.Notice != "" {
		t.Fatalf("a slow accurate read with nothing compiling showed the notice %q", frame.Notice)
	}

	close(release)
	vimFrameShows(sim, "the read landed", func(f ports.VimFrame) bool {
		return !strings.Contains(f.Status.Right, "reading")
	})
}

// vimSlowReadForTest outlasts how long an accurate read runs before a newer
// screen stops canceling it (vimRefineLetFinish).
const vimSlowReadForTest = 1600 * time.Millisecond

func TestSimulation_VimJumpByLabel(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
		vimWordExit: image.Rect(100, 200, 160, 230),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("s", "e", "x", "i", "Return")
	vimFrameShows(sim, "cursor on the E of Exit", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 200, 115, 230) && len(f.Labels) == 0
	})

	// e matches three times, and the third match would get d after a and s. d
	// follows the e of Edit, so it's not a label and adds to the text.
	sim.press("s", "e")
	vimFrameShows(sim, "a label on each e, none of them d", func(f ports.VimFrame) bool {
		return len(f.Labels) == 3 && !slices.ContainsFunc(f.Labels, func(l ports.VimLabel) bool {
			return l.Text == "d"
		})
	})

	sim.press("d")
	vimFrameShows(sim, "d narrowed the jump to Edit", func(f ports.VimFrame) bool {
		return strings.Contains(f.Status.Text, "sed") && len(f.Matches) == 1
	})
	sim.press("Escape")

	// k leaves the machine on the first column, which the jump below must
	// replace.
	sim.press("k")
	vimFrameShows(sim, "cursor on the F of File", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(100, 100, 115, 130)
	})

	sim.press("s", "i", "t", "x", "Backspace")
	vimFrameShows(sim, "a label on each it", func(f ports.VimFrame) bool {
		return len(f.Labels) == 2 && len(f.Matches) == 2
	})

	frame, _ := sim.overlay.lastVimFrame()
	for _, label := range frame.Labels {
		if label.Bounds.Min.Y == 100 {
			sim.press(label.Text)
		}
	}

	vimFrameShows(sim, "cursor on the i of Edit", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(230, 100, 245, 130)
	})

	sim.press("j")
	vimFrameShows(sim, "cursor on the t of Exit, a shorter line", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(145, 200, 160, 230)
	})

	sim.press("k")
	vimFrameShows(sim, "cursor back on the i of Edit", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(230, 100, 245, 130)
	})
}

func TestSimulation_VimScroll(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	var reads atomic.Int32

	read := sim.vision.ReadLinesFunc
	sim.vision.ReadLinesFunc = func(
		ctx context.Context, region image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if level == ports.TextFast {
			reads.Add(1)
		}

		return read(ctx, region, level)
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("Ctrl+d")
	sim.waitFor("the app scrolled down", func() bool {
		scrolls := sim.ax.recordedScrolls()

		return len(scrolls) == 1 && scrolls[0].Y < 0
	})
	sim.waitFor("the screen read again", func() bool { return reads.Load() >= 2 })
}

func TestSimulation_VimCommandLineJK(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("Shift+;", "j", "k")
	vimFrameShows(sim, "j and k on the command line", func(f ports.VimFrame) bool {
		return strings.Contains(f.Status.Text, ":jk")
	})

	if scrolls := sim.ax.recordedScrolls(); len(scrolls) != 0 {
		t.Fatalf("typing on the command line scrolled the app %v", scrolls)
	}
}

func TestSimulation_VimScrollSideways(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("z", "l")
	sim.waitFor(
		"the app scrolled sideways",
		func() bool { return len(sim.ax.recordedScrolls()) == 1 },
	)

	// A scroll key right after a scroll is a repeat and gets dropped.
	time.Sleep(vimScrollSettleForTest)
	sim.press("3", "z")
	vimFrameShows(sim, "the count and z waiting", func(f ports.VimFrame) bool {
		return strings.Contains(f.Status.Text, "3z")
	})

	sim.press("l")
	sim.waitFor("the app scrolled sideways by the count", func() bool {
		return len(sim.ax.recordedScrolls()) == 2
	})

	scrolls := sim.ax.recordedScrolls()
	if scrolls[0].Y != 0 || scrolls[0].X == 0 || scrolls[1].Y != 0 ||
		scrolls[1].X*scrolls[1].X >= scrolls[0].X*scrolls[0].X {
		t.Fatalf("zl then 3zl scrolled %v, want sideways and 3zl shorter", scrolls)
	}
}

func TestSimulation_VimCenterLine(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("z", "z")
	sim.waitFor("the app scrolled", func() bool { return len(sim.ax.recordedScrolls()) == 1 })

	want := image.Pt(0, (simScreen.Dy()-30)/2-100)
	if got := sim.ax.recordedScrolls()[0]; got != want {
		t.Fatalf("zz scrolled %v, want %v", got, want)
	}
}

func TestSimulation_VimDotRepeat(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("0", "w", "c", "i", "w", "x", "Escape")
	vimFrameShows(sim, "back to normal mode", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimNormalMode
	})

	sim.press("0", ".")

	change := []string{vimKeyExtend, vimKeyExtend, vimKeyExtend, vimKeyExtend, "x"}
	sim.waitFor("the change repeated on File", func() bool {
		return slices.Equal(sim.keyFeed.FedKeys(), slices.Concat(change, change))
	})

	clicks := sim.ax.recordedClicks()
	if len(clicks) != 2 || clicks[1].point != image.Pt(103, 115) {
		t.Fatalf(". did not click the caret before File: %v", clicks)
	}

	vimFrameShows(sim, "normal mode after the repeat", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimNormalMode
	})

	// 2. is 2ciw over File and the spaces after it, with the x typed again.
	sim.press("0", "2", ".")
	sim.waitFor("the change repeated with the count", func() bool {
		fed := sim.keyFeed.FedKeys()
		if len(fed) <= 2*len(change) ||
			!slices.Equal(fed[:2*len(change)], slices.Concat(change, change)) {
			return false
		}

		third := fed[2*len(change):]
		selected := third[:len(third)-1]

		return len(selected) > len(change)-1 && third[len(third)-1] == "x" &&
			!slices.ContainsFunc(selected, func(k string) bool { return k != vimKeyExtend })
	})
}

// vimScrollSettleForTest is longer than vim waits after a scroll before it
// takes another scroll key.
const vimScrollSettleForTest = 200 * time.Millisecond

// TestSimulation_VimFastScrollRepeat holds a scroll key. Each scroll holds the
// keyboard until the screen is read again, and queued repeats would keep
// scrolling after release. Repeats that come before a scroll finishes are
// dropped, and a later press scrolls again.
func TestSimulation_VimFastScrollRepeat(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("Ctrl+d", "Ctrl+d", "Ctrl+d", "Ctrl+d", "Ctrl+d")
	sim.waitFor("one scroll", func() bool { return len(sim.ax.recordedScrolls()) >= 1 })

	if scrolls := sim.ax.recordedScrolls(); len(scrolls) != 1 {
		t.Fatalf("five repeats in a row scrolled %d times, want 1", len(scrolls))
	}

	time.Sleep(vimScrollSettleForTest)
	sim.press("Ctrl+d")
	sim.waitFor(
		"a later press scrolling again",
		func() bool { return len(sim.ax.recordedScrolls()) == 2 },
	)
}

// vimScrollGapForTest paces scroll keys just slower than the fastest scroll
// vim takes.
const vimScrollGapForTest = 190 * time.Millisecond

// vimReadGate holds fast reads after an activation until released or
// canceled, like a read of a screen still settling, and counts how each
// ended.
type vimReadGate struct {
	armed     atomic.Bool
	release   chan struct{}
	started   atomic.Int32
	canceled  atomic.Int32
	completed atomic.Int32
	accurate  atomic.Int32
}

// gateVimReads wraps the fake's reads. Reads pass through until the gate is
// armed.
func gateVimReads(sim *simHarness) *vimReadGate {
	gate := &vimReadGate{release: make(chan struct{})}

	read := sim.vision.ReadLinesFunc
	sim.vision.ReadLinesFunc = func(
		ctx context.Context, region image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if level == ports.TextAccurate {
			gate.accurate.Add(1)
		}

		if level == ports.TextFast && !region.Empty() && gate.armed.Load() {
			gate.started.Add(1)

			select {
			case <-gate.release:
			case <-ctx.Done():
				gate.canceled.Add(1)

				return nil, ctx.Err()
			}

			gate.completed.Add(1)
		}

		return read(ctx, region, level)
	}

	return gate
}

// TestSimulation_VimOneScrollRead fakes a read that keeps capturing briefly
// after cancel, as KDE does while it holds the screen cast session. The next
// scroll's read and a key's read both wait for it, or their capture can't take
// the session.
func TestSimulation_VimOneScrollRead(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	var (
		armed, inFlight, overlapped, finished atomic.Int32
		release                               = make(chan struct{})
	)

	read := sim.vision.ReadLinesFunc
	sim.vision.ReadLinesFunc = func(
		ctx context.Context, region image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if level != ports.TextFast || region.Empty() || armed.Load() == 0 {
			return read(ctx, region, level)
		}

		if inFlight.Add(1) > 1 {
			overlapped.Add(1)
		}

		defer func() {
			inFlight.Add(-1)
			finished.Add(1)
		}()

		select {
		case <-release:
			return read(ctx, region, level)
		case <-ctx.Done():
			time.Sleep(vimLingeringCapture)

			return nil, ctx.Err()
		}
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	armed.Store(1)
	sim.press("Ctrl+d")
	time.Sleep(vimScrollGapForTest)
	sim.press("Ctrl+d")
	time.Sleep(vimScrollGapForTest)

	// The key reads under the handler lock, so a timer releases the gate once
	// the canceled read has lingered.
	time.AfterFunc(vimScrollGapForTest, func() { close(release) })
	sim.press("w")
	sim.waitFor("the reads of both scrolls and the key's own finished", func() bool {
		return finished.Load() == 3
	})

	if n := overlapped.Load(); n != 0 {
		t.Fatalf("%d reads of a scrolled screen started while another was still capturing", n)
	}
}

// vimLingeringCapture is how long a canceled read keeps capturing in
// TestSimulation_VimOneScrollRead.
const vimLingeringCapture = 60 * time.Millisecond

// TestSimulation_VimScrollRunEnd scrolls a long page. Each Ctrl+D scrolls at
// once and keeps the cursor's screen position, so the overlay doesn't blink.
// Each scroll cancels the previous screen's read.
func TestSimulation_VimScrollRunEnd(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})
	gate := gateVimReads(sim)

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)
	vimFrameShows(sim, "the activation's accurate read landed", func(f ports.VimFrame) bool {
		return !strings.Contains(f.Status.Right, "reading")
	})

	before, _ := sim.overlay.lastVimFrame()

	gate.armed.Store(true)

	for range 3 {
		sim.press("Ctrl+d")
		time.Sleep(vimScrollGapForTest)
	}

	if scrolls := len(sim.ax.recordedScrolls()); scrolls != 3 {
		t.Fatalf("three spaced Ctrl+D scrolled %d times, want 3", scrolls)
	}

	vimFrameShows(
		sim,
		"the overlay left in place while the page moves",
		func(f ports.VimFrame) bool {
			return strings.Contains(f.Status.Right, "reading") && !f.Cursor.Empty() &&
				f.Cursor == before.Cursor && f.Lens == before.Lens
		},
	)
	sim.waitFor("the reads of the two screens scrolled past canceled", func() bool {
		return gate.canceled.Load() == 2 && gate.started.Load() == 3
	})

	close(gate.release)
	vimFrameShows(sim, "the cursor back once the last screen is read", func(f ports.VimFrame) bool {
		return !f.Cursor.Empty() && !strings.Contains(f.Status.Right, "reading")
	})

	if n := gate.completed.Load(); n != 1 {
		t.Fatalf("%d reads of scrolled screens landed, want only the last", n)
	}

	if n := gate.accurate.Load(); n != 2 {
		t.Fatalf("read accurately %d times, want once for the activation and once after", n)
	}
}

func TestSimulation_VimAboveStatusBar(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})
	sim.overlay.vimStatusHeight = 30

	var (
		readMu sync.Mutex
		read   []image.Rectangle
	)

	words := sim.vision.ReadLinesFunc
	sim.vision.ReadLinesFunc = func(
		ctx context.Context, region image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if !region.Empty() {
			readMu.Lock()

			read = append(read, region)
			readMu.Unlock()
		}

		return words(ctx, region, level)
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	frame, _ := sim.overlay.lastVimFrame()

	readMu.Lock()
	defer readMu.Unlock()

	if len(read) == 0 {
		t.Fatal("vim read nothing")
	}

	want := image.Rect(
		frame.Region.Min.X,
		frame.Region.Min.Y,
		frame.Region.Max.X,
		frame.Region.Max.Y-30,
	)
	for _, region := range read {
		if region != want {
			t.Fatalf(
				"vim read %v, want %v, the window %v above its status bar",
				region,
				want,
				frame.Region,
			)
		}
	}
}

func TestSimulation_VimLineScrollOverlay(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})
	gate := gateVimReads(sim)

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	before, _ := sim.overlay.lastVimFrame()

	gate.armed.Store(true)
	sim.press("Ctrl+e")

	vimFrameShows(sim, "the cursor moved up with its text", func(f ports.VimFrame) bool {
		return strings.Contains(f.Status.Right, "reading") &&
			f.Cursor.Size() == before.Cursor.Size() &&
			f.Cursor.Min.X == before.Cursor.Min.X && f.Cursor.Min.Y < before.Cursor.Min.Y
	})

	close(gate.release)
}

// TestSimulation_VimKeyAfterScroll presses a motion right after
// a scroll, before the read. The key cancels the background read and reads the
// scrolled screen before it runs.
func TestSimulation_VimKeyAfterScroll(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})
	gate := gateVimReads(sim)

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	gate.armed.Store(true)
	sim.press("Ctrl+d")
	sim.waitFor("the background read running", func() bool { return gate.started.Load() == 1 })

	gate.armed.Store(false)
	sim.press("0", "w")
	sim.waitFor("the background read the key replaced canceled", func() bool {
		return gate.canceled.Load() == 1
	})

	vimFrameShows(sim, "the cursor on Edit in the text read", func(f ports.VimFrame) bool {
		return f.Cursor.In(image.Rect(200, 100, 260, 130))
	})
}

// TestSimulation_VimEscapeCancelsRead leaves right after a
// scroll. No accurate read follows.
func TestSimulation_VimEscapeCancelsRead(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})
	gate := gateVimReads(sim)

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)
	vimFrameShows(sim, "the activation's accurate read landed", func(f ports.VimFrame) bool {
		return !strings.Contains(f.Status.Right, "reading")
	})

	gate.armed.Store(true)
	sim.press("Ctrl+d")
	sim.waitFor("the background read running", func() bool { return gate.started.Load() == 1 })

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
	sim.waitFor("the read canceled", func() bool { return gate.canceled.Load() == 1 })

	time.Sleep(vimScrollGapForTest)

	if n := gate.accurate.Load(); n != 1 {
		t.Fatalf("read accurately %d times, want only the activation's", n)
	}
}

// TestSimulation_VimAccurateReadScrolled scrolls the app while an accurate
// read runs. That read is canceled and a new one starts for the scrolled
// screen.
func TestSimulation_VimAccurateReadScrolled(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	var accurate, canceled atomic.Int32

	read := sim.vision.ReadLinesFunc
	sim.vision.ReadLinesFunc = func(
		ctx context.Context, region image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if level == ports.TextAccurate && accurate.Add(1) == 1 {
			<-ctx.Done()
			canceled.Add(1)

			return nil, ctx.Err()
		}

		return read(ctx, region, level)
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)
	sim.waitFor(
		"the activation's accurate read running",
		func() bool { return accurate.Load() == 1 },
	)

	sim.press("Ctrl+d")
	sim.waitFor("that read canceled", func() bool { return canceled.Load() == 1 })
	sim.waitFor(
		"an accurate read of the scrolled screen",
		func() bool { return accurate.Load() == 2 },
	)
	vimFrameShows(sim, "it landed", func(f ports.VimFrame) bool {
		return !f.Cursor.Empty() && !strings.Contains(f.Status.Right, "reading")
	})
}

// TestSimulation_VimSlowAccurateRead scrolls after an accurate read
// has run past vimRefineLetFinish. The read finishes and the scrolled screen's
// read follows. Without that, a screen that keeps changing would cancel every
// read.
func TestSimulation_VimSlowAccurateRead(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	var accurate, canceled atomic.Int32

	release := make(chan struct{})

	read := sim.vision.ReadLinesFunc
	sim.vision.ReadLinesFunc = func(
		ctx context.Context, region image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if level == ports.TextAccurate && accurate.Add(1) == 1 {
			select {
			case <-release:
			case <-ctx.Done():
				canceled.Add(1)

				return nil, ctx.Err()
			}
		}

		return read(ctx, region, level)
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)
	sim.waitFor("the accurate read started", func() bool { return accurate.Load() == 1 })
	time.Sleep(vimSlowReadForTest)

	sim.press("Ctrl+d")
	time.Sleep(vimScrollGapForTest)

	if n := canceled.Load(); n != 0 {
		t.Fatal("a scroll canceled an accurate read past the point it is let finish")
	}

	close(release)
	sim.waitFor("an accurate read of the scrolled screen after it", func() bool {
		return accurate.Load() == 2
	})
}

func TestSimulation_VimCountCap(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		vimWordFile: image.Rect(100, 100, 160, 130),
		vimWordEdit: image.Rect(200, 100, 260, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("0", "9", "9", "9", "9", "9")
	vimFrameShows(sim, "count held at four digits", func(f ports.VimFrame) bool {
		return strings.Contains(f.Status.Text, "9999") && !strings.Contains(f.Status.Text, "99999")
	})

	sim.press("w")
	vimFrameShows(sim, "the motion ran", func(f ports.VimFrame) bool {
		return f.Status.Mode == vimNormalMode && !strings.Contains(f.Status.Text, "9999")
	})
}

func TestSimulation_VimContainers(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{
		"Menu":    image.Rect(100, 100, 160, 130),
		"Article": image.Rect(500, 100, 605, 130),
	})

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)

	sim.press("g", "g")
	vimFrameShows(sim, "the menu outlined", func(f ports.VimFrame) bool {
		return f.Container == image.Rect(100, 100, 160, 130)
	})

	sim.press("Ctrl+w", "l")
	vimFrameShows(sim, "the article outlined with the cursor in it", func(f ports.VimFrame) bool {
		return f.Container == image.Rect(500, 100, 605, 130) && f.Cursor.In(f.Container)
	})
}

// TestSimulation_VimAccurateReadSame fakes a platform whose accurate read
// matches the fast one, as on Windows and on Linux with no second language.
func TestSimulation_VimAccurateReadSame(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	sim.vision.AccurateReadSame = true

	var accurateReads atomic.Int32

	read := sim.vision.ReadLinesFunc
	sim.vision.ReadLinesFunc = func(
		ctx context.Context, region image.Rectangle, level ports.TextLevel,
	) ([][]ports.TextPiece, error) {
		if level == ports.TextAccurate {
			accurateReads.Add(1)
		}

		return read(ctx, region, level)
	}

	sim.vision.DetectSegmentsFunc = func(
		context.Context, image.Rectangle, config.HintsSegmentConfig,
	) ([]*element.Element, error) {
		icon, err := element.NewElement(
			"segment-icon",
			image.Rect(180, 100, 210, 130),
			element.RoleButton,
		)

		return []*element.Element{icon}, err
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)
	vimFrameShows(sim, "the refine landed", func(f ports.VimFrame) bool {
		return !strings.Contains(f.Status.Right, "reading")
	})

	sim.press("0", "w")
	vimFrameShows(
		sim,
		"the cursor on the icon beside the fast read's text",
		func(f ports.VimFrame) bool {
			return f.Cursor == image.Rect(180, 100, 210, 130)
		},
	)

	if n := accurateReads.Load(); n != 0 {
		t.Fatalf("read the screen accurately %d times where it reads the same as fast", n)
	}
}

func TestSimulation_VimReachesIcons(t *testing.T) {
	sim := vimHarness(t, map[string]image.Rectangle{vimWordFile: image.Rect(100, 100, 160, 130)})

	sim.vision.DetectSegmentsFunc = func(
		context.Context, image.Rectangle, config.HintsSegmentConfig,
	) ([]*element.Element, error) {
		icon, err := element.NewElement(
			"segment-icon",
			image.Rect(180, 100, 210, 130),
			element.RoleButton,
		)

		return []*element.Element{icon}, err
	}

	sim.pressHotkey(vimHotkey)
	sim.waitMode(domain.ModeVim)
	vimFrameShows(sim, "the accurate read landed", func(f ports.VimFrame) bool {
		return !strings.Contains(f.Status.Right, "reading")
	})

	sim.press("y", "y")
	sim.waitFor("the line copied without the icon", func() bool {
		return slices.Equal(sim.clipboard.Written(), []string{vimWordFile})
	})

	sim.press("0", "w")
	vimFrameShows(sim, "the cursor on the icon", func(f ports.VimFrame) bool {
		return f.Cursor == image.Rect(180, 100, 210, 130)
	})

	sim.press("Return")
	sim.waitFor("the icon clicked", func() bool {
		clicks := sim.ax.recordedClicks()

		return len(clicks) == 1 && clicks[0].point == image.Pt(195, 115)
	})
}
