package app_test

import (
	"context"
	"fmt"
	"image"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/element"
)

// autoRefreshQuiet is how long a journey watches for a scan that must not
// happen. It covers the debounce and the first settle check, so a refresh the
// hold failed to stop would have run by then.
const autoRefreshQuiet = 600 * time.Millisecond

// autoRefreshConfig turns hints auto-refresh on and binds hintsHotkey to
// activation.
func autoRefreshConfig(activation string) *config.Config {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{activation}
	cfg.Hints.AutoRefresh.Enabled = true

	return cfg
}

// openAutoRefreshHints opens hints over elements and waits for their labels.
// With auto_refresh on it also waits for the observer, because the labels are
// drawn before auto-refresh arms, and a change emitted earlier is dropped.
func openAutoRefreshHints(
	t *testing.T,
	cfg *config.Config,
	elements []*element.Element,
) *simHarness {
	t.Helper()

	sim := newSimHarness(t, cfg, elements)
	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("the first labels drawn", func() bool {
		return len(sim.overlay.lastHintLabels()) == len(elements)
	})

	if cfg.Hints.AutoRefresh.Enabled {
		sim.waitFor("the observer watching", sim.watcher.WatchingUI)
	}

	return sim
}

// scanCount is how many element scans the app has run.
func scanCount(sim *simHarness) int {
	return len(sim.ax.scanFilters())
}

// buttonRow builds 40 fixture buttons in two rows, enough that some labels run
// two keys and a prefix can be typed.
func buttonRow(t *testing.T) []*element.Element {
	t.Helper()

	elements := make([]*element.Element, 40)
	for i := range elements {
		x := 20 + (i%20)*90
		y := 100 + (i/20)*60
		elements[i] = simElement(t, fmt.Sprintf("button-%d", i),
			image.Rect(x, y, x+80, y+40), fmt.Sprintf("Button %d", i))
	}

	return elements
}

// typeLabelPrefix types the first key of a label longer than one key, waits
// for the overlay to draw it as matched, and returns it.
func typeLabelPrefix(t *testing.T, sim *simHarness) string {
	t.Helper()

	for _, label := range sim.overlay.lastHintLabels() {
		if len(label) < 2 {
			continue
		}

		prefix := label[:1]
		sim.typeLabel(prefix)
		sim.waitFor("the typed prefix drawn", func() bool { return prefixDrawn(sim, prefix) })

		return prefix
	}

	t.Fatal("every label is one key long, so no prefix can be typed")

	return ""
}

// prefixDrawn reports whether the overlay draws prefix as a matched prefix.
func prefixDrawn(sim *simHarness, prefix string) bool {
	drawn := slices.Collect(maps.Values(sim.overlay.lastHintMatchedPrefixes()))

	return slices.Contains(drawn, prefix)
}

// scrollDown runs the scroll_down action.
func scrollDown(sim *simHarness) {
	if resp := sim.action("scroll_down"); !resp.Success {
		sim.t.Fatalf("scroll_down failed: %s", resp.Message)
	}
}

// TestSimulation_HintsAutoRefreshFollowsEachTrigger covers every event that
// scans an open hints session again: a change the accessibility observer
// reports, a switch of the front application, a menu opening or closing,
// Mission Control opening or closing, and a scroll Neru performs. Each one
// labels an element that appeared after the hints were drawn.
func TestSimulation_HintsAutoRefreshFollowsEachTrigger(t *testing.T) {
	triggers := []struct {
		name string
		fire func(sim *simHarness)
	}{
		{"accessibility notification", func(sim *simHarness) { sim.watcher.EmitUIChanged() }},
		{"front application switch", func(sim *simHarness) {
			sim.watcher.EmitFrontAppSwitch("Notification Center", "com.apple.notificationcenterui")
		}},
		{"menu tracking change", func(sim *simHarness) { sim.watcher.EmitMenuTrackingChanged() }},
		{"Mission Control opening", func(sim *simHarness) {
			sim.watcher.EmitMissionControlActivated()
		}},
		{"Mission Control closing", func(sim *simHarness) {
			sim.watcher.EmitMissionControlDeactivated()
		}},
		{"scroll action", scrollDown},
	}

	for _, trigger := range triggers {
		t.Run(trigger.name, func(t *testing.T) {
			// Mission Control events reach the app only with detection on.
			cfg := autoRefreshConfig("hints")
			cfg.Hints.DetectMissionControl = true

			save := simElement(t, "save", image.Rect(100, 100, 220, 140), "Save")
			sim := openAutoRefreshHints(t, cfg, []*element.Element{save})

			sim.ax.setElements([]*element.Element{
				save,
				simElement(t, "cancel", image.Rect(300, 100, 420, 140), "Cancel"),
			})

			trigger.fire(sim)

			sim.waitFor("the new element labeled", func() bool {
				return len(sim.overlay.lastHintLabels()) == 2
			})

			if mode := sim.app.CurrentMode(); mode != domain.ModeHints {
				t.Fatalf("the refresh left hints for %v", mode)
			}
		})
	}
}

