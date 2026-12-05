//go:build integration && darwin

package darwin_test

import (
	"testing"

	"github.com/y3owk1n/neru/internal/adapter/platform/darwin"
)

// TestUIChangeSources_RunOnlyBetweenStartAndStop covers the front-switch and
// menu tracking sources, which fire system-wide. Starting the app watcher
// leaves them off, so nothing runs while hints auto-refresh is off, and a
// start and a stop turn them on and off again as often as hints open and
// close.
func TestUIChangeSources_RunOnlyBetweenStartAndStop(t *testing.T) {
	darwin.StartAppWatcher()
	t.Cleanup(darwin.StopAppWatcher)

	if got := darwin.UIChangeSourcesInstalled(); got != 0 {
		t.Fatalf("starting the app watcher installed %d UI change sources, want 0", got)
	}

	for cycle := range 3 {
		darwin.StartUIChangeSourcesInBackground()
		darwin.StartUIChangeSourcesInBackground()

		if got := darwin.UIChangeSourcesInstalled(); got != 2 {
			t.Fatalf("cycle %d: a start installed %d UI change sources, want 2", cycle, got)
		}

		darwin.StopUIChangeSourcesInBackground()

		if got := darwin.UIChangeSourcesInstalled(); got != 0 {
			t.Fatalf("cycle %d: %d UI change sources stayed installed after the stop", cycle, got)
		}
	}
}
