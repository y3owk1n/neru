package app_test

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/domain/event"
)

// simEvents is a subscription to the app's event bus, opened before a journey
// starts so it sees every event the journey causes.
type simEvents struct {
	t      *testing.T
	events <-chan event.Event
	seq    uint64
}

func subscribeEvents(t *testing.T, sim *simHarness) *simEvents {
	t.Helper()

	events, stop := sim.app.Events().Subscribe(64)
	t.Cleanup(stop)

	return &simEvents{t: t, events: events}
}

// expect waits for the next events in order and compares everything but Seq,
// which it checks only rises, with nothing dropped.
func (s *simEvents) expect(want ...event.Event) {
	s.t.Helper()

	for _, wanted := range want {
		select {
		case got := <-s.events:
			if got.Seq <= s.seq || got.Dropped != 0 {
				s.t.Fatalf(
					"event %+v after seq %d, want a later seq with nothing dropped",
					got,
					s.seq,
				)
			}

			s.seq = got.Seq
			got.Seq = 0

			if got != wanted {
				s.t.Fatalf("event = %+v, want %+v", got, wanted)
			}
		case <-time.After(simWaitHeadroom):
			s.t.Fatalf("no event within %v, want %+v", simWaitHeadroom, wanted)
		}
	}
}

// expectNone fails on any event published within window.
func (s *simEvents) expectNone(window time.Duration) {
	s.t.Helper()

	select {
	case got := <-s.events:
		s.t.Fatalf("unexpected event %+v", got)
	case <-time.After(window):
	}
}

func modeEnter(mode string) event.Event {
	return event.Event{Name: event.ModeEnter, Mode: mode}
}

func modeExit(mode string, reason event.ExitReason) event.Event {
	return event.Event{Name: event.ModeExit, Mode: mode, Reason: reason}
}

func hintsSelection(action string, point image.Point) event.Event {
	return event.Event{Name: event.Select, Mode: domain.ModeNameHints, Action: action, Point: point}
}

func TestSimulation_EventsSelectionCompleted(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{"hints --action left_click"}

	sim := newSimHarness(t, cfg, threeButtons(t))
	events := subscribeEvents(t, sim)

	sim.pressHotkey(hintsHotkey)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	sim.typeLabel(sim.overlay.lastHintLabels()[0])
	sim.waitMode(domain.ModeIdle)

	completed := modeExit("hints", event.ExitCompleted)
	completed.Action = "left_click"

	clicked := sim.ax.recordedClicks()[0].point

	events.expect(modeEnter("hints"), hintsSelection("left_click", clicked), completed)
}

func TestSimulation_EventsSelectionNoAction(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{domain.ModeNameHints}

	save := simElement(t, "save", image.Rect(100, 100, 220, 140), "Save")
	sim := newSimHarness(t, cfg, []*element.Element{save})
	events := subscribeEvents(t, sim)

	sim.pressHotkey(hintsHotkey)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	sim.typeLabel(sim.overlay.lastHintLabels()[0])
	sim.waitFor(
		"cursor on the element",
		func() bool { return sim.cursor.position() == save.Center() },
	)

	events.expect(modeEnter("hints"), hintsSelection("", save.Center()))
	events.expectNone(100 * time.Millisecond)

	if clicks := sim.ax.recordedClicks(); len(clicks) != 0 {
		t.Errorf("a selection with no action clicked %d times", len(clicks))
	}
}

func TestSimulation_EventsRepeatSelections(t *testing.T) {
	cfg := simConfig()
	cfg.Hotkeys.Bindings[hintsHotkey] = []string{stepHintsRepeatClicks}

	save := simElement(t, "save", image.Rect(100, 100, 220, 140), "Save")
	sim := newSimHarness(t, cfg, []*element.Element{save})
	events := subscribeEvents(t, sim)

	sim.pressHotkey(hintsHotkey)
	sim.waitFor("hints drawn", func() bool { return sim.overlay.hintDrawCount() > 0 })

	for selections := 1; selections <= 2; selections++ {
		drawsBefore := sim.overlay.hintDrawCount()

		sim.typeLabel(sim.overlay.lastHintLabels()[0])
		sim.waitFor(
			"click recorded",
			func() bool { return len(sim.ax.recordedClicks()) == selections },
		)
		sim.waitFor(
			"hints re-armed",
			func() bool { return sim.overlay.hintDrawCount() > drawsBefore },
		)
	}

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	events.expect(
		modeEnter("hints"),
		hintsSelection("left_click", save.Center()),
		hintsSelection("left_click", save.Center()),
		modeExit("hints", event.ExitCancelled),
	)
}