// TestSimulation_HintsAutoRefreshWatchesOnlyWhileHintsAreOpen covers the
// observer's lifetime. Opening hints points it at the focused application,
// and leaving hints stops it, so nothing is watched while Neru is idle.
func TestSimulation_HintsAutoRefreshWatchesOnlyWhileHintsAreOpen(t *testing.T) {
	sim := newSimHarness(t, autoRefreshConfig("hints"), threeButtons(t))

	if sim.watcher.WatchingUI() {
		t.Fatal("the observer watched before hints opened")
	}

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("the observer watching", sim.watcher.WatchingUI)

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)
	sim.waitFor("the observer stopped", func() bool { return !sim.watcher.WatchingUI() })

	scans := scanCount(sim)

	sim.watcher.EmitUIChanged()
	time.Sleep(autoRefreshQuiet)

	if got := scanCount(sim); got != scans {
		t.Fatalf("a change after hints closed ran %d scans", got-scans)
	}
}

// TestSimulation_HintsAutoRefreshCollapsesABurstIntoOneScan covers the
// debounce. A page load posts many notifications in a row, and they cost one
// scan, not one each.
func TestSimulation_HintsAutoRefreshCollapsesABurstIntoOneScan(t *testing.T) {
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints"), threeButtons(t))
	scans := scanCount(sim)

	// 5 ms apart, so all ten arrive inside one 150 ms window, but a refresh
	// that did not wait for the window would scan between them.
	for range 10 {
		sim.watcher.EmitUIChanged()
		time.Sleep(5 * time.Millisecond)
	}

	sim.waitFor("the burst's scan", func() bool { return scanCount(sim) > scans })

	// The settle checks that follow a scan run 250 ms apart at the earliest,
	// so anything more inside this window is the burst scanning twice.
	time.Sleep(150 * time.Millisecond)

	if got := scanCount(sim) - scans; got != 1 {
		t.Fatalf("a burst of 10 notifications ran %d scans, want 1", got)
	}
}

// TestSimulation_HintsAutoRefreshHoldsWhileALabelIsTyped covers typing. A
// refresh would replace the hints under a half-typed label, so a change that
// arrives then waits. The typed prefix stays, and no scan runs.
func TestSimulation_HintsAutoRefreshHoldsWhileALabelIsTyped(t *testing.T) {
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints"), buttonRow(t))
	prefix := typeLabelPrefix(t, sim)

	scans := scanCount(sim)

	sim.watcher.EmitUIChanged()
	time.Sleep(autoRefreshQuiet)

	if got := scanCount(sim); got != scans {
		t.Fatalf("a change while a label was typed ran %d scans", got-scans)
	}

	if !prefixDrawn(sim, prefix) {
		t.Fatalf("the typed prefix %q is gone after the change", prefix)
	}
}

