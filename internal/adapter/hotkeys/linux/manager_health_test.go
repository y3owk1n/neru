//go:build linux

package linux

import (
	"testing"
	"time"

	"go.uber.org/zap"

	eventtaplinux "github.com/y3owk1n/neru/v2/internal/adapter/eventtap/linux"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

func TestManager_HealthCheck(t *testing.T) {
	tests := []struct {
		name      string
		backend   platform.LinuxBackend
		callbacks int
		started   bool
		want      bool
	}{
		{
			name:      "x11 has no evdev listener to monitor",
			backend:   platform.BackendX11,
			callbacks: 1,
			want:      true,
		},
		{
			name:    "wayland with nothing registered",
			backend: platform.BackendWaylandWlroots,
			want:    true,
		},
		{
			// The #1092 case. Hotkeys are bound but the listener never started, so nothing
			// reads the keyboard until recovery restarts it.
			name:      "wayland with hotkeys registered and the listener not started",
			backend:   platform.BackendWaylandWlroots,
			callbacks: 1,
			want:      false,
		},
		{
			// The listener started once and has since stopped.
			name:      "wayland with hotkeys registered and the listener stopped",
			backend:   platform.BackendWaylandWlroots,
			callbacks: 1,
			started:   true,
			want:      false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			mgr := NewManager(zap.NewNop())
			mgr.backend = testCase.backend
			mgr.waylandHotkeys = eventtaplinux.NewGlobalHotkeyListener(nil)
			mgr.waylandStarted = testCase.started

			for i := range testCase.callbacks {
				mgr.callbacks[ports.HotkeyID(i+1)] = hotkeyCallbacks{}
			}

			if got := mgr.HealthCheck(); got != testCase.want {
				t.Errorf("HealthCheck() = %v, want %v", got, testCase.want)
			}
		})
	}
}

// runningListener is a started listener with no keyboard, as after the last one
// is unplugged.
type runningListener struct{}

func (runningListener) SetBinding(string, func(), func())  {}
func (runningListener) ClearBindings()                     {}
func (runningListener) Start() error                       { return nil }
func (runningListener) IsRunning() bool                    { return true }
func (runningListener) StopWithTimeout(time.Duration) bool { return true }

func TestManager_HealthCheckNoKeyboards(t *testing.T) {
	mgr := NewManager(zap.NewNop())
	mgr.backend = platform.BackendWaylandWlroots
	mgr.waylandHotkeys = runningListener{}
	mgr.waylandStarted = true
	mgr.callbacks[1] = hotkeyCallbacks{}

	if !mgr.HealthCheck() {
		t.Error("HealthCheck() = false for a running listener with no keyboard, want true")
	}
}
