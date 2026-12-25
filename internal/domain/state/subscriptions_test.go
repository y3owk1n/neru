package state_test

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

// callbackTimeout bounds the wait for a subscriber callback. Long enough for a
// loaded CI box, short enough to report a missing callback quickly.
const callbackTimeout = 30 * time.Second

// settleWindow is how long a test waits before deciding no more notifications
// are coming. Callbacks run via `go callback(...)`, so checking right after a
// write would miss one already scheduled.
const settleWindow = 250 * time.Millisecond

// notifyRecorder collects the values a subscription delivered.
type notifyRecorder struct {
	mu       sync.Mutex
	received []bool
	signal   chan struct{}
}

func newNotifyRecorder() *notifyRecorder {
	return &notifyRecorder{signal: make(chan struct{}, 64)}
}

func (r *notifyRecorder) callback(value bool) {
	r.mu.Lock()
	r.received = append(r.received, value)
	r.mu.Unlock()

	select {
	case r.signal <- struct{}{}:
	default:
	}
}

func (r *notifyRecorder) values() []bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]bool(nil), r.received...)
}

// awaitCount blocks until want notifications arrive, failing after
// callbackTimeout.
func (r *notifyRecorder) awaitCount(t *testing.T, want int, what string) {
	t.Helper()

	deadline := time.After(callbackTimeout)

	for len(r.values()) < want {
		select {
		case <-r.signal:
		case <-deadline:
			t.Fatalf("timed out waiting for %s: got %d notifications, want %d",
				what, len(r.values()), want)
		}
	}
}

// expectNoFurtherNotification asserts the recorder is still at want after
// settleWindow, to catch a spurious notification in flight.
func (r *notifyRecorder) expectNoFurtherNotification(t *testing.T, want int, what string) {
	t.Helper()

	time.Sleep(settleWindow)

	if got := r.values(); len(got) != want {
		t.Errorf("%s: got %d notifications (%v), want %d", what, len(got), got, want)
	}
}

// boolSubscription describes one of AppState's pub/sub flags so each can be
// held to the same contract.
type boolSubscription struct {
	name        string
	get         func(*state.AppState) bool
	set         func(*state.AppState, bool)
	toggle      func(*state.AppState) bool
	subscribe   func(*state.AppState, func(bool)) uint64
	unsubscribe func(*state.AppState, uint64)
}

func boolSubscriptions() []boolSubscription {
	return []boolSubscription{
		{
			name: "enabled",
			get:  (*state.AppState).IsEnabled,
			set:  (*state.AppState).SetEnabled,
			toggle: func(appState *state.AppState) bool {
				appState.ToggleEnabled()

				return appState.IsEnabled()
			},
			subscribe:   (*state.AppState).OnEnabledStateChanged,
			unsubscribe: (*state.AppState).OffEnabledStateChanged,
		},
		{
			name:        "screen share hidden",
			get:         (*state.AppState).IsHiddenForScreenShare,
			set:         (*state.AppState).SetHiddenForScreenShare,
			toggle:      (*state.AppState).ToggleHiddenForScreenShare,
			subscribe:   (*state.AppState).OnScreenShareStateChanged,
			unsubscribe: (*state.AppState).OffScreenShareStateChanged,
		},
		{
			name:        "scroll inverted",
			get:         (*state.AppState).IsScrollInverted,
			set:         (*state.AppState).SetScrollInverted,
			toggle:      (*state.AppState).ToggleScrollInverted,
			subscribe:   (*state.AppState).OnScrollInvertStateChanged,
			unsubscribe: (*state.AppState).OffScrollInvertStateChanged,
		},
	}
}

func TestAppState_SubscribeNil(t *testing.T) {
	for _, sub := range boolSubscriptions() {
		t.Run(sub.name, func(t *testing.T) {
			appState := state.NewAppState()

			if id := sub.subscribe(appState, nil); id != 0 {
				t.Errorf("subscribing nil returned ID %d, want 0", id)
			}

			// A real callback still gets a non-zero ID.
			recorder := newNotifyRecorder()

			first := sub.subscribe(appState, recorder.callback)
			if first == 0 {
				t.Fatal("subscribing a real callback returned ID 0")
			}

			second := sub.subscribe(appState, newNotifyRecorder().callback)
			if second == first {
				t.Errorf("second subscription reused ID %d; IDs must be distinct", first)
			}

			// Toggling must not panic on the refused nil.
			sub.toggle(appState)
			recorder.awaitCount(t, 2, "the initial and toggle notifications")
		})
	}
}

func TestAppState_SubscribeInitial(t *testing.T) {
	for _, sub := range boolSubscriptions() {
		t.Run(sub.name, func(t *testing.T) {
			appState := state.NewAppState()

			// Set the non-default value so the initial notification isn't just zero.
			sub.set(appState, true)

			if !sub.get(appState) {
				t.Fatal("set(true) did not take effect")
			}

			recorder := newNotifyRecorder()
			sub.subscribe(appState, recorder.callback)

			recorder.awaitCount(t, 1, "the initial notification")

			if got := recorder.values(); got[0] != true {
				t.Errorf("initial notification carried %t, want the current state true", got[0])
			}
		})
	}
}

