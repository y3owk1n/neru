package app

import (
	"context"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

// HotkeyService and HotkeyReleaseService alias the hotkey contracts in
// ports, so backends can target them without importing app.
type (
	// HotkeyService registers global hotkeys.
	HotkeyService = ports.HotkeyPort
	// HotkeyReleaseService is the optional press and release extension,
	// macOS only. Type assert for it and fall back to Register.
	HotkeyReleaseService = ports.HotkeyReleaseRegistrar
)

// Watcher aliases ports.AppWatcherPort, the app lifecycle contract.
type Watcher = ports.AppWatcherPort

// ModeService is the interface grid, hints and scroll services share.
type ModeService interface {
	// Show activates the mode's overlay.
	Show(ctx context.Context) error

	// Hide deactivates the mode's overlay.
	Hide(ctx context.Context) error
}
