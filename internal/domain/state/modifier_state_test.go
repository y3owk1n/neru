package state_test

import (
	"sync"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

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