// TestSimulation_HintsAutoRefreshRunsAHeldScanOnceTheLabelIsGone covers a
// label abandoned after a change was held for it, by a backspace that empties
// it or a key that matches nothing. The held scan runs then, rather than
// waiting for the next change the app reports.
func TestSimulation_HintsAutoRefreshRunsAHeldScanOnceTheLabelIsGone(t *testing.T) {
	abandons := []struct {
		name string
		keys []string
	}{
		{"backspace", []string{"Backspace"}},
		// No label on the fixture starts with a digit.
		{"a key that matches nothing", []string{"9"}},
	}

	for _, abandon := range abandons {
		t.Run(abandon.name, func(t *testing.T) {
			sim := openAutoRefreshHints(t, autoRefreshConfig("hints"), buttonRow(t))
			typeLabelPrefix(t, sim)

			scans := scanCount(sim)

			sim.watcher.EmitUIChanged()
			time.Sleep(autoRefreshQuiet)

			if got := scanCount(sim); got != scans {
				t.Fatalf("a change while a label was typed ran %d scans", got-scans)
			}

			sim.press(abandon.keys...)
			sim.waitFor("the held scan", func() bool { return scanCount(sim) > scans })

			if mode := sim.app.CurrentMode(); mode != domain.ModeHints {
				t.Fatalf("abandoning the label left hints for %v", mode)
			}
		})
	}
}

// TestSimulation_HintsAutoRefreshKeepsTheSessionFlags covers a refresh in a
// session opened with --role. The automatic scan is handed the same filter
// the session was opened with.
func TestSimulation_HintsAutoRefreshKeepsTheSessionFlags(t *testing.T) {
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints --role button"), threeButtons(t))
	scans := scanCount(sim)

	sim.watcher.EmitUIChanged()
	sim.waitFor("the automatic scan", func() bool { return scanCount(sim) > scans })

	filters := sim.ax.scanFilters()
	opened, refreshed := filters[0].Roles, filters[len(filters)-1].Roles

	if !slices.Equal(refreshed, opened) {
		t.Fatalf("the automatic scan used roles %v, want the session's %v", refreshed, opened)
	}
}

// TestSimulation_HintsAutoRefreshKeepsTheSessionOnAnEmptyScan covers a page
// caught mid-load. An automatic scan that finds nothing keeps hints open, and
// the next change labels what loaded.
func TestSimulation_HintsAutoRefreshKeepsTheSessionOnAnEmptyScan(t *testing.T) {
	save := simElement(t, "save", image.Rect(100, 100, 220, 140), "Save")
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints"), []*element.Element{save})
	scans := scanCount(sim)

	sim.ax.setElements(nil)
	sim.watcher.EmitUIChanged()
	sim.waitFor("the empty scan", func() bool { return scanCount(sim) > scans })

	if mode := sim.app.CurrentMode(); mode != domain.ModeHints {
		t.Fatalf("an empty automatic scan left hints for %v", mode)
	}

	sim.ax.setElements([]*element.Element{save})
	sim.watcher.EmitUIChanged()
	sim.waitFor("the loaded element labeled", func() bool {
		return len(sim.overlay.lastHintLabels()) == 1
	})
}

// TestSimulation_HintsAutoRefreshStopsWhenAReloadTurnsItOff covers a reload
// turning auto_refresh off while hints are open. The observer stops, a change
// after that scans nothing, and hints opened again do not watch.
func TestSimulation_HintsAutoRefreshStopsWhenAReloadTurnsItOff(t *testing.T) {
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints"), threeButtons(t))
	sim.waitFor("the observer watching", sim.watcher.WatchingUI)

	setErr := sim.app.SetConfigField(context.Background(), "hints.auto_refresh.enabled", "false")
	if setErr != nil {
		t.Fatalf("SetConfigField() error = %v", setErr)
	}

	sim.waitFor("the observer stopped", func() bool { return !sim.watcher.WatchingUI() })

	scans := scanCount(sim)

	sim.watcher.EmitUIChanged()
	time.Sleep(autoRefreshQuiet)

	if got := scanCount(sim); got != scans {
		t.Fatalf("a change after auto_refresh was turned off ran %d scans", got-scans)
	}

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)

	if sim.watcher.WatchingUI() {
		t.Fatal("hints opened after the reload watched with auto_refresh off")
	}
}

// TestSimulation_HintsAutoRefreshOffNeverWatches covers the option switched
// off. A whole session, from opening hints through a typed and erased label to
// leaving, never calls the watcher, and a change scans nothing.
func TestSimulation_HintsAutoRefreshOffNeverWatches(t *testing.T) {
	cfg := autoRefreshConfig("hints")
	cfg.Hints.AutoRefresh.Enabled = false
	sim := openAutoRefreshHints(t, cfg, buttonRow(t))

	scans := scanCount(sim)

	sim.watcher.EmitUIChanged()
	time.Sleep(autoRefreshQuiet)

	if got := scanCount(sim); got != scans {
		t.Fatalf("a change with auto_refresh off ran %d scans", got-scans)
	}

	typeLabelPrefix(t, sim)
	sim.press("Backspace")
	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	if watches, stops := sim.watcher.UIWatchCalls(), sim.watcher.UIStopCalls(); watches+stops != 0 {
		t.Fatalf("a session with auto_refresh off called the watcher %d times to watch "+
			"and %d times to stop, want none", watches, stops)
	}
}

