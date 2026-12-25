package hint_test

import (
	"image"
	"sync"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/logger"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/domain/hint"
)

// updateRecorder records whether each hint update arrived synchronously
// inside the call that caused it. A keystroke's redraw must never wait on a
// timer.
type updateRecorder struct {
	mu sync.Mutex

	// synchronous counts callbacks that arrived while inCall was set.
	synchronous int
	// asynchronous counts callbacks that arrived after the call returned.
	asynchronous int
	inCall       bool
	// lastCount is the number of hints in the most recent callback.
	lastCount int
}

func newUpdateRecorder() *updateRecorder {
	return &updateRecorder{}
}

func (r *updateRecorder) callback(hints []*hint.Interface) {
	r.mu.Lock()
	r.lastCount = len(hints)

	if r.inCall {
		r.synchronous++
		r.mu.Unlock()

		return
	}

	r.asynchronous++
	r.mu.Unlock()
}

// counts returns the recorded synchronous and asynchronous callback totals.
func (r *updateRecorder) counts() (int, int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.synchronous, r.asynchronous
}

// lastHintCount returns how many hints the most recent callback got.
func (r *updateRecorder) lastHintCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.lastCount
}

// during runs fn with the synchronous window marked.
func (r *updateRecorder) during(fn func()) {
	r.mu.Lock()
	r.inCall = true
	r.mu.Unlock()

	fn()

	r.mu.Lock()
	r.inCall = false
	r.mu.Unlock()
}

// handleInput runs one keystroke inside the synchronous window.
func (r *updateRecorder) handleInput(
	tb testing.TB,
	manager *hint.Manager,
	key string,
) (*hint.Interface, bool) {
	tb.Helper()

	var (
		match *hint.Interface
		found bool
		err   error
	)

	r.during(func() {
		match, found, _, err = manager.HandleInput(key)
	})

	if err != nil {
		tb.Fatalf("HandleInput(%q): %v", key, err)
	}

	return match, found
}

// backspace runs HandleBackspace inside the synchronous window.
func (r *updateRecorder) backspace(tb testing.TB, manager *hint.Manager) {
	tb.Helper()

	var err error

	r.during(func() {
		err = manager.HandleBackspace()
	})

	if err != nil {
		tb.Fatalf("HandleBackspace: %v", err)
	}
}

// newDispatchManager wires a manager over labels with the external mutex
// immediateUpdate needs already held. The returned func unlocks it.
func newDispatchManager(
	tb testing.TB,
	labels ...string,
) (*hint.Manager, *updateRecorder, *sync.Mutex) {
	tb.Helper()

	elem, err := element.NewElement(element.ID("1"), image.Rect(0, 0, 10, 10), element.RoleButton)
	if err != nil {
		tb.Fatalf("NewElement: %v", err)
	}

	interfaces := make([]*hint.Interface, 0, len(labels))

	for _, label := range labels {
		created, hintErr := hint.NewHint(label, elem, image.Point{})
		if hintErr != nil {
			tb.Fatalf("NewHint(%q): %v", label, hintErr)
		}

		interfaces = append(interfaces, created)
	}

	mut := &sync.Mutex{}
	manager := hint.NewManager(logger.Get(), mut)
	recorder := newUpdateRecorder()

	manager.SetUpdateCallback(recorder.callback)

	mut.Lock()

	recorder.during(func() {
		err = manager.SetHints(hint.NewCollection(interfaces))
	})

	if err != nil {
		mut.Unlock()
		tb.Fatalf("SetHints: %v", err)
	}

	return manager, recorder, mut
}

func TestManager_RedrawSameKeystroke(t *testing.T) {
	// AAA and AAB share "AA" and ABC splits at the second character, so typing
	// A then A narrows 3, 3, 2.
	manager, recorder, mut := newDispatchManager(t, "AAA", "AAB", "ABC")
	defer mut.Unlock()

	for _, step := range []struct {
		name      string
		wantCount int
	}{
		{name: "unchanged count", wantCount: 3},
		{name: "narrowed count", wantCount: 2},
	} {
		syncBefore, asyncBefore := recorder.counts()

		if _, found := recorder.handleInput(t, manager, "A"); found {
			t.Fatalf("%s: HandleInput(%q) reported an exact match, want none", step.name, "A")
		}

		gotSync, gotAsync := recorder.counts()

		if gotSync != syncBefore+1 {
			t.Errorf(
				"%s: got %d synchronous updates, want 1 (the redraw must not be deferred)",
				step.name,
				gotSync-syncBefore,
			)
		}

		if gotAsync != asyncBefore {
			t.Errorf("%s: got %d asynchronous updates, want 0", step.name, gotAsync-asyncBefore)
		}

		if got := recorder.lastHintCount(); got != step.wantCount {
			t.Errorf("%s: update carried %d hints, want %d", step.name, got, step.wantCount)
		}
	}
}

