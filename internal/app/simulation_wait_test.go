package app_test

import (
	"testing"
	"time"
)

// Regression for #1324. A spent budget simulates a loaded runner waking the
// poll after the work finished.
func TestSimHarness_WaitForWithin(t *testing.T) {
	sim := &simHarness{t: t}

	const spent = -time.Second

	asked := 0

	sim.waitForWithin(spent, "work that finished while the process was starved", func() bool {
		asked++

		return true
	})

	if asked == 0 {
		t.Fatal(
			"waitForWithin returned without asking its condition once the budget was spent; " +
				"a journey descheduled past its deadline then fails on work that did happen",
		)
	}
}
