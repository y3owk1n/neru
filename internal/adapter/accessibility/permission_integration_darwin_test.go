//go:build integration && darwin

package accessibility_test

import (
	"os"
	"sync"
	"testing"
	"time"

	darwinplatform "github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
)

// integrationScanBudget bounds a live AX call. It only catches hangs. The
// suite takes a couple of seconds when AX responds.
const integrationScanBudget = 30 * time.Second

// runWithinBudget fails the test if work runs past the budget, since the AX
// client ignores its context. work must not call t.Fatal. Assert after this
// returns.
func runWithinBudget(t *testing.T, what string, work func()) {
	t.Helper()

	done := make(chan struct{})

	go func() {
		defer close(done)

		work()
	}()

	select {
	case <-done:
	case <-time.After(integrationScanBudget):
		t.Fatalf(
			"%s did not return within %s; the accessibility server of the frontmost "+
				"application is not answering, so the call is stuck in the native AX bridge",
			what,
			integrationScanBudget,
		)
	}
}

// hasInputPermission reports whether this process has Accessibility
// permission. Resolved once per run.
var hasInputPermission = sync.OnceValue(darwinplatform.CheckAccessibilityPermissions)

// requireInputPermission skips a test that needs macOS Accessibility
// permission. AX reads and synthetic input share one TCC gate, and without it
// moves are dropped and no window is found.
//
// Run them with `just test-desktop` (or test-all) with Accessibility granted
// to the terminal. CI (-short) skips them.
func requireInputPermission(t *testing.T) {
	t.Helper()

	if !hasInputPermission() {
		t.Skip(
			"macOS Accessibility permission is not granted to this process, so posted " +
				"input is dropped and the AX tree is unreadable; grant it under System " +
				"Settings > Privacy & Security > Accessibility to run this",
		)
	}
}

// requireDesktop skips unless the run opted into driving the real desktop
// (cursor, keyboard, overlays). `just test-desktop` sets the variable.
func requireDesktop(t *testing.T) {
	t.Helper()

	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}
}
