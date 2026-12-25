//go:build linux && !cgo

package linux

import (
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// GlobalHotkeyListener is the stub for builds without cgo, which evdev needs.
type GlobalHotkeyListener struct{}

// NewGlobalHotkeyListener returns a stub listener.
func NewGlobalHotkeyListener(_ *zap.Logger) *GlobalHotkeyListener {
	return &GlobalHotkeyListener{}
}

// SetBinding does nothing without cgo.
func (l *GlobalHotkeyListener) SetBinding(_ string, _, _ func()) {}

// ClearBindings does nothing without cgo.
func (l *GlobalHotkeyListener) ClearBindings() {}

// Start returns CodeNotSupported without cgo, so the hotkey manager doesn't
// think bindings are live.
func (l *GlobalHotkeyListener) Start() error {
	return derrors.New(
		derrors.CodeNotSupported,
		"Wayland global hotkeys require CGO-enabled Linux builds",
	)
}

// Stop does nothing without cgo.
func (l *GlobalHotkeyListener) Stop() {}

// StopWithTimeout does nothing without cgo.
func (l *GlobalHotkeyListener) StopWithTimeout(_ time.Duration) bool { return true }

// IsRunning returns false without cgo.
func (l *GlobalHotkeyListener) IsRunning() bool { return false }
