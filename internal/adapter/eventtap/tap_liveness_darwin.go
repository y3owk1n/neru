//go:build darwin

package eventtap

import (
	"github.com/y3owk1n/neru/internal/adapter/platform/darwin"
	"github.com/y3owk1n/neru/internal/ports"
)

// Ensure the adapter keeps declaring the optional liveness check on macOS,
// which the liveness watcher and health type-assert.
var _ ports.EventTapLivenessChecker = (*Adapter)(nil)

// CheckLiveness rechecks both macOS taps, the mode tap and the hotkey tap, and
// reports what the previous recheck found.
func (a *Adapter) CheckLiveness() ports.TapLiveness {
	reenabled, stuck := darwin.EventTapLiveness()

	darwin.RecheckEventTaps()

	return ports.TapLiveness{Reenabled: reenabled, Stuck: stuck}
}