func TestSimulation_EventsModeTransitions(t *testing.T) {
	sim := newSimHarness(t, simConfig(), threeButtons(t))
	events := subscribeEvents(t, sim)

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)
	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)
	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	events.expect(
		modeEnter("hints"),
		modeExit("hints", event.ExitCancelled),
		modeEnter("hints"),
		modeExit("hints", event.ExitSwitched),
		modeEnter("grid"),
		modeExit("grid", event.ExitSwitched),
		modeEnter("scroll"),
		modeExit("scroll", event.ExitCancelled),
	)
}

// TestSimulation_EventsAbandonedSwitch asks for hints on a
// screen with nothing clickable, so the hints activation gives up.
func TestSimulation_EventsAbandonedSwitch(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)
	events := subscribeEvents(t, sim)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeIdle)

	events.expect(modeEnter("grid"), modeExit("grid", event.ExitCancelled))
	events.expectNone(250 * time.Millisecond)
}

func TestSimulation_EventsDeclaredMode(t *testing.T) {
	sim := newSimHarness(t, simConfigDeclaringAMode(), nil)
	events := subscribeEvents(t, sim)

	sim.pressHotkey(customModeHotkey)
	sim.waitMode(domain.ModeCustom)
	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	events.expect(modeEnter(customModeName), modeExit(customModeName, event.ExitCancelled))
}

func TestSimulation_EventsReloadResult(t *testing.T) {
	sim := newSimHarness(t, simConfig(), threeButtons(t))
	events := subscribeEvents(t, sim)

	dir := t.TempDir()
	valid := filepath.Join(dir, "valid.toml")
	broken := filepath.Join(dir, "broken.toml")

	writeErr := os.WriteFile(valid, []byte("[hotkeys]\n\""+hintsHotkey+"\" = \"hints\"\n"), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to write the valid config: %v", writeErr)
	}

	writeErr = os.WriteFile(broken, []byte("[hotkeys\n"), 0o600)
	if writeErr != nil {
		t.Fatalf("failed to write the broken config: %v", writeErr)
	}

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)

	reloadErr := sim.app.ReloadConfig(context.Background(), valid)
	if reloadErr != nil {
		t.Fatalf("ReloadConfig(valid) error = %v", reloadErr)
	}

	reloadErr = sim.app.ReloadConfig(context.Background(), broken)
	if reloadErr == nil {
		t.Fatal("ReloadConfig(broken) succeeded, want an error")
	}

	events.expect(
		modeEnter("hints"),
		modeExit("hints", event.ExitCancelled),
		event.Event{Name: event.ConfigReload, OK: true},
		event.Event{Name: event.ConfigReload, OK: false},
	)
}

func TestSimulation_EventsPauseOnChange(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)
	events := subscribeEvents(t, sim)

	sim.pressHotkey(scrollHotkey)
	sim.waitMode(domain.ModeScroll)

	sim.app.SetEnabled(false)
	sim.app.SetEnabled(false)

	events.expect(
		modeEnter("scroll"),
		modeExit("scroll", event.ExitCancelled),
		event.Event{Name: event.Disable},
	)
	events.expectNone(100 * time.Millisecond)

	sim.app.SetEnabled(true)
	sim.app.SetEnabled(true)

	events.expect(event.Event{Name: event.Enable})
	events.expectNone(100 * time.Millisecond)
}

func TestSimulation_EventsFocusedApp(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)
	events := subscribeEvents(t, sim)

	sim.focusApp("Some Editor", "com.example.editor")

	events.expect(event.Event{Name: event.AppFocus, BundleID: "com.example.editor"})
}

func TestSimulation_EventsRuntimeToggles(t *testing.T) {
	const (
		invertOn  = "Primary+Shift+1"
		hideShare = "Primary+Shift+2"
	)

	cfg := simConfig()
	cfg.Hotkeys.Bindings[invertOn] = []string{"toggle-scroll-invert --state on"}
	cfg.Hotkeys.Bindings[hideShare] = []string{"toggle-screen-share"}

	sim := newSimHarness(t, cfg, nil)
	events := subscribeEvents(t, sim)

	sim.pressHotkey(invertOn)
	events.expect(event.Event{Name: event.ScrollInvert, On: true})

	sim.pressHotkey(invertOn)
	events.expectNone(100 * time.Millisecond)

	sim.pressHotkey(hideShare)

	// Where nothing can hide the overlay from a screen share the toggle is
	// refused, so it reports nothing.
	if !config.HidesFromScreenShareHere() {
		events.expectNone(100 * time.Millisecond)

		return
	}

	events.expect(event.Event{Name: event.ScreenShareHide, On: true})
}

