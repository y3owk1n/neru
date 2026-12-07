//go:build darwin

package darwin

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCgoSlotInterfaceNil(t *testing.T) {
	type handler interface {
		Handle()
	}

	var slot cgoSlot[handler]

	slot.Set(nil)

	if _, _, ok := slot.snapshot(); ok {
		t.Fatal("expected empty snapshot for nil interface")
	}
}

func TestCgoSlotFuncZero(t *testing.T) {
	var slot cgoSlot[func()]

	slot.Set(func() {})

	if _, _, ok := slot.snapshot(); !ok {
		t.Fatal("expected active snapshot for non-nil func")
	}

	slot.Set(nil)

	if _, _, ok := slot.snapshot(); ok {
		t.Fatal("expected empty snapshot after nil func clear")
	}
}

// TestCgoSlotValidSnapshot is the only dispatch test that expects a
// call.
func TestCgoSlotValidSnapshot(t *testing.T) {
	var (
		slot      cgoSlot[int]
		syncCalls atomic.Int32
	)

	slot.Set(1)

	slot.withValid(func(value int) {
		if value != 1 {
			t.Errorf("withValid dispatched value %d, want 1", value)
		}

		syncCalls.Add(1)
	})

	if got := syncCalls.Load(); got != 1 {
		t.Fatalf("withValid dispatched %d times for a valid snapshot, want 1", got)
	}

	dispatched := make(chan int, 1)

	slot.withValidAsync(func(value int) {
		dispatched <- value
	})

	select {
	case value := <-dispatched:
		if value != 1 {
			t.Fatalf("withValidAsync dispatched value %d, want 1", value)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("withValidAsync never dispatched a valid snapshot")
	}
}

func TestCgoSlotStaleSnapshot(t *testing.T) {
	var (
		slot       cgoSlot[int]
		dispatched atomic.Int32
		waitGroup  sync.WaitGroup
	)

	slot.Set(1)

	held := make(chan uint64)
	cleared := make(chan struct{})

	waitGroup.Add(2)

	// Reader, as withValidAsync's goroutine, with the gap between snapshot and
	// dispatch held open.
	go func() {
		defer waitGroup.Done()

		value, generation, ok := slot.snapshot()
		if !ok {
			t.Error("snapshot of a slot holding a value reported empty")
			close(held)

			return
		}

		if value != 1 {
			t.Errorf("snapshot value = %d, want 1", value)
		}

		held <- generation

		<-cleared

		// Same guarded call the async goroutine makes. The clear already happened, so
		// the callback must not run.
		slot.dispatchIfValid(value, generation, func(int) {
			dispatched.Add(1)
		})
	}()

	// Writer clears only once the reader holds its snapshot.
	go func() {
		defer waitGroup.Done()

		<-held
		slot.Set(0)
		close(cleared)
	}()

	waitGroup.Wait()

	if got := dispatched.Load(); got != 0 {
		t.Fatalf("stale snapshot dispatched %d times, want 0", got)
	}
}

// TestCgoSlotConcurrent is for the race detector. Hit counts depend
// on scheduling, so they're only logged.
func TestCgoSlotConcurrent(t *testing.T) {
	var (
		slot      cgoSlot[int]
		calls     atomic.Int32
		staleSeen atomic.Int32
		waitGroup sync.WaitGroup
	)

	slot.Set(1)

	const dispatchers = 50
	waitGroup.Add(dispatchers + 1)

	for range dispatchers {
		go func() {
			defer waitGroup.Done()

			for range 200 {
				value, generation, ok := slot.snapshot()
				if !ok {
					continue
				}

				if value == 0 {
					t.Error("an active snapshot carried a cleared value")

					return
				}

				// Yield so a concurrent Set can invalidate the snapshot before stillValid runs.
				runtime.Gosched()

				if !slot.stillValid(generation) {
					staleSeen.Add(1)

					continue
				}

				calls.Add(1)
			}
		}()
	}

	go func() {
		defer waitGroup.Done()

		// Yield so readers see the initial Set(1) before toggling starts.
		for range 50 {
			runtime.Gosched()
		}

		for range 200 {
			slot.Set(1)
			runtime.Gosched()
			slot.Set(0)
			runtime.Gosched()
		}
	}()

	waitGroup.Wait()

	t.Logf("%d snapshots dispatched, %d invalidated before their validity check",
		calls.Load(), staleSeen.Load())
}
