package modes

import (
	"sync/atomic"
	"testing"
	"time"
)

// newCountingAutoRefresh builds an armed hintAutoRefresh whose timer fires are
// counted instead of scanning. A fire counts when it is current and owes a
// scan or a settle check, which is exactly when the handler would scan.
func newCountingAutoRefresh(debounce time.Duration) (*hintAutoRefresh, *atomic.Int32) {
	var count atomic.Int32

	autoRefresh := &hintAutoRefresh{}
	autoRefresh.fire = func(gen uint64) {
		settling, scan, current := autoRefresh.takeFire(gen, false)
		if current && (settling || scan) {
			count.Add(1)
		}
	}
	autoRefresh.arm(debounce)

	return autoRefresh, &count
}

// waitFirstFire polls count until the first fire or the budget runs out.
func waitFirstFire(t *testing.T, count *atomic.Int32, budget time.Duration) {
	t.Helper()

	deadline := time.Now().Add(budget)
	for count.Load() < 1 {
		if time.Now().After(deadline) {
			t.Fatalf("nothing fired within %v", budget)
		}

		time.Sleep(2 * time.Millisecond)
	}
}

func TestHintAutoRefresh_OnChange_CollapsesABurstIntoOneFire(t *testing.T) {
	autoRefresh, count := newCountingAutoRefresh(30 * time.Millisecond)

	for range 6 {
		autoRefresh.onChange()
		time.Sleep(5 * time.Millisecond)
	}

	waitFirstFire(t, count, 400*time.Millisecond)
	time.Sleep(120 * time.Millisecond)

	if got := count.Load(); got != 1 {
		t.Fatalf("a burst of 6 changes fired %d times, want 1", got)
	}
}

func TestHintAutoRefresh_OnChange_WaitsForTheDebounceWindow(t *testing.T) {
	autoRefresh, count := newCountingAutoRefresh(80 * time.Millisecond)

	autoRefresh.onChange()
	time.Sleep(40 * time.Millisecond)

	if got := count.Load(); got != 0 {
		t.Fatalf("fired %d times inside the 80 ms window, want 0", got)
	}

	waitFirstFire(t, count, 300*time.Millisecond)
}

func TestHintAutoRefresh_OnChange_MaxWaitFiresUnderContinuousChurn(t *testing.T) {
	// A change every 20 ms keeps restarting a 40 ms debounce, so only the
	// max-wait cap of 4 windows (160 ms) can fire.
	autoRefresh, count := newCountingAutoRefresh(40 * time.Millisecond)

	quit := make(chan struct{})
	defer close(quit)

	go func() {
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				autoRefresh.onChange()
			case <-quit:
				return
			}
		}
	}()

	waitFirstFire(t, count, 400*time.Millisecond)
}

func TestHintAutoRefresh_OnChange_DoesNothingWhileDisarmed(t *testing.T) {
	autoRefresh, count := newCountingAutoRefresh(10 * time.Millisecond)
	autoRefresh.disarm()

	autoRefresh.onChange()

	autoRefresh.mu.Lock()
	timerArmed, pending := autoRefresh.timer != nil, autoRefresh.scanPending
	autoRefresh.mu.Unlock()

	if timerArmed || pending {
		t.Fatalf("a disarmed refresh armed its timer (%t) or owes a scan (%t)", timerArmed, pending)
	}

	time.Sleep(100 * time.Millisecond)

	if got := count.Load(); got != 0 {
		t.Fatalf("a disarmed refresh fired %d times, want 0", got)
	}
}

func TestHintAutoRefresh_Disarm_CancelsAPendingFire(t *testing.T) {
	autoRefresh, count := newCountingAutoRefresh(30 * time.Millisecond)

	autoRefresh.onChange()
	autoRefresh.disarm()
	time.Sleep(100 * time.Millisecond)

	if got := count.Load(); got != 0 {
		t.Fatalf("a refresh disarmed before its window closed fired %d times, want 0", got)
	}
}

func TestHintAutoRefresh_Admit_LeadsThenTrailsOnce(t *testing.T) {
	autoRefresh, count := newCountingAutoRefresh(20 * time.Millisecond)

	if !autoRefresh.admit() {
		t.Fatal("the first manual refresh waited, want it to scan at once")
	}

	if autoRefresh.admit() {
		t.Fatal("a second manual refresh inside the window scanned at once, want it deferred")
	}

	waitFirstFire(t, count, 300*time.Millisecond)
	time.Sleep(90 * time.Millisecond)

	if got := count.Load(); got != 1 {
		t.Fatalf("two manual refreshes fired %d trailing scans, want 1", got)
	}
}

