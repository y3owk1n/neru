//go:build !darwin && !windows && !linux

package appwatcher

import "github.com/y3owk1n/neru/v2/internal/derrors"

// platformWatchFocusedAppUI is not supported here.
func platformWatchFocusedAppUI() error {
	return derrors.New(
		derrors.CodeNotSupported,
		"watching the focused application's UI is not supported on this platform",
	)
}

// platformStopWatchingUI does nothing, since no watch starts.
func platformStopWatchingUI() {}
