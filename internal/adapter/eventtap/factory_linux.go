//go:build linux

package eventtap

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap/linux"
	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap/tap"
)

// NewEventTap returns the Linux event tap, X11 or evdev on Wayland, picked at
// runtime.
func NewEventTap(callback tap.Callback, logger *zap.Logger) tap.Tap {
	built := linux.NewEventTap(callback, logger)
	if built == nil {
		// Return an untyped nil so callers' `tap != nil` check works.
		return nil
	}

	return built
}