// TestSimulation_HintsAutoRefreshStaysOffWhereTheUICannotBeWatched covers a
// watcher with no UI-change source, as on Linux without an AT-SPI bus. With
// auto_refresh on, a change scans nothing, and two refresh_hints in a row
// each scan at once with nothing held over for later.
func TestSimulation_HintsAutoRefreshStaysOffWhereTheUICannotBeWatched(t *testing.T) {
	cfg := autoRefreshConfig("hints")
	cfg.Hints.Hotkeys[refreshHintsKey] = config.StringOrStringArray{"action refresh_hints"}

	sim := newSimHarness(t, cfg, threeButtons(t))
	sim.watcher.RefuseUIWatch()

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("the first labels drawn", func() bool {
		return len(sim.overlay.lastHintLabels()) == 3
	})

	scans := scanCount(sim)

	sim.watcher.EmitUIChanged()
	time.Sleep(autoRefreshQuiet)

	if got := scanCount(sim); got != scans {
		t.Fatalf("a change with no UI watch ran %d scans", got-scans)
	}

	for range 2 {
		if resp := runRefreshHints(sim); !resp.Success {
			t.Fatalf("refresh_hints failed: %s", resp.Message)
		}
	}

	if got := scanCount(sim) - scans; got != 2 {
		t.Fatalf("two refresh_hints ran %d scans at once, want 2", got)
	}

	time.Sleep(autoRefreshQuiet)

	if got := scanCount(sim) - scans; got != 2 {
		t.Fatalf("two refresh_hints ran %d scans in all, want 2", got)
	}
}

// settleWindow is long enough for the settle recheck after a scan to have run
// every check it may run, with room for a slow test machine.
const settleWindow = 2500 * time.Millisecond

// TestSimulation_HintsAutoRefreshRechecksAChangingPageAFewTimes covers a page
// that is still rendering. Every recheck finds the element moved, and the
// rechecks still stop after three, so a page that never settles costs a fixed
// number of walks rather than one every few seconds for as long as hints stay
// open.
func TestSimulation_HintsAutoRefreshRechecksAChangingPageAFewTimes(t *testing.T) {
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints"), threeButtons(t))

	var shift int

	sim.ax.setScanGate(func() {
		shift++
		sim.ax.setElements([]*element.Element{
			simElement(t, "moving", image.Rect(100+shift, 100, 220+shift, 140), "Moving"),
		})
	})

	scans := scanCount(sim)

	sim.watcher.EmitUIChanged()
	time.Sleep(settleWindow)

	if got := scanCount(sim) - scans; got != 4 {
		t.Fatalf("a page that kept changing ran %d scans, want the scan and 3 rechecks", got)
	}
}

// TestSimulation_HintsAutoRefreshStopsRecheckingAStillPage covers a page that
// finished rendering before the scan. The first recheck finds nothing changed
// and ends the rechecks.
func TestSimulation_HintsAutoRefreshStopsRecheckingAStillPage(t *testing.T) {
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints"), threeButtons(t))
	scans := scanCount(sim)

	sim.watcher.EmitUIChanged()
	time.Sleep(settleWindow)

	if got := scanCount(sim) - scans; got != 2 {
		t.Fatalf("a still page ran %d scans, want the scan and 1 recheck", got)
	}
}

