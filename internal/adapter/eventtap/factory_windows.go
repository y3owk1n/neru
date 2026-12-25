//go:build windows

package eventtap

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap/tap"
	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap/windows"
)

// NewEventTap returns the low-level keyboard hook on Windows.
func NewEventTap(callback tap.Callback, logger *zap.Logger) tap.Tap {
	built := windows.NewEventTap(callback, logger)
	if built == nil {
		// Return an untyped nil so callers' `tap != nil` check works.
		return nil
	}

	return built
}
