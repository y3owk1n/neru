//go:build linux

package overlay

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/linux"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
)

// Init builds the process-wide overlay manager.
func Init(logger *zap.Logger) manager.Interface { return linux.Init(logger) }

// Get returns the process-wide overlay manager, or nil before Init. Since
// #1213 only the Linux event tap calls it. Everything else goes through
// ports.OverlayPort.
func Get() manager.Interface {
	built := linux.Get()
	if built == nil {
		// Avoid a typed nil that passes "m != nil" checks.
		return nil
	}

	return built
}
