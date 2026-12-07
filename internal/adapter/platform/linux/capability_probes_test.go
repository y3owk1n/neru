//go:build linux

package linux

import (
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"
)

// testProbeTimeout is how long a run waits before reporting the probe
// incomplete.
const testProbeTimeout = 20 * time.Millisecond

// errProbeFailed is static so results compare with errors.Is.
var errProbeFailed = errors.New("probe failed")

// TestCapabilityProbes_Wedged is the leak regression. Native
// probe calls can't be canceled, so each restart against a stuck backend leaked
// goroutines.
func TestCapabilityProbes_Wedged(t *testing.T) {
	probes := newCapabilityProbes()

	release := make(chan struct{})
	defer close(release)

	var starts atomic64

	wedged := func() error {
		starts.add(1)
		<-release

		return nil
	}

	// First request starts the probe and times out waiting for it.
	if completed, _ := probes.run("wedged", testProbeTimeout, wedged); completed {
		t.Fatal("a probe that never returns reported completion")
	}

	before := goroutineFloor()

	const requests = 200

	for range requests {
		_, _ = probes.run("wedged", testProbeTimeout, wedged)
	}

	if got := starts.load(); got != 1 {
		t.Errorf("probe was started %d times across %d requests, want exactly 1", got, requests+1)
	}

	after := goroutineFloor()

	// One stuck goroutine is expected. Hundreds is the leak.
	const tolerance = 10

	if after > before+tolerance {
		t.Errorf(
			"goroutines grew from %d to %d across %d requests; stuck probes are accumulating",
			before, after, requests,
		)
	}
}

func TestCapabilityProbes_ReleaseFreesSlot(t *testing.T) {
	probes := newCapabilityProbes()

	release := make(chan struct{})

	var starts atomic64

	slow := func() error {
		starts.add(1)
		<-release

		return nil
	}

	if completed, _ := probes.run("slow", testProbeTimeout, slow); completed {
		t.Fatal("a blocked probe reported completion")
	}

	close(release)

	// Wait for the slot to be handed back.
	deadline := time.Now().Add(2 * time.Second)
	for {
		completed, err := probes.run("slow", testProbeTimeout, func() error {
			starts.add(1)

			return nil
		})

		if completed && err == nil {
			break
		}

		if time.Now().After(deadline) {
			t.Fatal("probe slot was never released after the blocked probe returned")
		}

		time.Sleep(5 * time.Millisecond)
	}

	if got := starts.load(); got < 2 {
		t.Errorf("probe ran %d times, want the slot to be reusable after release", got)
	}
}

func TestCapabilityProbes_Busy(t *testing.T) {
	probes := newCapabilityProbes()

	// A completed run records its result.
	completed, err := probes.run("feature", time.Second, func() error { return errProbeFailed })
	if !completed {
		t.Fatal("a probe that returns immediately reported no completion")
	}

	if !errors.Is(err, errProbeFailed) {
		t.Fatalf("run returned %v, want %v", err, errProbeFailed)
	}

	// A later probe wedges, and requests meanwhile get the recorded result.
	release := make(chan struct{})
	defer close(release)

	if wedgedCompleted, _ := probes.run("feature", testProbeTimeout, func() error {
		<-release

		return nil
	}); wedgedCompleted {
		t.Fatal("a probe that never returns reported completion")
	}

	completed, err = probes.run("feature", testProbeTimeout, func() error { return nil })
	if !completed {
		t.Error("a request during a wedged probe reported no result despite an earlier one")
	}

	if !errors.Is(err, errProbeFailed) {
		t.Errorf("request during a wedged probe returned %v, want the last known %v",
			err, errProbeFailed)
	}
}

func TestCapabilityProbes_SeparateFeatures(t *testing.T) {
	probes := newCapabilityProbes()

	release := make(chan struct{})
	defer close(release)

	if completed, _ := probes.run("screen", testProbeTimeout, func() error {
		<-release

		return nil
	}); completed {
		t.Fatal("a probe that never returns reported completion")
	}

	completed, err := probes.run("cursor", time.Second, func() error { return nil })
	if !completed || err != nil {
		t.Errorf("cursor probe returned (completed=%t, err=%v) while screen was wedged; "+
			"features must not share a slot", completed, err)
	}
}

// goroutineFloor returns the lowest goroutine count over a short window, so a
// straggler winding down isn't counted as a leak.
func goroutineFloor() int {
	lowest := runtime.NumGoroutine()

	for range 20 {
		time.Sleep(5 * time.Millisecond)

		if current := runtime.NumGoroutine(); current < lowest {
			lowest = current
		}
	}

	return lowest
}

// atomic64 is a mutex-guarded counter.
type atomic64 struct {
	mu sync.Mutex
	n  int
}

func (a *atomic64) add(delta int) {
	a.mu.Lock()
	a.n += delta
	a.mu.Unlock()
}

func (a *atomic64) load() int {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.n
}