func TestAppState_SubscribeOnChange(t *testing.T) {
	for _, sub := range boolSubscriptions() {
		t.Run(sub.name, func(t *testing.T) {
			appState := state.NewAppState()

			recorder := newNotifyRecorder()
			sub.subscribe(appState, recorder.callback)
			recorder.awaitCount(t, 1, "the initial notification")

			initial := sub.get(appState)

			// Repeated writes of the current value stay silent.
			sub.set(appState, initial)
			sub.set(appState, initial)
			recorder.expectNoFurtherNotification(t, 1, "writing the unchanged value")

			// A real change notifies once, with the new value.
			sub.set(appState, !initial)
			recorder.awaitCount(t, 2, "the notification for a real change")

			values := recorder.values()
			if values[1] != !initial {
				t.Errorf("change notification carried %t, want %t", values[1], !initial)
			}

			// Writing it again stays silent.
			sub.set(appState, !initial)
			recorder.expectNoFurtherNotification(t, 2, "rewriting the new value")

			if got := sub.get(appState); got != !initial {
				t.Errorf("state is %t after the change, want %t", got, !initial)
			}
		})
	}
}

func TestAppState_SubscribeToggle(t *testing.T) {
	for _, sub := range boolSubscriptions() {
		t.Run(sub.name, func(t *testing.T) {
			appState := state.NewAppState()

			recorder := newNotifyRecorder()
			sub.subscribe(appState, recorder.callback)
			recorder.awaitCount(t, 1, "the initial notification")

			want := !sub.get(appState)

			// Callers use the returned post-toggle value to avoid a second racy read.
			if got := sub.toggle(appState); got != want {
				t.Errorf("toggle returned %t, want the new state %t", got, want)
			}

			if got := sub.get(appState); got != want {
				t.Errorf("state is %t after toggle, want %t", got, want)
			}

			recorder.awaitCount(t, 2, "the toggle notification")

			if values := recorder.values(); values[1] != want {
				t.Errorf("toggle notification carried %t, want %t", values[1], want)
			}

			// Toggling back notifies with the original value.
			if got := sub.toggle(appState); got != !want {
				t.Errorf("second toggle returned %t, want %t", got, !want)
			}

			recorder.awaitCount(t, 3, "the second toggle notification")

			if values := recorder.values(); values[2] != !want {
				t.Errorf("second toggle notification carried %t, want %t", values[2], !want)
			}
		})
	}
}

func TestAppState_Unsubscribe(t *testing.T) {
	for _, sub := range boolSubscriptions() {
		t.Run(sub.name, func(t *testing.T) {
			appState := state.NewAppState()

			staying := newNotifyRecorder()
			leaving := newNotifyRecorder()

			sub.subscribe(appState, staying.callback)

			leavingID := sub.subscribe(appState, leaving.callback)

			staying.awaitCount(t, 1, "the initial notification for the retained subscriber")
			leaving.awaitCount(t, 1, "the initial notification for the departing subscriber")

			sub.unsubscribe(appState, leavingID)

			sub.toggle(appState)

			// The other subscriber is still notified.
			staying.awaitCount(t, 2, "the toggle notification for the retained subscriber")

			leaving.expectNoFurtherNotification(t, 1, "notifications after unsubscribing")

			// Unsubscribing an unknown ID is a no-op.
			sub.unsubscribe(appState, leavingID)
			sub.unsubscribe(appState, 999999)

			sub.toggle(appState)
			staying.awaitCount(t, 3, "the notification after redundant unsubscribes")
		})
	}
}

func TestAppState_StaleExitReason(t *testing.T) {
	nonIdleModes := []domain.Mode{domain.ModeHints, domain.ModeGrid, domain.ModeScroll}

	t.Run("entering idle preserves a freshly recorded reason", func(t *testing.T) {
		appState := state.NewAppState()

		appState.SetMode(domain.ModeHints)
		appState.SetModeExitReason(state.ModeExitReasonCompleted)
		appState.SetMode(domain.ModeIdle)

		if got := appState.ConsumeModeExitReason(); got != state.ModeExitReasonCompleted {
			t.Errorf("ConsumeModeExitReason() = %v, want %v",
				got, state.ModeExitReasonCompleted)
		}
	})

	for _, mode := range nonIdleModes {
		t.Run(fmt.Sprintf("entering mode %v clears a stale reason", mode), func(t *testing.T) {
			appState := state.NewAppState()

			appState.SetModeExitReason(state.ModeExitReasonCompleted)

			// Entering a real mode drops the previous session's reason.
			appState.SetMode(mode)

			if got := appState.ConsumeModeExitReason(); got != state.ModeExitReasonNone {
				t.Errorf("ConsumeModeExitReason() after entering %v = %v, want %v",
					mode, got, state.ModeExitReasonNone)
			}

			if got := appState.CurrentMode(); got != mode {
				t.Errorf("CurrentMode() = %v, want %v", got, mode)
			}
		})
	}
}