func TestSimulation_EventsCursorSlots(t *testing.T) {
	const (
		saveHotkey    = "Primary+Shift+3"
		restoreHotkey = "Primary+Shift+4"
	)

	cfg := simConfig()
	cfg.Hotkeys.Bindings[saveHotkey] = []string{"action save_cursor_pos --slot back"}
	cfg.Hotkeys.Bindings[restoreHotkey] = []string{"action restore_cursor_pos --slot back"}

	sim := newSimHarness(t, cfg, nil)
	events := subscribeEvents(t, sim)

	saved := sim.cursor.position()

	// Each press runs on a separate goroutine, so the restore waits for the save.
	sim.pressHotkey(saveHotkey)
	events.expect(event.Event{Name: event.CursorSave, Slot: "back", Point: saved})

	sim.pressHotkey(restoreHotkey)
	events.expect(event.Event{Name: event.CursorRestore, Slot: "back"})

	sim.pressHotkey(restoreHotkey)
	events.expectNone(100 * time.Millisecond)
}

func TestSimulation_EventsStickyModifiers(t *testing.T) {
	sim := newSimHarness(t, simConfig(), threeButtons(t))
	events := subscribeEvents(t, sim)

	sim.pressHotkey(hintsHotkey)
	sim.waitMode(domain.ModeHints)

	sim.press("__modifier_shift_down", "__modifier_shift_up")

	events.expect(
		modeEnter("hints"),
		event.Event{Name: event.StickyModifiers, Modifiers: "shift"},
	)

	sim.press("Escape")
	sim.waitMode(domain.ModeIdle)

	events.expect(
		event.Event{Name: event.StickyModifiers},
		modeExit("hints", event.ExitCancelled),
	)
}

func TestSimulation_EventsMonitorMove(t *testing.T) {
	const stayHotkey = "Primary+Shift+5"

	cfg := monitorSelectConfig()
	cfg.Hotkeys.Bindings[moveMonitorHotkey] = []string{moveMonitorBinding}
	cfg.Hotkeys.Bindings[stayHotkey] = []string{"action move_monitor --name " + mainDisplayName}

	sim := newSimHarnessWithDisplays(t, cfg, nil, []simDisplay{
		{name: mainDisplayName, bounds: simScreen},
		{name: secondDisplayName, bounds: image.Rect(1920, 0, 3840, 1080)},
	})
	events := subscribeEvents(t, sim)

	sim.pressHotkey(moveMonitorHotkey)
	events.expect(event.Event{Name: event.MonitorMove, Monitor: secondDisplayName})

	pickMain := func() {
		sim.pressHotkey(monitorSelectHotkey)
		sim.waitMode(domain.ModeMonitorSelect)
		sim.waitFor("monitor panels drawn", func() bool {
			return len(sim.overlay.lastMonitorTargets()) == 2
		})

		for _, target := range sim.overlay.lastMonitorTargets() {
			if target.Name == mainDisplayName {
				sim.typeLabel(target.Label)
			}
		}

		events.expect(
			modeEnter("monitor_select"),
			modeExit("monitor_select", event.ExitCompleted),
		)
	}

	pickMain()
	events.expect(event.Event{Name: event.MonitorMove, Monitor: mainDisplayName})

	pickMain()
	sim.pressHotkey(stayHotkey)
	events.expectNone(250 * time.Millisecond)
}

func TestSimulation_EventsScreenChange(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)
	events := subscribeEvents(t, sim)

	sim.changeScreen(simDisplayResized())

	events.expect(event.Event{Name: event.ScreenChange})
}

// nextSelect waits for the next event and fails unless it is a selection in
// mode, returning where it was made.
func (s *simEvents) nextSelect(mode string) image.Point {
	s.t.Helper()

	select {
	case got := <-s.events:
		s.seq = got.Seq

		if got.Name != event.Select || got.Mode != mode || got.Action != "" {
			s.t.Fatalf("event = %+v, want a %s selection with no action", got, mode)
		}

		return got.Point
	case <-time.After(simWaitHeadroom):
		s.t.Fatalf("no %s selection within %v", mode, simWaitHeadroom)
	}

	return image.Point{}
}

func TestSimulation_EventsBisectSteps(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)
	events := subscribeEvents(t, sim)

	sim.pressHotkey(bisectHotkey)
	sim.waitMode(domain.ModeBisect)
	events.expect(modeEnter(domain.ModeNameBisect))
	events.expectNone(100 * time.Millisecond)

	for _, step := range []struct {
		key  string
		want image.Point
	}{
		{key: "l", want: image.Pt(1440, 540)},
		{key: "y", want: image.Pt(1200, 270)},
		{key: "Backspace", want: image.Pt(1440, 540)},
	} {
		sim.press(step.key)

		if got := events.nextSelect(domain.ModeNameBisect); got != step.want {
			t.Errorf("%s selected %v, want %v", step.key, got, step.want)
		}
	}
}

