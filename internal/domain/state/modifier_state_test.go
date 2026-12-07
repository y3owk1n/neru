package state_test

import (
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/state"
)

// callbackTimeout bounds the wait for a subscriber callback. Long enough for a
// loaded CI box, short enough to report a missing callback quickly.
const callbackTimeout = 30 * time.Second

// waitForCallbacks blocks until waitGroup is done, failing after
// callbackTimeout. A bare Wait() would hang until the package timeout.
func waitForCallbacks(t *testing.T, waitGroup *sync.WaitGroup, what string) {
	t.Helper()

	done := make(chan struct{})

	go func() {
		waitGroup.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(callbackTimeout):
		t.Fatalf("timed out after %v waiting for %s", callbackTimeout, what)
	}
}

func TestModifierState_Toggle(t *testing.T) {
	modifierState := state.NewModifierState()

	if got := modifierState.Current(); got != 0 {
		t.Errorf("Expected initial state to be 0, got %v", got)
	}

	modifierState.Toggle(action.ModShift)

	if got := modifierState.Current(); got != action.ModShift {
		t.Errorf("Expected ModShift, got %v", got)
	}

	modifierState.Toggle(action.ModShift)

	if got := modifierState.Current(); got != 0 {
		t.Errorf("Expected 0 after toggle off, got %v", got)
	}

	modifierState.Toggle(action.ModShift)
	modifierState.Toggle(action.ModCmd)

	if got := modifierState.Current(); got != action.ModShift|action.ModCmd {
		t.Errorf("Expected ModShift|ModCmd, got %v", got)
	}
}

func TestModifierState_Reset(t *testing.T) {
	modifierState := state.NewModifierState()

	modifierState.Toggle(action.ModShift)
	modifierState.Toggle(action.ModCmd)

	modifierState.Reset()

	if got := modifierState.Current(); got != 0 {
		t.Errorf("Expected 0 after reset, got %v", got)
	}
}

func TestModifierState_Concurrent(t *testing.T) {
	modifierState := state.NewModifierState()

	var waitGroup sync.WaitGroup
	for range 101 {
		waitGroup.Go(func() {
			modifierState.Toggle(action.ModShift)
		})
	}

	waitForCallbacks(t, &waitGroup, "the concurrent Toggle goroutines")

	// The race detector is the main check. An odd number of toggles must also
	// leave the bit set, so a lost update fails without -race.
	if got := modifierState.Current(); got != action.ModShift {
		t.Fatalf("Current() after 101 toggles = %v, want ModShift", got)
	}

	modifierState.Reset()

	if modifierState.Current() != 0 {
		t.Errorf("Reset() after concurrent access left %v, want 0", modifierState.Current())
	}
}
