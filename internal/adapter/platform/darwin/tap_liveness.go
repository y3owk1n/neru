//go:build darwin

package darwin

/*
#include "eventtap.h"
*/
import "C"

import "github.com/y3owk1n/neru/v2/internal/ports"

// RecheckEventTaps re-enables any event tap macOS turned off. Doesn't wait.
func RecheckEventTaps() {
	C.NeruRecheckEventTaps()
}

// EventTapLiveness reports the tap counts and what the previous recheck found.
func EventTapLiveness() ports.TapLiveness {
	return ports.TapLiveness{
		Reenabled:         int(C.NeruEventTapReenableCount()),
		Stuck:             C.NeruEventTapStuck() != 0,
		PermissionReturns: int(C.NeruAccessibilityReturnCount()),
	}
}