func TestSimulation_EventsRecursiveLevels(t *testing.T) {
	topLeftThird := image.Rect(0, 0, simScreen.Dx()/3+1, simScreen.Dy()/3+1)

	for _, binding := range []string{
		domain.ModeNameRecursiveGrid,
		domain.ModeNameRecursiveGrid + " --cursor-selection-mode hold",
	} {
		t.Run(binding, func(t *testing.T) {
			cfg := simConfig()
			cfg.Hotkeys.Bindings[recursiveGridHotkey] = []string{binding}

			sim := newSimHarness(t, cfg, nil)
			events := subscribeEvents(t, sim)

			sim.pressHotkey(recursiveGridHotkey)
			sim.waitMode(domain.ModeRecursiveGrid)
			events.expect(modeEnter(domain.ModeNameRecursiveGrid))
			events.expectNone(100 * time.Millisecond)

			// "r" is the top-left cell of the default 3x3 key layout.
			sim.press("r")

			first := events.nextSelect(domain.ModeNameRecursiveGrid)
			if !first.In(topLeftThird) {
				t.Fatalf("first level selected %v, want inside %v", first, topLeftThird)
			}

			sim.press("r")

			second := events.nextSelect(domain.ModeNameRecursiveGrid)
			if second == first || !second.In(topLeftThird) {
				t.Errorf(
					"second level selected %v, want a new point inside %v",
					second,
					topLeftThird,
				)
			}
		})
	}
}

func TestSimulation_EventsGridLayers(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)
	events := subscribeEvents(t, sim)

	sim.pressHotkey(gridHotkey)
	sim.waitMode(domain.ModeGrid)
	sim.waitFor("grid drawn", func() bool { return sim.overlay.lastGrid() != nil })
	events.expect(modeEnter(domain.ModeNameGrid))
	events.expectNone(100 * time.Millisecond)

	cell := sim.overlay.lastGrid().Cells()[0]
	sim.typeLabel(cell.Coordinate())

	layer := events.nextSelect(domain.ModeNameGrid)
	if !layer.In(cell.Bounds()) {
		t.Fatalf("the cell selected %v, want inside %v", layer, cell.Bounds())
	}

	sublayer := strings.ToLower(string([]rune(sim.app.Config().Grid.SublayerKeys)[0]))
	sim.press(sublayer)

	refined := events.nextSelect(domain.ModeNameGrid)
	if refined == layer || !refined.In(cell.Bounds()) {
		t.Errorf("the subgrid key selected %v, want a new point inside %v", refined, cell.Bounds())
	}
}

func TestSimulation_EventsSamePointStep(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)
	events := subscribeEvents(t, sim)

	sim.pressHotkey(recursiveGridHotkey)
	sim.waitMode(domain.ModeRecursiveGrid)
	events.expect(modeEnter(domain.ModeNameRecursiveGrid))

	// "g" is the center cell of the default 3x3 key layout. Its center is the
	// screen's center, where the selection already is.
	sim.press("g")

	center := image.Pt(simScreen.Dx()/2, simScreen.Dy()/2)
	if got := events.nextSelect(domain.ModeNameRecursiveGrid); got != center {
		t.Errorf("the center cell selected %v, want %v", got, center)
	}
}

// TestSimulation_ScreenShareLatestToggle toggles many times. The
// app hands each change to the overlay on a separate goroutine, so changes can
// arrive out of order.
func TestSimulation_ScreenShareLatestToggle(t *testing.T) {
	if !config.HidesFromScreenShareHere() {
		t.Skip("skipping: nothing hides the overlay from a screen share here")
	}

	const toggles = 50

	sim := newSimHarness(t, simConfig(), nil)

	// Subscribing hands the overlay the current state once.
	sim.waitFor("the initial screen-share state", func() bool {
		return len(sim.overlay.screenShareStates()) == 1
	})

	for range toggles {
		sim.app.ToggleOverlayHiddenForScreenShare()
	}

	sim.waitFor("every toggle to reach the overlay", func() bool {
		return len(sim.overlay.screenShareStates()) == toggles+1
	})

	states := sim.overlay.screenShareStates()
	if got, want := states[len(states)-1], sim.app.IsOverlayHiddenForScreenShare(); got != want {
		t.Fatalf(
			"overlay last handed hidden = %t, want %t, the state the last toggle left",
			got,
			want,
		)
	}
}
