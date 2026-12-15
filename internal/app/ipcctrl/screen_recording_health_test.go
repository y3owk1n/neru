package ipcctrl_test

import (
	"context"
	"runtime"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/app/ipcctrl"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/config/loader"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/state"
	portmocks "github.com/y3owk1n/neru/internal/ports/mocks"
)

// TestIPCController_HealthScreenRecording pins the screen_recording row
// of neru doctor on macOS: the grant is shown, and a missing one does not make
// the doctor fail, since only vim mode and screen-capture hints need it.
func TestIPCController_HealthScreenRecording(t *testing.T) {
	// Subtests run in order: the second compares its Success with the first.
	var grantedSuccess bool

	for _, test := range []struct {
		name    string
		granted bool
		want    string
	}{
		{"granted", true, "ok"},
		{"not granted", false, "not granted (needed for vim mode and screen-capture hints)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			logger := zap.NewNop()
			controller := ipcctrl.New(ipcctrl.Deps{
				ConfigService: loader.NewService(cfg, "", logger, nil),
				AppState:      state.NewAppState(),
				Config:        cfg,
				System: &portmocks.MockSystemPort{
					CheckScreenCapturePermissionFunc: func(context.Context) bool {
						return test.granted
					},
				},
				Logger: logger,
			})
			controller.SetInfrastructure(&portmocks.MockEventTapPort{}, &portmocks.MockIPCPort{})

			resp := controller.HandleCommand(
				context.Background(),
				ipc.Command{Action: domain.CommandHealth},
			)

			if test.granted {
				grantedSuccess = resp.Success
			} else if resp.Success != grantedSuccess {
				t.Errorf("a missing grant changed Success to %v", resp.Success)
			}

			healthData, _ := resp.Data.(map[string]any)
			components, _ := healthData["components"].(map[string]string)

			got, present := components["screen_recording"]
			if runtime.GOOS != "darwin" {
				if present {
					t.Errorf("screen_recording = %q, want no row off macOS", got)
				}

				return
			}

			if got != test.want {
				t.Errorf("screen_recording = %q, want %q", got, test.want)
			}
		})
	}
}
