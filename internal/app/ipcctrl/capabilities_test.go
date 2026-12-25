package ipcctrl_test

import (
	"context"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/app/ipcctrl"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	"github.com/y3owk1n/neru/v2/internal/ports"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

const testOS = "testos"

func TestIPCController_StatusCapabilities(t *testing.T) {
	cfg := config.DefaultConfig()
	appState := state.NewAppState()
	logger := zap.NewNop()
	configService := loader.NewService(cfg, "", logger, nil)
	system := &portmocks.MockSystemPort{
		CapabilitiesFunc: func() ports.PlatformCapabilities {
			return ports.PlatformCapabilities{
				Platform: testOS,
				Overlay: ports.FeatureCapability{
					Status: ports.FeatureStatusStub,
					Detail: "not implemented",
				},
			}
		},
	}

	controller := ipcctrl.New(ipcctrl.Deps{
		ConfigService: configService,
		AppState:      appState,
		Config:        cfg,
		System:        system,
		Logger:        logger,
	})

	resp := controller.HandleCommand(
		context.Background(),
		ipc.Command{Action: domain.CommandStatus},
	)
	if !resp.Success {
		t.Fatalf("HandleCommand(status) success = false, want true")
	}

	statusData := wireObject(t, resp.Data)

	capabilities, capabilitiesOK := statusData["capabilities"].(map[string]any)
	if !capabilitiesOK {
		t.Fatalf("capabilities type = %T, want map[string]any", statusData["capabilities"])
	}

	profile, profileOK := statusData["profile"].(map[string]any)
	if !profileOK {
		t.Fatalf("profile type = %T, want map[string]any", statusData["profile"])
	}

	if capabilities["platform"] != testOS {
		t.Fatalf("platform = %v, want testos", capabilities["platform"])
	}

	if capabilities["overlay"] != string(ports.FeatureStatusStub) {
		t.Fatalf("overlay capability = %v, want stub", capabilities["overlay"])
	}

	// The response must carry every registered capability. A hand-kept subset
	// drifted before, when the Windows doctor listed eight of ten.
	for _, entry := range (ports.PlatformCapabilities{}).Entries() {
		if _, present := capabilities[string(entry.Key)]; !present {
			t.Errorf(
				"capability %q (field %s) is missing from the status response; "+
					"capabilitiesMap must iterate PlatformCapabilities.Entries()",
				entry.Key,
				entry.Field,
			)
		}
	}

	primaryMod, primaryModOK := profile["primary_modifier"].(string)
	if !primaryModOK || primaryMod == "" {
		t.Fatalf(
			"profile.primary_modifier = %v (%T), want non-empty string",
			profile["primary_modifier"],
			profile["primary_modifier"],
		)
	}

	displayServer, displayServerOK := profile["display_server"].(string)
	if !displayServerOK || displayServer == "" {
		t.Fatalf(
			"profile.display_server = %v (%T), want non-empty string",
			profile["display_server"],
			profile["display_server"],
		)
	}
}

func TestIPCController_HealthStubs(t *testing.T) {
	cfg := config.DefaultConfig()
	appState := state.NewAppState()
	logger := zap.NewNop()
	configService := loader.NewService(cfg, "", logger, nil)
	system := &portmocks.MockSystemPort{
		CapabilitiesFunc: func() ports.PlatformCapabilities {
			return ports.PlatformCapabilities{
				Platform: testOS,
				Process: ports.FeatureCapability{
					Status: ports.FeatureStatusStub,
					Detail: "not implemented",
				},
			}
		},
	}

	controller := ipcctrl.New(ipcctrl.Deps{
		ConfigService: configService,
		AppState:      appState,
		Config:        cfg,
		System:        system,
		Logger:        logger,
	})

	resp := controller.HandleCommand(
		context.Background(),
		ipc.Command{Action: domain.CommandHealth},
	)
	if resp.Success {
		t.Fatalf("HandleCommand(health) success = true, want false")
	}

	healthData, healthDataOK := resp.Data.(map[string]any)
	if !healthDataOK {
		t.Fatalf("health data type = %T, want map[string]any", resp.Data)
	}

	components, componentsOK := healthData["components"].(map[string]string)
	if !componentsOK {
		t.Fatalf("components type = %T, want map[string]string", healthData["components"])
	}

	profile, profileOK := healthData["profile"].(map[string]any)
	if !profileOK {
		t.Fatalf("profile type = %T, want map[string]any", healthData["profile"])
	}

	if components["capability.process"] != string(ports.FeatureStatusStub) {
		t.Fatalf(
			"capability.process = %v, want stub",
			components["capability.process"],
		)
	}

	profileOS, profileOSOK := profile["os"].(string)
	if !profileOSOK || profileOS == "" {
		t.Fatalf("profile.os = %v (%T), want non-empty string", profile["os"], profile["os"])
	}
}

// On Linux "stub" can mean focused-app inspection is missing or that nothing
// is focused. The status reason says which.
func TestIPCController_StubReason(t *testing.T) {
	const reason = "focused-app inspection found no focused window on linux backend x11"

	cfg := config.DefaultConfig()
	logger := zap.NewNop()
	system := &portmocks.MockSystemPort{
		CapabilitiesFunc: func() ports.PlatformCapabilities {
			return ports.PlatformCapabilities{
				Platform: testOS,
				Process: ports.FeatureCapability{
					Status: ports.FeatureStatusStub,
					Detail: reason,
				},
			}
		},
	}

	controller := ipcctrl.New(ipcctrl.Deps{
		ConfigService: loader.NewService(cfg, "", logger, nil),
		AppState:      state.NewAppState(),
		Config:        cfg,
		System:        system,
		Logger:        logger,
	})

	resp := controller.HandleCommand(
		context.Background(),
		ipc.Command{Action: domain.CommandStatus},
	)

	statusData := wireObject(t, resp.Data)

	capabilities, capabilitiesOK := statusData["capabilities"].(map[string]any)
	if !capabilitiesOK {
		t.Fatalf("capabilities type = %T, want map[string]any", statusData["capabilities"])
	}

	if got := capabilities["process_detail"]; got != reason {
		t.Errorf("process_detail = %v, want %q; without it `neru doctor` prints a bare "+
			"\"stub\" and an unfocused desktop is indistinguishable from a broken one",
			got, reason)
	}
}

func TestIPCController_SupportedNoReason(t *testing.T) {
	cfg := config.DefaultConfig()
	logger := zap.NewNop()
	system := &portmocks.MockSystemPort{
		CapabilitiesFunc: func() ports.PlatformCapabilities {
			return ports.PlatformCapabilities{
				Platform: testOS,
				Process: ports.FeatureCapability{
					Status: ports.FeatureStatusSupported,
					Detail: "_NET_ACTIVE_WINDOW / WM_CLASS",
				},
			}
		},
	}

	controller := ipcctrl.New(ipcctrl.Deps{
		ConfigService: loader.NewService(cfg, "", logger, nil),
		AppState:      state.NewAppState(),
		Config:        cfg,
		System:        system,
		Logger:        logger,
	})

	resp := controller.HandleCommand(
		context.Background(),
		ipc.Command{Action: domain.CommandStatus},
	)

	statusData := wireObject(t, resp.Data)

	capabilities, capabilitiesOK := statusData["capabilities"].(map[string]any)
	if !capabilitiesOK {
		t.Fatalf("capabilities type = %T, want map[string]any", statusData["capabilities"])
	}

	if got, present := capabilities["process_detail"]; present {
		t.Errorf("process_detail = %v on a supported capability; the sibling key exists "+
			"to explain a capability that did not answer", got)
	}
}

// reportingOverlay is an overlay port that reports its backend, as real
// overlay managers do through the adapter.
type reportingOverlay struct {
	*portmocks.MockOverlayPort

	capability ports.FeatureCapability
}

func (o *reportingOverlay) OverlayCapabilities() ports.FeatureCapability {
	return o.capability
}

func TestIPCController_OverlayBackend(t *testing.T) {
	cfg := config.DefaultConfig()
	appState := state.NewAppState()
	logger := zap.NewNop()
	configService := loader.NewService(cfg, "", logger, nil)
	system := &portmocks.MockSystemPort{
		CapabilitiesFunc: func() ports.PlatformCapabilities {
			return ports.PlatformCapabilities{
				Platform: testOS,
				Overlay: ports.FeatureCapability{
					Status: ports.FeatureStatusSupported,
					Detail: "preset text that names what was built",
				},
			}
		},
	}
	overlay := &reportingOverlay{
		MockOverlayPort: &portmocks.MockOverlayPort{},
		capability: ports.FeatureCapability{
			Status: ports.FeatureStatusSupported,
			Detail: "layered Win32 window + GDI",
		},
	}

	controller := ipcctrl.New(ipcctrl.Deps{
		ConfigService: configService,
		AppState:      appState,
		Config:        cfg,
		System:        system,
		Overlay:       overlay,
		Logger:        logger,
	})

	resp := controller.HandleCommand(
		context.Background(),
		ipc.Command{Action: domain.CommandStatus},
	)
	if !resp.Success {
		t.Fatalf("HandleCommand(status) success = false, want true")
	}

	statusData := wireObject(t, resp.Data)

	capabilities, capabilitiesOK := statusData["capabilities"].(map[string]any)
	if !capabilitiesOK {
		t.Fatalf("capabilities type = %T, want map[string]any", statusData["capabilities"])
	}

	if capabilities["overlay_detail"] != "layered Win32 window + GDI" {
		t.Fatalf(
			"overlay_detail = %v, want the overlay's own report, not the preset",
			capabilities["overlay_detail"],
		)
	}
}