// TestSimulation_HintsAutoRefreshStopsRecheckingAJitteryCapture covers a
// strategy that reads the screen. Detection rarely returns the same boxes
// twice, so every recheck finds the target moved by a pixel, and the rechecks
// still stop after three. Without the cap, a session left open would capture
// and detect again about once a second.
func TestSimulation_HintsAutoRefreshStopsRecheckingAJitteryCapture(t *testing.T) {
	sim := newSimHarness(t, autoRefreshConfig("hints --strategy contour"), nil)

	detect := sim.vision.DetectContoursFunc
	captures := 0
	sim.vision.DetectContoursFunc = func(
		ctx context.Context,
		bounds image.Rectangle,
		contour config.HintsContourConfig,
	) ([]*element.Element, error) {
		targets, err := detect(ctx, bounds, contour)
		if err != nil {
			return nil, err
		}

		captures++
		moved := targets[0].Bounds().Add(image.Pt(captures%2, 0))

		target, err := element.NewElement("jittery-target", moved, element.RoleButton)
		if err != nil {
			return nil, err
		}

		return []*element.Element{target}, nil
	}

	sim.desktop.focusWindow(image.Rect(100, 100, 900, 700))
	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.waitFor("the entry capture", func() bool {
		return len(sim.vision.onScreenAtCaptures()) == 1
	})
	sim.waitFor("the observer watching", sim.watcher.WatchingUI)

	sim.watcher.EmitUIChanged()
	time.Sleep(settleWindow)

	if got := len(sim.vision.onScreenAtCaptures()) - 1; got != 4 {
		t.Fatalf("a jittery capture ran %d captures, want the scan and 3 rechecks", got)
	}
}

// TestSimulation_HintsAutoRefreshKeepsANewActivationsFlagsDuringABurst covers
// a hints activation with flags of its own while a burst of changes is still
// waiting on the debounce. The activation scans with its own filter. Only a
// refresh of the session waits for the debounce, because the scan that runs
// when the window closes replays the session's flags.
func TestSimulation_HintsAutoRefreshKeepsANewActivationsFlagsDuringABurst(t *testing.T) {
	const buttonsHotkey = "Primary+Shift+B"

	cfg := autoRefreshConfig("hints")
	cfg.Hotkeys.Bindings[buttonsHotkey] = []string{"hints --role button"}

	sim := openAutoRefreshHints(t, cfg, threeButtons(t))
	opened := sim.ax.scanFilters()[0].Roles

	sim.watcher.EmitUIChanged()
	sim.pressHotkey(buttonsHotkey)

	sim.waitForWithin(300*time.Millisecond, "a scan with the activation's filter", func() bool {
		filters := sim.ax.scanFilters()

		return !slices.Equal(filters[len(filters)-1].Roles, opened)
	})
}

// TestSimulation_HintsAutoRefreshTreatsAScrollAsAnyOtherChange covers a scroll
// Neru performs while hints are open. It follows the same rules as a change
// the app reports, so with auto_refresh off it scans nothing, and with a label
// half typed it waits and the typed prefix stays.
func TestSimulation_HintsAutoRefreshTreatsAScrollAsAnyOtherChange(t *testing.T) {
	t.Run("auto_refresh off", func(t *testing.T) {
		cfg := autoRefreshConfig("hints")
		cfg.Hints.AutoRefresh.Enabled = false
		sim := openAutoRefreshHints(t, cfg, threeButtons(t))
		scans := scanCount(sim)

		scrollDown(sim)
		time.Sleep(autoRefreshQuiet)

		if got := scanCount(sim); got != scans {
			t.Fatalf("a scroll with auto_refresh off ran %d scans", got-scans)
		}
	})

	t.Run("a label typed", func(t *testing.T) {
		sim := openAutoRefreshHints(t, autoRefreshConfig("hints"), buttonRow(t))
		prefix := typeLabelPrefix(t, sim)

		scans := scanCount(sim)

		scrollDown(sim)
		time.Sleep(autoRefreshQuiet)

		if got := scanCount(sim); got != scans {
			t.Fatalf("a scroll while a label was typed ran %d scans", got-scans)
		}

		if !prefixDrawn(sim, prefix) {
			t.Fatalf("the typed prefix %q is gone after the scroll", prefix)
		}
	})
}

// TestSimulation_HintsAutoRefreshKeepsASearchBoxOpenedBeforeTyping covers the
// moment after "/" opens the search box and before the first character. A
// change then waits, so the box stays open and the query typed next narrows
// the hints instead of being read as labels.
func TestSimulation_HintsAutoRefreshKeepsASearchBoxOpenedBeforeTyping(t *testing.T) {
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints"), threeButtons(t))

	sim.press("/")
	sim.waitFor("search input asked for", func() bool {
		return sim.overlay.searchInputAskCount() > 0
	})

	scans := scanCount(sim)

	sim.watcher.EmitUIChanged()
	time.Sleep(autoRefreshQuiet)

	if got := scanCount(sim); got != scans {
		t.Fatalf("a change with the search box open ran %d scans", got-scans)
	}

	sim.press("s", "a", "v")
	sim.waitFor("hints narrowed to the query", func() bool {
		return len(sim.overlay.lastHintLabels()) == 1
	})
}

