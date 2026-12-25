//go:build darwin

package eventtap

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap/darwin"
	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap/tap"
)

// NewEventTap returns the Quartz event tap on macOS.
func NewEventTap(callback tap.Callback, logger *zap.Logger) tap.Tap {
	built := darwin.NewEventTap(callback, logger)
	if built == nil {
		// Return an untyped nil so callers' `tap != nil` check works.
		return nil
	}

	return built
}
