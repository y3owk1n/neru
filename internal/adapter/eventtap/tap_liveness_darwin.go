//go:build darwin

package eventtap

import (
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// The liveness watcher and health type assert this on macOS.
var _ ports.EventTapLivenessChecker = (*Adapter)(nil)

// CheckLiveness rechecks the mode and hotkey taps and returns what the previous
// recheck found.
func (a *Adapter) CheckLiveness() ports.TapLiveness {
	live := darwin.EventTapLiveness()

	darwin.RecheckEventTaps()

	return live
}