func TestHintAutoRefresh_Admit_LoneRefreshFiresNoTrailingScan(t *testing.T) {
	autoRefresh, count := newCountingAutoRefresh(20 * time.Millisecond)

	if !autoRefresh.admit() {
		t.Fatal("a manual refresh waited, want it to scan at once")
	}

	time.Sleep(120 * time.Millisecond)

	if got := count.Load(); got != 0 {
		t.Fatalf("a lone manual refresh fired %d trailing scans, want 0", got)
	}
}

func TestHintAutoRefresh_TakeFire_DropsAStaleGeneration(t *testing.T) {
	autoRefresh := &hintAutoRefresh{}
	autoRefresh.arm(time.Hour)

	autoRefresh.onChange()

	autoRefresh.mu.Lock()
	stale := autoRefresh.timerGen
	autoRefresh.mu.Unlock()

	autoRefresh.onChange()

	if _, _, current := autoRefresh.takeFire(stale, false); current {
		t.Fatal("a fire from a replaced timer was taken as current")
	}

	autoRefresh.mu.Lock()
	gen, pending := autoRefresh.timerGen, autoRefresh.scanPending
	autoRefresh.mu.Unlock()

	if !pending {
		t.Fatal("the stale fire cleared the pending scan")
	}

	if _, scan, current := autoRefresh.takeFire(gen, false); !current || !scan {
		t.Fatalf("the current fire returned scan=%t current=%t, want both true", scan, current)
	}

	autoRefresh.disarm()
}

func TestHintAutoRefresh_TakeFire_HoldsWhileTypingAndResumeRearms(t *testing.T) {
	var count atomic.Int32

	typing := atomic.Bool{}
	typing.Store(true)

	autoRefresh := &hintAutoRefresh{}
	autoRefresh.fire = func(gen uint64) {
		settling, scan, current := autoRefresh.takeFire(gen, typing.Load())
		if current && (settling || scan) {
			count.Add(1)
		}
	}
	autoRefresh.arm(20 * time.Millisecond)

	autoRefresh.onChange()
	time.Sleep(150 * time.Millisecond)

	if got := count.Load(); got != 0 {
		t.Fatalf("fired %d times while typing, want 0", got)
	}

	typing.Store(false)
	autoRefresh.resumeHeld()

	waitFirstFire(t, &count, 300*time.Millisecond)
	autoRefresh.disarm()
}

func TestAdvanceSettle_ClimbsToTheCapAndStops(t *testing.T) {
	autoRefresh := &hintAutoRefresh{}
	autoRefresh.beginSettleLocked(0)

	want := []time.Duration{
		400 * time.Millisecond,
		640 * time.Millisecond,
		1024 * time.Millisecond,
		1638400 * time.Microsecond,
		2621440 * time.Microsecond,
		4194304 * time.Microsecond,
		5 * time.Second,
	}

	for check, interval := range want {
		if finished := autoRefresh.advanceSettleLocked(false); finished {
			t.Fatalf("check %d finished the session early", check+1)
		}

		if autoRefresh.interval != interval {
			t.Fatalf("after unchanged check %d the wait is %v, want %v",
				check+1, autoRefresh.interval, interval)
		}
	}

	if autoRefresh.advanceSettleLocked(false) {
		t.Fatal("the first unchanged check at the cap finished the session, want two")
	}

	if !autoRefresh.advanceSettleLocked(false) {
		t.Fatal("the second unchanged check at the cap did not finish the session")
	}
}

func TestAdvanceSettle_AChangeResetsTheWaitToTheFloor(t *testing.T) {
	autoRefresh := &hintAutoRefresh{}
	autoRefresh.beginSettleLocked(0)

	autoRefresh.advanceSettleLocked(false)
	autoRefresh.advanceSettleLocked(false)

	if finished := autoRefresh.advanceSettleLocked(true); finished {
		t.Fatal("a check that found a change finished the session")
	}

	if autoRefresh.interval != 250*time.Millisecond {
		t.Fatalf("after a change the wait is %v, want 250ms", autoRefresh.interval)
	}
}

func TestAdvanceSettle_TheFloorRisesUnderSustainedChanges(t *testing.T) {
	autoRefresh := &hintAutoRefresh{}
	autoRefresh.beginSettleLocked(0)

	// The first four changes keep the 250 ms floor, and each one after
	// raises it by 1.6 up to 2 s.
	want := []time.Duration{
		250 * time.Millisecond,
		250 * time.Millisecond,
		250 * time.Millisecond,
		250 * time.Millisecond,
		400 * time.Millisecond,
		640 * time.Millisecond,
		1024 * time.Millisecond,
		1638400 * time.Microsecond,
		2 * time.Second,
		2 * time.Second,
	}

	for i, interval := range want {
		autoRefresh.advanceSettleLocked(true)

		if autoRefresh.interval != interval {
			t.Fatalf("after change %d the wait is %v, want %v", i+1, autoRefresh.interval, interval)
		}
	}
}
