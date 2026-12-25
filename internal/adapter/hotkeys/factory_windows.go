//go:build windows

package hotkeys

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/hotkeys/windows"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// NewManager returns the platform hotkey manager and registers it as the
// global one, which the macOS native callback needs.
func NewManager(logger *zap.Logger) ports.HotkeyPort {
	manager := windows.NewManager(logger)
	windows.SetGlobalManager(manager)

	return manager
}
