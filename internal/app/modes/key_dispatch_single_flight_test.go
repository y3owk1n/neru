package modes

import (
	"context"
	"image"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"

	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

// testScrollDownStep is a binding held_repeat will repeat, so tests can drive
// the repeat loop through the real binding path.
const testScrollDownStep = "action scroll_down"

// testSpaceKey is bound in several modes, for checking one mode's sequence
// doesn't silence another mode's binding.
const testSpaceKey = "Space"

// singleFlightTestWait bounds every wait in this file. Runs are held open by
// the test, so the only real wait is goroutine scheduling.
const singleFlightTestWait = 2 * time.Second

// newSingleFlightTestHandler builds a handler with bindings from cfg and run
// as the executor, so tests can press keys through the full dispatch path.
func newSingleFlightTestHandler(
	cfg *configpkg.Config,
	run func(source string, steps []string),
) *Handler {
	appState := state.NewAppState()
	appState.SetMode(domain.ModeRecursiveGrid)

	return newHandlerWithState(handlerState{
		ctx:           context.Background(),
		config:        cfg,
		logger:        zap.NewNop(),
		appState:      appState,
		modifierState: state.NewModifierState(),
		modes: map[domain.Mode]Mode{
			domain.ModeGrid:          &recordingMode{keys: make(chan string, 1)},
			domain.ModeRecursiveGrid: &recordingMode{keys: make(chan string, 1)},
		},
		screenBounds: image.Rect(0, 0, 100, 100),
		executeActionSequence: func(source string, steps []string, _ []string) {
			run(source, steps)
		},
	})
}

// recursiveGridBindings is the shared config for single-binding tests: one
// recursive-grid binding and held_repeat as given.
func recursiveGridBindings(
	hotkeys map[string]configpkg.StringOrStringArray,
	heldRepeat configpkg.HeldRepeatConfig,
) *configpkg.Config {
	return &configpkg.Config{
		RecursiveGrid: configpkg.RecursiveGridConfig{Hotkeys: hotkeys},
		HeldRepeat:    heldRepeat,
	}
}

// waitForBindingDispatch waits for a binding's sequence to reach the
// executor, which runs on a separate goroutine.
func waitForBindingDispatch(t *testing.T, started <-chan string, want string) {
	t.Helper()

	select {
	case got := <-started:
		if got != want {
			t.Fatalf("dispatched %q, want %q", got, want)
		}
	case <-time.After(singleFlightTestWait):
		t.Fatalf("timed out waiting for %q to run", want)
	}
}

// pressUntilDispatched presses key until the executor runs the binding. A
// press during the binding's previous run is dropped, so it retries.
func pressUntilDispatched(
	t *testing.T,
	handler *Handler,
	key string,
	started <-chan string,
	want string,
) {
	t.Helper()

	deadline := time.Now().Add(singleFlightTestWait)

	for {
		handler.HandleKeyPress(key)

		select {
		case got := <-started:
			if got != want {
				t.Fatalf("dispatched %q, want %q", got, want)
			}

			return
		case <-time.After(10 * time.Millisecond):
		}

		if time.Now().After(deadline) {
			t.Fatalf("%q never ran again, want the binding to answer once its run ended", want)
		}
	}
}

// waitForCount waits until reads returns want, and fails with the last value
// read.
func waitForCount(t *testing.T, desc string, reads func() int32, want int32) {
	t.Helper()

	deadline := time.Now().Add(singleFlightTestWait)

	for {
		if got := reads(); got == want {
			return
		} else if time.Now().After(deadline) {
			t.Fatalf("%s: got %d, want %d", desc, got, want)
		}

		time.Sleep(time.Millisecond)
	}
}

func TestHandlerState_DispatchRepeatDropped(t *testing.T) {
	t.Parallel()

	started := make(chan string, 4)
	release := make(chan struct{})

	handler := newSingleFlightTestHandler(
		recursiveGridBindings(
			map[string]configpkg.StringOrStringArray{"j": {testScrollDownStep}},
			configpkg.HeldRepeatConfig{},
		),
		func(source string, _ []string) {
			started <- source

			<-release
		},
	)

	handler.HandleKeyPress("j")
	waitForBindingDispatch(t, started, "j")

	handler.HandleKeyPress("j")

	select {
	case got := <-started:
		t.Fatalf("a second press of %q ran while the first was still going", got)
	case <-time.After(50 * time.Millisecond):
	}

	close(release)

	// Once the run finishes the binding runs again.
	pressUntilDispatched(t, handler, "j", started, "j")
}

func TestHandlerState_DispatchOtherBinding(t *testing.T) {
	t.Parallel()

	started := make(chan string, 4)
	release := make(chan struct{})

	handler := newSingleFlightTestHandler(
		recursiveGridBindings(
			map[string]configpkg.StringOrStringArray{
				"j": {testScrollDownStep},
				"k": {modeSteps},
			},
			configpkg.HeldRepeatConfig{},
		),
		func(source string, _ []string) {
			started <- source

			if source == "j" {
				<-release
			}
		},
	)

	handler.HandleKeyPress("j")
	waitForBindingDispatch(t, started, "j")

	handler.HandleKeyPress("k")
	waitForBindingDispatch(t, started, "k")

	close(release)
}

func TestHandlerState_DispatchAcrossModes(t *testing.T) {
	t.Parallel()

	var dispatched, live, peak atomic.Int32

	started := make(chan string, 4)
	release := make(chan struct{})

	cfg := &configpkg.Config{
		Grid: configpkg.GridConfig{
			Hotkeys: map[string]configpkg.StringOrStringArray{testSpaceKey: {testScrollDownStep}},
		},
		RecursiveGrid: configpkg.RecursiveGridConfig{
			Hotkeys: map[string]configpkg.StringOrStringArray{testSpaceKey: {modeSteps}},
		},
	}

	handler := newSingleFlightTestHandler(cfg, func(source string, _ []string) {
		running := live.Add(1)
		for {
			highest := peak.Load()
			if running <= highest || peak.CompareAndSwap(highest, running) {
				break
			}
		}

		dispatched.Add(1)

		started <- source

		<-release

		live.Add(-1)
	})

	handler.appState.SetMode(domain.ModeGrid)
	handler.HandleKeyPress(testSpaceKey)
	waitForBindingDispatch(t, started, testSpaceKey)

	// The grid run still holds its slot. In the other mode the same key is a
	// different binding, so this press runs.
	handler.appState.SetMode(domain.ModeRecursiveGrid)
	handler.HandleKeyPress(testSpaceKey)
	waitForBindingDispatch(t, started, testSpaceKey)

	if got := peak.Load(); got != 2 {
		t.Fatalf("%d runs of one key across two modes overlapped, want 2", got)
	}

	close(release)

	waitForCount(t, "runs still in flight", live.Load, 0)

	if got := dispatched.Load(); got != 2 {
		t.Fatalf("the key ran %d time(s) across two modes, want 2", got)
	}
}

func TestHandler_FedPressesNotDropped(t *testing.T) {
	t.Parallel()

	var ran, live atomic.Int32

	started := make(chan string, 4)
	release := make(chan struct{})

	handler := newSingleFlightTestHandler(
		recursiveGridBindings(
			map[string]configpkg.StringOrStringArray{"j": {testScrollDownStep}},
			configpkg.HeldRepeatConfig{},
		),
		func(source string, _ []string) {
			ran.Add(1)
			live.Add(1)

			started <- source

			<-release

			live.Add(-1)
		},
	)

	// Three presses back to back, as a script feeds them.
	for range 3 {
		handler.HandleFedKeyPress("j")
	}

	for range 3 {
		waitForBindingDispatch(t, started, "j")
	}

	if got := ran.Load(); got != 3 {
		t.Fatalf("three fed presses ran the binding %d time(s), want 3", got)
	}

	close(release)

	waitForCount(t, "runs still in flight", live.Load, 0)
}

func TestHandlerState_RunSequencePanic(t *testing.T) {
	t.Parallel()

	var panics atomic.Int32

	started := make(chan string, 2)

	handler := newSingleFlightTestHandler(
		recursiveGridBindings(
			map[string]configpkg.StringOrStringArray{"j": {testScrollDownStep}},
			configpkg.HeldRepeatConfig{},
		),
		func(source string, _ []string) {
			panics.Add(1)

			started <- source

			panic("a step blew up")
		},
	)

	handler.HandleKeyPress("j")
	waitForBindingDispatch(t, started, "j")

	if got := panics.Load(); got != 1 {
		t.Fatalf("the panicking sequence ran %d time(s), want 1", got)
	}

	// The slot is released as the panic unwinds, and a press before that is
	// dropped.
	pressUntilDispatched(t, handler, "j", started, "j")

	if got := panics.Load(); got != 2 {
		t.Fatalf("the binding ran %d time(s) after one panic, want 2", got)
	}
}

func TestHandler_HeldRepeatNoStacking(t *testing.T) {
	t.Parallel()

	var live, peak, runs atomic.Int32

	handler := newSingleFlightTestHandler(
		recursiveGridBindings(
			map[string]configpkg.StringOrStringArray{"j": {testScrollDownStep}},
			configpkg.HeldRepeatConfig{
				Enabled:      true,
				InitialDelay: 1,
				Interval:     1,
			},
		),
		func(string, []string) {
			running := live.Add(1)
			for {
				highest := peak.Load()
				if running <= highest || peak.CompareAndSwap(highest, running) {
					break
				}
			}

			// Long enough for several repeats to land during this run.
			time.Sleep(3 * time.Millisecond)

			live.Add(-1)
			runs.Add(1)
		},
	)

	handler.HandleKeyPress("j")

	// A repeat that never fires would pass the overlap check, so hold the key
	// until the binding has run twice more.
	deadline := time.Now().Add(singleFlightTestWait)
	for runs.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}

	// Release the key before any check can fail, or a failed run would leave the
	// repeat firing into later tests.
	handler.HandleKeyPress(keyUpPrefix + "j")

	if got := runs.Load(); got < 3 {
		t.Fatalf("a held key ran its binding %d time(s) in %v, want the repeat to fire again",
			got, singleFlightTestWait)
	}

	// The key is up, so the last run in flight has to finish.
	waitForCount(t, "runs still in flight after the key came up", live.Load, 0)

	if got := peak.Load(); got != 1 {
		t.Fatalf("%d runs of one binding overlapped, want 1 at a time", got)
	}
}