func TestManager_ExactMatch(t *testing.T) {
	t.Run("unique hint whose label equals the input matches", func(t *testing.T) {
		manager, recorder, mut := newDispatchManager(t, "AA", "BB")
		defer mut.Unlock()

		recorder.handleInput(t, manager, "A")

		match, found := recorder.handleInput(t, manager, "A")
		if !found {
			t.Fatal("typing the full label of the only remaining hint did not match")
		}

		if match == nil || match.Label() != "AA" {
			t.Errorf("matched %v, want the hint labeled AA", match)
		}
	})

	t.Run("input equal to a label but still ambiguous does not match", func(t *testing.T) {
		// After "AA" both hints remain. "AA" equals the input but isn't unique, so
		// nothing is selected.
		manager, recorder, mut := newDispatchManager(t, "AA", "AAB")
		defer mut.Unlock()

		recorder.handleInput(t, manager, "A")

		match, found := recorder.handleInput(t, manager, "A")
		if found {
			t.Errorf(
				"input %q selected %v while another hint still shares that prefix; selection must be unambiguous",
				"AA",
				match,
			)
		}
	})

	t.Run("unique hint whose label is longer than the input does not match", func(t *testing.T) {
		// After "AA" only "AAB" remains, but its label isn't fully typed yet.
		manager, recorder, mut := newDispatchManager(t, "AAB", "BBB")
		defer mut.Unlock()

		recorder.handleInput(t, manager, "A")

		match, found := recorder.handleInput(t, manager, "A")
		if found {
			t.Errorf(
				"input %q selected %v before its full label was typed",
				"AA", match,
			)
		}

		// Completing the label does select it.
		match, found = recorder.handleInput(t, manager, "B")
		if !found {
			t.Fatal("completing the label of the only remaining hint did not match")
		}

		if match == nil || match.Label() != "AAB" {
			t.Errorf("matched %v, want the hint labeled AAB", match)
		}
	})
}

func TestManager_BackspaceEmpty(t *testing.T) {
	manager, recorder, mut := newDispatchManager(t, "AA", "AB", "AC")
	defer mut.Unlock()

	syncBefore, asyncBefore := recorder.counts()

	// Repeat to backspace past the start.
	for range 3 {
		recorder.backspace(t, manager)

		if got := manager.CurrentInput(); got != "" {
			t.Fatalf("CurrentInput() = %q after backspacing empty input, want %q", got, "")
		}

		if got := recorder.lastHintCount(); got != 3 {
			t.Errorf("backspace on empty input re-showed %d hints, want the full set of 3", got)
		}
	}

	gotSync, gotAsync := recorder.counts()

	// Each reset redraws synchronously, or the overlay shows a stale set.
	if gotSync != syncBefore+3 {
		t.Errorf("got %d synchronous updates from 3 backspaces, want 3", gotSync-syncBefore)
	}

	if gotAsync != asyncBefore {
		t.Errorf("backspace on empty input deferred %d updates, want 0", gotAsync-asyncBefore)
	}
}

func TestManager_BackspaceWidens(t *testing.T) {
	manager, recorder, mut := newDispatchManager(t, "AAA", "AAB", "ABC")
	defer mut.Unlock()

	recorder.handleInput(t, manager, "A")
	recorder.handleInput(t, manager, "A")

	if got := manager.CurrentInput(); got != "AA" {
		t.Fatalf("CurrentInput() = %q, want %q", got, "AA")
	}

	// "AA" to "A" widens 2 back to 3, redrawn inside the call.
	syncBefore, asyncBefore := recorder.counts()

	recorder.backspace(t, manager)

	if got := manager.CurrentInput(); got != "A" {
		t.Errorf("CurrentInput() = %q after one backspace, want %q", got, "A")
	}

	gotSync, gotAsync := recorder.counts()

	if gotSync != syncBefore+1 {
		t.Errorf(
			"widening backspace delivered %d synchronous updates, want 1 (the redraw must not be deferred)",
			gotSync-syncBefore,
		)
	}

	if gotAsync != asyncBefore {
		t.Errorf(
			"widening backspace delivered %d asynchronous updates, want 0",
			gotAsync-asyncBefore,
		)
	}

	if got := recorder.lastHintCount(); got != 3 {
		t.Errorf("backspace re-showed %d hints, want the widened set of 3", got)
	}

	// "A" to "" stays at 3, also redrawn inside the call.
	syncBefore, _ = recorder.counts()

	recorder.backspace(t, manager)

	if got := manager.CurrentInput(); got != "" {
		t.Errorf("CurrentInput() = %q after two backspaces, want %q", got, "")
	}

	if gotSync, _ = recorder.counts(); gotSync != syncBefore+1 {
		t.Errorf(
			"unchanged-count backspace delivered %d synchronous updates, want 1",
			gotSync-syncBefore,
		)
	}
}
