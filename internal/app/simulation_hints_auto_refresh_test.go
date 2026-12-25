package app_test

import (
	"context"
	"fmt"
	"image"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// autoRefreshQuiet is how long a journey watches for a scan that must not
// happen. It is longer than the debounce and the first recheck together.
const autoRefreshQuiet = 600 * time.Millisecond

// autoRefreshConfig turns hints auto-refresh on and binds hintsHotkey to
// activation.
func autoRefreshConfig(activation string) *config.Config {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{activation}
	cfg.Hints.AutoRefresh.Enabled = true

	return cfg
}

// openAutoRefreshHints opens hints and waits for the labels, and for the
// observer when auto_refresh is on. A change emitted before it arms is dropped.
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

func TestSimulation_AutoRefreshTriggers(t *testing.T) {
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
			// The app gets Mission Control events only with detection on.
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

func TestSimulation_AutoRefreshWhileOpen(t *testing.T) {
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

func TestSimulation_AutoRefreshBurst(t *testing.T) {
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints"), threeButtons(t))
	scans := scanCount(sim)

	// 5 ms apart, so all ten land inside one 150 ms window. A refresh that
	// skipped the window would scan between them.
	for range 10 {
		sim.watcher.EmitUIChanged()
		time.Sleep(5 * time.Millisecond)
	}

	sim.waitFor("the burst's scan", func() bool { return scanCount(sim) > scans })

	// Rechecks after a scan run 250 ms apart at the earliest. Another scan in
	// this window is the burst scanning twice.
	time.Sleep(150 * time.Millisecond)

	if got := scanCount(sim) - scans; got != 1 {
		t.Fatalf("a burst of 10 notifications ran %d scans, want 1", got)
	}
}

func TestSimulation_AutoRefreshWhileTyping(t *testing.T) {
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

func TestSimulation_AutoRefreshHeldScan(t *testing.T) {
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

func TestSimulation_AutoRefreshSessionFlags(t *testing.T) {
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

func TestSimulation_AutoRefreshEmptyScan(t *testing.T) {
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

func TestSimulation_AutoRefreshReloadOff(t *testing.T) {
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

func TestSimulation_AutoRefreshOff(t *testing.T) {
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

// TestSimulation_AutoRefreshUnwatchable uses a watcher with no UI-change
// source, as on Linux without an AT-SPI bus.
func TestSimulation_AutoRefreshUnwatchable(t *testing.T) {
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

// settleWindow is long enough for all the rechecks after a scan to run, with
// room for a slow test machine.
const settleWindow = 2500 * time.Millisecond

func TestSimulation_AutoRefreshRecheck(t *testing.T) {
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

func TestSimulation_AutoRefreshStillPage(t *testing.T) {
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints"), threeButtons(t))
	scans := scanCount(sim)

	sim.watcher.EmitUIChanged()
	time.Sleep(settleWindow)

	if got := scanCount(sim) - scans; got != 2 {
		t.Fatalf("a still page ran %d scans, want the scan and 1 recheck", got)
	}
}

// TestSimulation_AutoRefreshJitter moves the
// target by a pixel between captures, as screen detection does.
func TestSimulation_AutoRefreshJitter(t *testing.T) {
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

func TestSimulation_AutoRefreshBurstNewFlags(t *testing.T) {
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

func TestSimulation_AutoRefreshScroll(t *testing.T) {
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

func TestSimulation_AutoRefreshSearchBox(t *testing.T) {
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

func TestSimulation_AutoRefreshSearchSession(t *testing.T) {
	sim := openAutoRefreshHints(t, autoRefreshConfig("hints --search"), threeButtons(t))
	sim.waitFor("search input asked for", func() bool {
		return sim.overlay.searchInputAskCount() > 0
	})

	scans := scanCount(sim)

	sim.watcher.EmitUIChanged()
	sim.waitFor("the automatic scan", func() bool { return scanCount(sim) > scans })
}

func TestSimulation_AutoRefreshEmptyRewatch(t *testing.T) {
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

// TestSimulation_AutoRefreshMidRecheck emits
// the change after the recheck has read the targets.
func TestSimulation_AutoRefreshMidRecheck(t *testing.T) {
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

// TestSimulation_AutoRefreshSearchCancel confirms a search with two matches,
// which leaves a label owed until the cancel puts every hint back.
func TestSimulation_AutoRefreshSearchCancel(t *testing.T) {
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
