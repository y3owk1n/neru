package ipcctrl_test

import (
	"context"
	"runtime"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/app/ipcctrl"
	"github.com/y3owk1n/neru/v2/internal/app/services"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

func TestIPCController_HealthScreenRecording(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name    string
		granted bool
		want    string
	}{
		{"granted", true, "ok"},
		{"not granted", false, "not granted (needed for vim mode and screen-capture hints, restart Neru after granting)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := config.DefaultConfig()
			logger := zap.NewNop()
			accessibility := &portmocks.MockAccessibilityPort{}
			overlay := &portmocks.MockOverlayPort{}
			mouse := &portmocks.MockMousePort{}
			system := &portmocks.MockSystemPort{
				CheckScreenCapturePermissionFunc: func(context.Context) bool {
					return test.granted
				},
			}
			controller := ipcctrl.New(ipcctrl.Deps{
				HintService: services.NewHintService(
					accessibility, overlay, system, nil, cfg.Hints, logger, nil,
				),
				GridService: services.NewGridService(overlay),
				ActionService: services.NewActionService(
					accessibility,
					mouse,
					overlay,
					system,
					logger,
				),
				ScrollService: services.NewScrollService(
					accessibility,
					mouse,
					system,
					cfg.Scroll,
					logger,
				),
				ConfigService: loader.NewService(cfg, "", logger, nil),
				AppState:      state.NewAppState(),
				Config:        cfg,
				System:        system,
				Logger:        logger,
			})

			ipcServer := &portmocks.MockIPCPort{}

			err := ipcServer.Start(context.Background())
			if err != nil {
				t.Fatalf("Start() error = %v", err)
			}

			controller.SetInfrastructure(&portmocks.MockEventTapPort{}, ipcServer)

			resp := controller.HandleCommand(
				context.Background(),
				ipc.Command{Action: domain.CommandHealth},
			)

			healthData, _ := resp.Data.(map[string]any)
			components, _ := healthData["components"].(map[string]string)

			if !resp.Success {
				t.Errorf("Success = false, want true, components = %v", components)
			}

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