// TestSimulation_HintsAutoRefreshScansASessionOpenedWithSearch covers hints
// opened with --search and nothing typed yet. The refresh opens the box again,
// so a change still scans.
func TestSimulation_HintsAutoRefreshScansASessionOpenedWithSearch(t *testing.T) {
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints --search"), threeButtons(t))
	sim.waitFor("search input asked for", func() bool {
		return sim.overlay.searchInputAskCount() > 0
	})

	scans := scanCount(sim)

	sim.watcher.EmitUIChanged()
	sim.waitFor("the automatic scan", func() bool { return scanCount(sim) > scans })
}

// TestSimulation_HintsAutoRefreshMovesTheWatchOnAnEmptyScan covers a switch
// to an app that has nothing to label yet, as one still loading. The scan
// finds nothing and keeps the session, and the watch still moves to the app
// that took focus, so that app's next change can fill the hints.
func TestSimulation_HintsAutoRefreshMovesTheWatchOnAnEmptyScan(t *testing.T) {
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints"), threeButtons(t))
	scans := scanCount(sim)
	watches := sim.watcher.UIWatchCalls()

	sim.ax.setElements(nil)
	sim.watcher.EmitFrontAppSwitch("Loading", "com.example.loading")
	sim.waitFor("the empty scan", func() bool { return scanCount(sim) > scans })
	sim.waitFor("the watch moved to the app that took focus", func() bool {
		return sim.watcher.UIWatchCalls() > watches
	})

	if mode := sim.app.CurrentMode(); mode != domain.ModeHints {
		t.Fatalf("an empty automatic scan left hints for %v", mode)
	}
}

// TestSimulation_HintsAutoRefreshKeepsAChangeThatArrivesDuringARecheck
// covers a notification that arrives while a settle recheck scans. The
// recheck finds the page unchanged, and the change still gets its own scan,
// because it arrived after the recheck read the targets.
func TestSimulation_HintsAutoRefreshKeepsAChangeThatArrivesDuringARecheck(t *testing.T) {
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints"), threeButtons(t))
	scans := scanCount(sim)

	automatic := 0
	sim.ax.setScanGate(func() {
		automatic++
		if automatic == 2 {
			sim.watcher.EmitUIChanged()
		}
	})

	sim.watcher.EmitUIChanged()
	time.Sleep(settleWindow)

	if got := scanCount(sim) - scans; got != 4 {
		t.Fatalf("a change during a recheck ran %d scans in all, want 4: "+
			"the scan, its recheck, the change's scan and its recheck", got)
	}
}

// TestSimulation_HintsAutoRefreshResumesAfterASearchIsCanceled covers a
// search confirm that matches several hints in a session with --action, so a
// label is owed, followed by a second search that is canceled. The cancel puts
// every hint back, so no label is owed any more and a change scans again.
func TestSimulation_HintsAutoRefreshResumesAfterASearchIsCanceled(t *testing.T) {
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints --action left_click"), threeButtons(t))

	sim.press("/")
	sim.waitFor("search input asked for", func() bool {
		return sim.overlay.searchInputAskCount() > 0
	})
	sim.press("s")
	sim.waitFor("hints narrowed to two matches", func() bool {
		return len(sim.overlay.lastHintLabels()) == 2
	})
	sim.press("Return")

	asks := sim.overlay.searchInputAskCount()
	sim.press("/")
	sim.waitFor("search input asked for again", func() bool {
		return sim.overlay.searchInputAskCount() > asks
	})
	sim.press("Escape")
	sim.waitFor("every hint back", func() bool {
		return len(sim.overlay.lastHintLabels()) == 3
	})

	scans := scanCount(sim)

	sim.watcher.EmitUIChanged()
	sim.waitFor("the automatic scan", func() bool { return scanCount(sim) > scans })
}
