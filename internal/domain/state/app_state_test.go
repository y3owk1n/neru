package state_test

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

func TestAppState_ModeExitReason(t *testing.T) {
	_state := state.NewAppState()

	if got := _state.ConsumeModeExitReason(); got != state.ModeExitReasonNone {
		t.Fatalf("initial ConsumeModeExitReason() = %v, want ModeExitReasonNone", got)
	}

	_state.SetModeExitReason(state.ModeExitReasonCompleted)

	if got := _state.ConsumeModeExitReason(); got != state.ModeExitReasonCompleted {
		t.Fatalf("after Set(Completed) ConsumeModeExitReason() = %v, want Completed", got)
	}

	// Consuming resets it to None.

	if got := _state.ConsumeModeExitReason(); got != state.ModeExitReasonNone {
		t.Fatalf("after consume ConsumeModeExitReason() = %v, want ModeExitReasonNone", got)
	}

	_state.SetModeExitReason(state.ModeExitReasonCancelled)

	if got := _state.ConsumeModeExitReason(); got != state.ModeExitReasonCancelled {
		t.Fatalf(
			"after Set(Canceled) ConsumeModeExitReason() = %v, want Canceled",
			got,
		)
	}

	// A second consume returns None.
	_state.SetModeExitReason(state.ModeExitReasonCompleted)
	_state.ConsumeModeExitReason() // consume once

	if got := _state.ConsumeModeExitReason(); got != state.ModeExitReasonNone {
		t.Fatalf("double consume = %v, want ModeExitReasonNone", got)
	}
}

func TestAppState_ScreenChangeRetryFlag(t *testing.T) {
	_state := state.NewAppState()

	if !_state.TrySetScreenChangeProcessing() {
		t.Fatal("Expected first TrySet to succeed")
	}

	// A second call fails and marks a retry pending.
	if _state.TrySetScreenChangeProcessing() {
		t.Fatal("Expected second TrySet to fail while processing")
	}

	// Finish reports the pending retry and keeps the processing flag.
	if !_state.FinishScreenChangeProcessing() {
		t.Error("Expected FinishScreenChangeProcessing to return true (retry pending)")
	}

	// Still held, so TrySet fails.
	if _state.TrySetScreenChangeProcessing() {
		t.Fatal("Expected TrySet to fail because processing flag is still held after retry")
	}

	// That failed TrySet set pendingRetry again. Drain it to test a clean finish.
	if !_state.FinishScreenChangeProcessing() {
		t.Error(
			"Expected FinishScreenChangeProcessing to return true (side-effect retry from TrySet)",
		)
	}

	// A finish with no retry pending clears the flag.
	if _state.FinishScreenChangeProcessing() {
		t.Error("Expected FinishScreenChangeProcessing to return false (no retry)")
	}

	if !_state.TrySetScreenChangeProcessing() {
		t.Fatal("Expected TrySet to succeed after clean finish")
	}

	if _state.FinishScreenChangeProcessing() {
		t.Error("Expected FinishScreenChangeProcessing to return false (no retry)")
	}
}

func TestAppState_ScreenChangeRetries(t *testing.T) {
	_state := state.NewAppState()

	if !_state.TrySetScreenChangeProcessing() {
		t.Fatal("Expected first TrySet to succeed")
	}

	// Several concurrent events still give one retry.
	for range 5 {
		if _state.TrySetScreenChangeProcessing() {
			t.Fatal("Expected TrySet to fail while processing")
		}
	}

	// One retry reported, flag still held.
	if !_state.FinishScreenChangeProcessing() {
		t.Error("Expected retry after multiple concurrent events")
	}

	// Still held, so TrySet fails.
	if _state.TrySetScreenChangeProcessing() {
		t.Fatal("Expected TrySet to fail because processing flag is still held")
	}

	// That failed TrySet set pendingRetry again. Drain it to test a clean finish.
	if !_state.FinishScreenChangeProcessing() {
		t.Error(
			"Expected FinishScreenChangeProcessing to return true (side-effect retry from TrySet)",
		)
	}

	// A clean finish clears the flag.
	if _state.FinishScreenChangeProcessing() {
		t.Error("Expected no retry on clean finish")
	}

	if !_state.TrySetScreenChangeProcessing() {
		t.Fatal("Expected TrySet to succeed after clean finish")
	}

	if _state.FinishScreenChangeProcessing() {
		t.Error("Expected no retry on clean finish")
	}
}

func TestAppState_ScreenChangeReset(t *testing.T) {
	_state := state.NewAppState()

	if !_state.TrySetScreenChangeProcessing() {
		t.Fatal("Expected TrySet to succeed")
	}

	if _state.TrySetScreenChangeProcessing() {
		t.Fatal("Expected TrySet to fail while processing")
	}

	// Reset clears both flags unconditionally.
	_state.ResetScreenChangeProcessing()

	if !_state.TrySetScreenChangeProcessing() {
		t.Fatal("Expected TrySet to succeed after Reset")
	}

	// Reset cleared the old pendingRetry.
	if _state.FinishScreenChangeProcessing() {
		t.Error("Expected no retry after Reset cleared pending flag")
	}
}

