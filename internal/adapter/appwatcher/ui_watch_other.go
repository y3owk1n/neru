//go:build !darwin

package appwatcher

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/derrors"
)

// platformWatchFocusedAppUI refuses, because only macOS reports an
// application's accessibility changes. Open hints scan again only when asked.
func platformWatchFocusedAppUI(_ *zap.Logger) error {
	return derrors.New(
		derrors.CodeNotSupported,
		"watching the focused application's UI is not supported on this platform",
	)
}

// platformStopWatchingUI has nothing to stop, since no watch ever starts.
func platformStopWatchingUI() {}
