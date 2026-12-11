//go:build integration && windows

package windows

import (
	"syscall"
	"testing"
)

// Real Win32 tests for the process-wide callback registrations. Go never frees
// a callback slot and caps them at cb_max = 2000 (runtime/zcallback_windows.go).
// Registering one per call eventually throws "too many callback functions".

// callbackWorkloadRuns is how many times a workload repeats per measurement.
// The count is exact, so 20 is enough to tell one per run from one total.
const callbackWorkloadRuns = 20

// newCallbackProbe registers a throwaway callback and returns its address. The
// closure captures tag so each probe is a distinct function value, since the
// runtime reuses the slot for a value it has seen.
func newCallbackProbe(tag int) uintptr {
	return syscall.NewCallback(func() uintptr {
		return uintptr(tag)
	})
}

// countCallbackRegistrations reports how many callback slots work consumed. A
// callback's address is its slot index into one contiguous table. Two probes
// before work measure the stride, one after measures the gap. A runtime with
// a different layout is skipped.
func countCallbackRegistrations(t *testing.T, work func()) int {
	t.Helper()

	first := newCallbackProbe(1)
	second := newCallbackProbe(2)

	if second <= first {
		t.Skipf(
			"skipping: callback addresses are not ascending (%#x then %#x), so this "+
				"runtime's callback slots cannot be counted this way",
			first, second,
		)
	}

	stride := second - first

	work()

	third := newCallbackProbe(3)

	if third <= second {
		t.Fatalf(
			"callback addresses stopped ascending (%#x then %#x); the slot count "+
				"below would be meaningless",
			second, third,
		)
	}

	gap := third - second
	if gap%stride != 0 {
		t.Fatalf(
			"callback addresses are %d apart after a stride of %d; the table is not "+
				"the uniform layout this count assumes",
			gap, stride,
		)
	}

	return int(gap/stride) - 1
}

// TestEnumerateMonitors_OneCallback ignores the results
// because a headless or session-0 runner reports no monitors.
func TestEnumerateMonitors_OneCallback(t *testing.T) {
	_, _ = enumerateMonitors()

	registered := countCallbackRegistrations(t, func() {
		for range callbackWorkloadRuns {
			_, _ = enumerateMonitors()
		}
	})

	if registered != 0 {
		t.Fatalf(
			"%d enumeration passes registered %d callbacks; each one is a slot the "+
				"process never gets back",
			callbackWorkloadRuns, registered,
		)
	}
}

func TestEnumerateMonitors_StatelessPasses(t *testing.T) {
	first, err := enumerateMonitors()
	if err != nil {
		t.Skipf("skipping: no monitors to enumerate (%v)", err)
	}

	second, err := enumerateMonitors()
	if err != nil {
		t.Fatalf("second pass after a first that found %d monitors: %v", len(first), err)
	}

	if len(second) != len(first) {
		t.Fatalf(
			"consecutive passes reported %d then %d monitors; the shared collector is "+
				"carrying state across passes",
			len(first), len(second),
		)
	}
}

func TestStartKeyboardHook_OneCallback(t *testing.T) {
	passThrough := func(string, string, bool) bool { return false }

	warmUp, err := StartKeyboardHook(passThrough)
	if err != nil {
		t.Skipf("skipping: cannot install a keyboard hook here (%v)", err)
	}

	warmUp.Stop()

	var installErr error

	registered := countCallbackRegistrations(t, func() {
		for range callbackWorkloadRuns {
			hook, err := StartKeyboardHook(passThrough)
			if err != nil {
				installErr = err

				return
			}

			hook.Stop()
		}
	})

	if installErr != nil {
		t.Fatalf("installing a keyboard hook after a successful first install: %v", installErr)
	}

	if registered != 0 {
		t.Fatalf(
			"%d install cycles registered %d callbacks; each one is a slot the process "+
				"never gets back",
			callbackWorkloadRuns, registered,
		)
	}
}