func TestAppState_ScreenChangeExclusion(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping stress test in short mode")
	}

	_state := state.NewAppState()

	const (
		numGoroutines = 100
		numCycles     = 100
	)

	var (
		inside     atomic.Int32
		violations atomic.Int32
		waitGroup  sync.WaitGroup
	)

	for range numGoroutines {
		waitGroup.Go(func() {
			for range numCycles {
				if !_state.TrySetScreenChangeProcessing() {
					continue
				}
				// Exclusive owner now. A second goroutine inside pushes this past 1.
				if inside.Add(1) > 1 {
					violations.Add(1)
				}
				// Simulate work.
				runtime.Gosched()
				inside.Add(-1)
				// Drain retries.
				for _state.FinishScreenChangeProcessing() {
					if inside.Add(1) > 1 {
						violations.Add(1)
					}

					runtime.Gosched()
					inside.Add(-1)
				}
			}
		})
	}

	waitGroup.Wait()

	if v := violations.Load(); v > 0 {
		t.Errorf("Mutual exclusion violated %d time(s)", v)
	}

	// Every owner drained its retries, so the flag is free.
	if !_state.TrySetScreenChangeProcessing() {
		t.Error("processing flag still held after all goroutines finished")
	}
}

func TestAppState_HotkeyRefreshPending(t *testing.T) {
	_state := state.NewAppState()

	if _state.HotkeyRefreshPending() {
		t.Error("Expected hotkey refresh pending to be false initially")
	}

	_state.SetHotkeyRefreshPending(true)

	if !_state.HotkeyRefreshPending() {
		t.Error("Expected hotkey refresh to be pending")
	}

	_state.SetHotkeyRefreshPending(false)

	if _state.HotkeyRefreshPending() {
		t.Error("Expected hotkey refresh to not be pending")
	}
}

func TestAppState_Concurrency(t *testing.T) {
	_state := state.NewAppState()

	var waitGroup sync.WaitGroup

	for range 100 {
		waitGroup.Add(2)

		go func() {
			defer waitGroup.Done()

			_state.SetEnabled(true)
			_ = _state.IsEnabled()
		}()

		go func() {
			defer waitGroup.Done()

			_state.SetMode(domain.ModeHints)
			_ = _state.CurrentMode()
		}()
	}

	waitGroup.Wait()

	// The race detector is the main check. Also assert the state stayed coherent
	// so the test can fail without -race.
	settled := _state.CurrentMode()
	if _state.CurrentMode() != settled {
		t.Fatal("CurrentMode() disagreed with itself with no writer running")
	}

	_state.SetEnabled(true)

	if !_state.IsEnabled() {
		t.Error("SetEnabled(true) after concurrent access did not take effect")
	}
}

func TestAppState_StateInvariants(t *testing.T) {
	_state := state.NewAppState()

	if !_state.IsEnabled() {
		t.Error("Invariant violated: new state should be enabled")
	}

	if _state.CurrentMode() != domain.ModeIdle {
		t.Error("Invariant violated: new state should be in ModeIdle")
	}

	_state.Disable()

	if _state.IsEnabled() {
		t.Error("Invariant violated: Disable() should set enabled to false")
	}

	_state.Enable()

	if !_state.IsEnabled() {
		t.Error("Invariant violated: Enable() should set enabled to true")
	}

	_state.SetMode(domain.ModeHints)

	if _state.CurrentMode() != domain.ModeHints {
		t.Error("Invariant violated: SetMode() should update CurrentMode()")
	}

	// Mode persists across disable and enable.
	_state.Disable()

	if _state.CurrentMode() != domain.ModeHints {
		t.Error("Invariant violated: mode should persist across disable")
	}

	_state.Enable()

	if _state.CurrentMode() != domain.ModeHints {
		t.Error("Invariant violated: mode should persist across enable")
	}
}

func TestAppState_OnEnabledConcurrent(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping concurrent test in short mode")
	}

	_state := state.NewAppState()

	var waitGroup sync.WaitGroup

	ids := make(chan uint64, 100)

	for range 100 {
		waitGroup.Go(func() {
			id := _state.OnEnabledStateChanged(func(enabled bool) {})
			ids <- id
		})
	}

	waitGroup.Wait()
	close(ids)

	idMap := make(map[uint64]bool)

	for id := range ids {
		if idMap[id] {
			t.Errorf("Duplicate callback ID: %d", id)
		}

		idMap[id] = true
	}

	waitGroup = sync.WaitGroup{}

	for subscriptionID := range idMap {
		waitGroup.Add(1)

		go func(subID uint64) {
			defer waitGroup.Done()

			_state.OffEnabledStateChanged(subID)
		}(subscriptionID)
	}

	waitGroup.Wait()

	// State changes must not panic once everything unsubscribed.
	_state.SetEnabled(false)
	_state.SetEnabled(true)
}

func TestAppState_AnnounceOrder(t *testing.T) {
	_state := state.NewAppState()
	_state.SetEnabled(false)

	seen := make(chan bool, 1)

	_state.SetEnabledAnnounced(true, func() {
		// A reader that hears the announcement, as a watch snapshot does from the
		// event bus, reads the state next.
		go func() { seen <- _state.IsEnabled() }()

		// Give it time to read. If the announcement went out unlocked, the read
		// would happen before the change.
		time.Sleep(20 * time.Millisecond)
	})

	if !<-seen {
		t.Error("a reader saw the announcement while the state was still disabled")
	}
}
