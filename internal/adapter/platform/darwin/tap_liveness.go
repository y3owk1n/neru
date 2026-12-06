//go:build darwin

package darwin

/*
#include "eventtap.h"
*/
import "C"

// RecheckEventTaps turns back on, without waiting, any event tap macOS turned
// off while Neru wants it on.
func RecheckEventTaps() {
	C.NeruRecheckEventTaps()
}

// EventTapLiveness reports how many times a tap was turned back on after macOS
// turned it off, and whether the last recheck found one that stayed off.
func EventTapLiveness() (int, bool) {
	return int(C.NeruEventTapReenableCount()), C.NeruEventTapStuck() != 0
}
