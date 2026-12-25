//go:build integration && darwin

package darwin_test

import (
	"os"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
)

// TestWatchObserver_Soak also runs untrusted. A plain `go test` process isn't
// AX trusted, so the watch tears down inside the bridge.
func TestWatchObserver_Soak(t *testing.T) {
	pid := os.Getpid()
	watchedAtLeastOnce := false

	const iterations = 1000
	for cycle := range iterations {
		if darwin.WatchObserver(pid, 0.25) {
			watchedAtLeastOnce = true

			if obs, appEl := darwin.ObserverLiveCounts(); obs < 1 || appEl < 1 {
				t.Fatalf("iteration %d: watching but live counts obs=%d appEl=%d, want >= 1 each",
					cycle, obs, appEl)
			}

			if !darwin.ObserverThreadRunning() {
				t.Fatalf("iteration %d: watching but run-loop thread not running", cycle)
			}

			// Re-watching the same pid succeeds and creates no objects.
			obsBefore, appElBefore := darwin.ObserverLiveCounts()

			if !darwin.WatchObserver(pid, 0.25) {
				t.Fatalf("iteration %d: re-watching the watched pid should succeed", cycle)
			}

			if obs, appEl := darwin.ObserverLiveCounts(); obs != obsBefore || appEl != appElBefore {
				t.Fatalf("iteration %d: re-watch created objects obs=%d->%d appEl=%d->%d",
					cycle, obsBefore, obs, appElBefore, appEl)
			}
		}

		darwin.UnwatchObserver()

		if obs, appEl := darwin.ObserverLiveCounts(); obs != 0 || appEl != 0 {
			t.Fatalf(
				"iteration %d: live counts after unwatch obs=%d appEl=%d, want 0",
				cycle,
				obs,
				appEl,
			)
		}

		if darwin.ObserverThreadRunning() {
			t.Fatalf("iteration %d: run-loop thread still running at idle", cycle)
		}
	}

	if watchedAtLeastOnce {
		t.Logf(
			"soak done: %d cycles, including the watched live-object balance assertion",
			iterations,
		)
	} else {
		t.Logf("soak done: %d cycles of teardown and thread lifecycle only. The watched "+
			"live-object balance was NOT checked because this process is not "+
			"accessibility-trusted, so run under a trusted binary to cover it", iterations)
	}
}

func TestWatchObserver_InvalidPID(t *testing.T) {
	if darwin.WatchObserver(0, 0.25) {
		t.Error("watch with pid 0 should fail")
	}

	if darwin.WatchObserver(-1, 0.25) {
		t.Error("watch with a negative pid should fail")
	}

	if obs, appEl := darwin.ObserverLiveCounts(); obs != 0 || appEl != 0 {
		t.Errorf("rejected watch live counts obs=%d appEl=%d, want 0", obs, appEl)
	}

	if darwin.ObserverThreadRunning() {
		t.Error("run-loop thread should not be running after rejected watches")
	}
}

func TestUnwatchObserver_Idle(t *testing.T) {
	darwin.UnwatchObserver()

	if obs, appEl := darwin.ObserverLiveCounts(); obs != 0 || appEl != 0 {
		t.Fatalf("live counts at idle obs=%d appEl=%d, want 0", obs, appEl)
	}

	if darwin.ObserverThreadRunning() {
		t.Fatal("run-loop thread should not be running at idle")
	}
}

func TestWatchFocusedAppInBackground_Order(t *testing.T) {
	for range 100 {
		darwin.WatchFocusedAppInBackground(0.25)
		darwin.UnwatchInBackground()
	}

	darwin.WatchFocusedAppInBackground(0.25)
	darwin.UnwatchObserver()

	if obs, appEl := darwin.ObserverLiveCounts(); obs != 0 || appEl != 0 {
		t.Fatalf("live counts after the queued unwatch obs=%d appEl=%d, want 0", obs, appEl)
	}

	if darwin.ObserverThreadRunning() {
		t.Fatal("run-loop thread still running after the queued unwatch")
	}
}
