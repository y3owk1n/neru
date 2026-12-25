//go:build linux

package linux_test

import (
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/systray"
)

// Tests for the Linux quit race. The D-Bus transport isn't tested here because
// it needs a session bus.
//
// resetState clears the tray's process-wide state after the test. The parent
// package keeps its own copy.
func resetState(t *testing.T) {
	t.Helper()
	t.Cleanup(systray.ResetForTesting)
}

func TestQuitBeforeRunHeadless(t *testing.T) {
	resetState(t)

	systray.Quit()

	done := make(chan struct{})

	go func() {
		systray.RunHeadless(func() {}, func() {})
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunHeadless blocked forever after an early Quit")
	}
}
