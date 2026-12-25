package ipcctrl_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/app/ipcctrl"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

// testGridCharsToSet is the character set the config-set cases switch the grid
// to, and testGridLabelsFromChars the labels a grid built from it gets.
const (
	testGridCharsToSet      = "asdf"
	testGridLabelsFromChars = "ASDF"
)

func newTestController() *ipcctrl.Controller {
	cfg := config.DefaultConfig()
	appState := state.NewAppState()
	logger, _ := zap.NewDevelopment()
	// Without WithWritten the controller can't re-derive, which the config-set
	// cases below test.
	configService := loader.NewService(cfg, "", logger, nil).
		WithWritten(config.DefaultConfigForDecoding())

	return ipcctrl.New(ipcctrl.Deps{
		ConfigService: configService,
		AppState:      appState,
		Config:        cfg,
		Logger:        logger,
	})
}

func TestIPCController_HandlePing(t *testing.T) {
	controller := newTestController()

	ctx := context.Background()

	commandResponse := controller.HandleCommand(ctx, ipc.Command{Action: domain.CommandPing})

	if !commandResponse.Success {
		t.Errorf("Expected success=true, got %v", commandResponse.Success)
	}

	if commandResponse.Message != "pong" {
		t.Errorf("Expected message='pong', got %q", commandResponse.Message)
	}

	if commandResponse.Code != ipc.CodeOK {
		t.Errorf("Expected code=%s, got %s", ipc.CodeOK, commandResponse.Code)
	}
}

func TestIPCController_HandleStart(t *testing.T) {
	controller := newTestController()

	ctx := context.Background()

	// NewAppState starts enabled.
	controller.AppState.SetEnabled(false)

	commandResponse := controller.HandleCommand(ctx, ipc.Command{Action: domain.CommandStart})
	if !commandResponse.Success {
		t.Errorf("Expected success=true, got %v", commandResponse.Success)
	}

	if !controller.AppState.IsEnabled() {
		t.Error("Expected state to be enabled after start")
	}

	// A second start fails while running.
	commandResponse = controller.HandleCommand(ctx, ipc.Command{Action: domain.CommandStart})
	if commandResponse.Success {
		t.Error("Expected success=false when already running")
	}

	if commandResponse.Code != ipc.CodeAlreadyRunning {
		t.Errorf("Expected code=%s, got %s", ipc.CodeAlreadyRunning, commandResponse.Code)
	}
}

func TestIPCController_HandleStop(t *testing.T) {
	controller := newTestController()

	ctx := context.Background()

	// NewAppState starts enabled.
	controller.AppState.SetEnabled(false)

	commandResponse := controller.HandleCommand(ctx, ipc.Command{Action: domain.CommandStop})
	if commandResponse.Success {
		t.Error("Expected success=false when not running")
	}

	if commandResponse.Code != ipc.CodeNotRunning {
		t.Errorf("Expected code=%s, got %s", ipc.CodeNotRunning, commandResponse.Code)
	}

	controller.AppState.SetEnabled(true)

	commandResponse = controller.HandleCommand(ctx, ipc.Command{Action: domain.CommandStop})
	if !commandResponse.Success {
		t.Errorf("Expected success=true, got %v", commandResponse.Success)
	}

	if controller.AppState.IsEnabled() {
		t.Error("Expected state to be disabled after stop")
	}
}

func TestIPCController_HandleConfig(t *testing.T) {
	controller := newTestController()

	ctx := context.Background()

	commandResponse := controller.HandleCommand(ctx, ipc.Command{Action: domain.CommandConfig})
	if !commandResponse.Success {
		t.Errorf("Expected success=true, got %v", commandResponse.Success)
	}

	if commandResponse.Data == nil {
		t.Error("Expected non-nil data with config struct")
	}

	// The dump uses config.toml names.
	document := wireObject(t, commandResponse.Data)
	for _, key := range []string{"general", "recursive_grid", "mouse_action_indicator", "hotkeys"} {
		if _, present := document[key]; !present {
			t.Errorf("the config dump has no %q key", key)
		}
	}

	if _, present := document["recursiveGrid"]; present {
		t.Error("the config dump uses the Go field name recursiveGrid")
	}
}

func TestIPCController_HandleActionAndScroll(t *testing.T) {
	controller := newTestController()

	ctx := context.Background()

	scrollResponse := controller.HandleCommand(ctx, ipc.Command{Action: actionScroll})
	if scrollResponse.Code == ipc.CodeUnknownCommand {
		t.Error("Scroll command should be recognized")
	}
}

func TestIPCController_UnknownCommand(t *testing.T) {
	controller := newTestController()

	ctx := context.Background()

	commandResponse := controller.HandleCommand(ctx, ipc.Command{Action: "unknown_command"})
	if commandResponse.Success {
		t.Error("Expected success=false for unknown command")
	}

	if commandResponse.Code != ipc.CodeUnknownCommand {
		t.Errorf("Expected code=%s, got %s", ipc.CodeUnknownCommand, commandResponse.Code)
	}
}

func TestIPCController_ConfigSetString(t *testing.T) {
	controller := newTestController()

	ctx := context.Background()

	commandResponse := controller.HandleCommand(ctx, ipc.Command{
		Action: domain.CommandConfigSet,
		Args:   []string{"hints.hint_characters", "qwerty"},
	})

	if !commandResponse.Success {
		t.Fatalf(
			"Expected success=true, got %v: %s",
			commandResponse.Success,
			commandResponse.Message,
		)
	}

	if commandResponse.Code != ipc.CodeOK {
		t.Fatalf("Expected code=%s, got %s", ipc.CodeOK, commandResponse.Code)
	}

	cfgResp := controller.HandleCommand(ctx, ipc.Command{Action: domain.CommandConfig})
	cfg := dumpedConfig(t, cfgResp)

	if cfg.Hints.HintCharacters != "qwerty" {
		t.Errorf("Expected hint_characters='qwerty', got %q", cfg.Hints.HintCharacters)
	}
}

func TestIPCController_ConfigSetInvalidKey(t *testing.T) {
	controller := newTestController()

	ctx := context.Background()

	commandResponse := controller.HandleCommand(ctx, ipc.Command{
		Action: domain.CommandConfigSet,
		Args:   []string{"hints.nonexistent", "value"},
	})

	if commandResponse.Success {
		t.Fatal("Expected success=false for invalid key")
	}

	if commandResponse.Code != ipc.CodeInvalidInput {
		t.Fatalf("Expected code=%s, got %s", ipc.CodeInvalidInput, commandResponse.Code)
	}
}

func TestIPCController_ConfigSetMissingArgs(t *testing.T) {
	controller := newTestController()

	ctx := context.Background()

	commandResponse := controller.HandleCommand(ctx, ipc.Command{
		Action: domain.CommandConfigSet,
		Args:   []string{"hints.hint_characters"},
	})

	if commandResponse.Success {
		t.Fatal("Expected success=false for missing args")
	}

	if commandResponse.Code != ipc.CodeInvalidInput {
		t.Fatalf("Expected code=%s, got %s", ipc.CodeInvalidInput, commandResponse.Code)
	}
}

func TestIPCController_ConfigSetNoReload(t *testing.T) {
	controller := newTestController()
	ctx := context.Background()

	// Default config: grid_cols=3, grid_rows=3, keys="rtyfghvbn" (9 chars).

	// Step 1: grid_cols to 4 with --no-reload. 4*3=12 cells against 9 keys would
	// fail validation without --no-reload.
	resp := controller.HandleCommand(ctx, ipc.Command{
		Action: domain.CommandConfigSet,
		Args:   []string{"recursive_grid.grid_cols", "4", "--no-reload"},
	})
	if !resp.Success {
		t.Fatalf("--no-reload grid_cols: expected success, got %v: %s",
			resp.Success, resp.Message)
	}

	if resp.Code != ipc.CodeOK {
		t.Fatalf("--no-reload grid_cols: expected code %s, got %s",
			ipc.CodeOK, resp.Code)
	}

	if !strings.Contains(resp.Message, "reload required") {
		t.Fatalf("--no-reload grid_cols: message should contain 'reload required', got %q",
			resp.Message)
	}

	// Step 2: fix keys to 12 chars.
	resp = controller.HandleCommand(ctx, ipc.Command{
		Action: domain.CommandConfigSet,
		Args:   []string{"recursive_grid.keys", "abcdefghijkl", "--no-reload"},
	})
	if !resp.Success {
		t.Fatalf("--no-reload keys: expected success, got %v: %s",
			resp.Success, resp.Message)
	}

	// Step 3: an unrelated set without --no-reload. Full validation must see the
	// earlier --no-reload changes.
	resp = controller.HandleCommand(ctx, ipc.Command{
		Action: domain.CommandConfigSet,
		Args:   []string{"recursive_grid.min_size_width", "2"},
	})
	if !resp.Success {
		t.Fatalf("regular set after --no-reload: expected success, got %v: %s",
			resp.Success, resp.Message)
	}

	// Step 4: verify final state.
	cfgResp := controller.HandleCommand(ctx, ipc.Command{Action: domain.CommandConfig})

	cfg := dumpedConfig(t, cfgResp)

	if cfg.RecursiveGrid.GridCols != 4 {
		t.Errorf("expected grid_cols=4, got %d", cfg.RecursiveGrid.GridCols)
	}

	if cfg.RecursiveGrid.Keys != "abcdefghijkl" {
		t.Errorf("expected keys=%q, got %q", "abcdefghijkl", cfg.RecursiveGrid.Keys)
	}

	if cfg.RecursiveGrid.MinSizeWidth != 2 {
		t.Errorf("expected min_size_width=2, got %d", cfg.RecursiveGrid.MinSizeWidth)
	}
}

func TestIPCController_UpdateConfig(t *testing.T) {
	controller := newTestController()
	ctx := context.Background()

	commandResponse := controller.HandleCommand(ctx, ipc.Command{Action: domain.CommandConfig})
	if !commandResponse.Success {
		t.Fatalf("Expected success=true, got %v", commandResponse.Success)
	}

	initialCfg := dumpedConfig(t, commandResponse)

	newCfg := config.DefaultConfig()
	newCfg.Hints.Enabled = !initialCfg.Hints.Enabled
	controller.UpdateConfig(newCfg)

	commandResponse = controller.HandleCommand(ctx, ipc.Command{Action: domain.CommandConfig})
	if !commandResponse.Success {
		t.Fatalf("Expected success=true after update, got %v", commandResponse.Success)
	}

	updatedCfg := dumpedConfig(t, commandResponse)

	if updatedCfg.Hints.Enabled != newCfg.Hints.Enabled {
		t.Errorf("Expected Hints.Enabled=%v after UpdateConfig, got %v",
			newCfg.Hints.Enabled, updatedCfg.Hints.Enabled)
	}
}

func TestIPCController_ConfigSetUppercase(t *testing.T) {
	controller := newTestController()

	ctx := context.Background()

	commandResponse := controller.HandleCommand(ctx, ipc.Command{
		Action: domain.CommandConfigSet,
		Args:   []string{"grid.row_labels", "xy"},
	})

	if !commandResponse.Success {
		t.Fatalf("Expected success=true, got %v: %s",
			commandResponse.Success, commandResponse.Message)
	}

	cfgResp := controller.HandleCommand(ctx, ipc.Command{Action: domain.CommandConfig})

	cfg := dumpedConfig(t, cfgResp)

	if cfg.Grid.RowLabels != "XY" {
		t.Errorf("Expected grid.row_labels=%q, got %q", "XY", cfg.Grid.RowLabels)
	}
}

// dumpedConfig decodes a `config` reply into a Config without a JSON round
// trip, which would turn integers into floats. It skips the hotkey tables.
func dumpedConfig(t *testing.T, resp ipc.Response) *config.Config {
	t.Helper()

	document, isTable := resp.Data.(map[string]any)
	if !isTable {
		t.Fatalf("config data = %T, want a table", resp.Data)
	}

	var file bytes.Buffer

	err := toml.NewEncoder(&file).Encode(document)
	if err != nil {
		t.Fatalf("the config dump does not encode as TOML: %v", err)
	}

	var cfg config.Config

	_, err = toml.Decode(file.String(), &cfg)
	if err != nil {
		t.Fatalf("the config dump does not decode as a config file: %v\n%s", err, file.String())
	}

	return &cfg
}

// setConfigField runs one `neru config set` and returns the config the daemon
// holds after it.
func setConfigField(t *testing.T, controller *ipcctrl.Controller, args ...string) *config.Config {
	t.Helper()

	ctx := context.Background()

	setResp := controller.HandleCommand(ctx, ipc.Command{
		Action: domain.CommandConfigSet,
		Args:   args,
	})
	if !setResp.Success {
		t.Fatalf("config set %v failed: %s", args, setResp.Message)
	}

	cfgResp := controller.HandleCommand(ctx, ipc.Command{Action: domain.CommandConfig})

	cfg := dumpedConfig(t, cfgResp)

	return cfg
}

func TestIPCController_ConfigSetGridChars(t *testing.T) {
	cfg := setConfigField(t, newTestController(), "grid.characters", testGridCharsToSet)

	if cfg.Grid.RowLabels != testGridLabelsFromChars {
		t.Errorf("Expected grid.row_labels=%q, got %q", testGridLabelsFromChars, cfg.Grid.RowLabels)
	}

	if cfg.Grid.ColLabels != testGridLabelsFromChars {
		t.Errorf("Expected grid.col_labels=%q, got %q", testGridLabelsFromChars, cfg.Grid.ColLabels)
	}
}

func TestIPCController_ConfigSetTheme(t *testing.T) {
	cfg := setConfigField(t, newTestController(), "theme.light.surface", "#123456")

	if got := cfg.Hints.UI.BackgroundColor.Light; got != "#F2123456" {
		t.Errorf("Expected hints background %q, got %q", "#F2123456", got)
	}
}

func TestIPCController_ConfigSetNoReloadGrid(t *testing.T) {
	controller := newTestController()

	setConfigField(t, controller, "grid.characters", testGridCharsToSet, "--no-reload")

	cfg := setConfigField(t, controller, "grid.hide_unmatched", "true", "--no-reload")

	if cfg.Grid.RowLabels != testGridLabelsFromChars {
		t.Errorf("Expected grid.row_labels=%q, got %q", testGridLabelsFromChars, cfg.Grid.RowLabels)
	}
}

func TestIPCController_ConfigSetOwnLabels(t *testing.T) {
	controller := newTestController()

	setConfigField(t, controller, "grid.row_labels", "xy")

	cfg := setConfigField(t, controller, "grid.characters", testGridCharsToSet)

	if cfg.Grid.RowLabels != "XY" {
		t.Errorf("Expected grid.row_labels=%q, got %q", "XY", cfg.Grid.RowLabels)
	}

	if cfg.Grid.ColLabels != testGridLabelsFromChars {
		t.Errorf("Expected grid.col_labels=%q, got %q", testGridLabelsFromChars, cfg.Grid.ColLabels)
	}
}

func TestIPCController_ConfigSetSubgridChars(t *testing.T) {
	controller := newTestController()

	setConfigField(t, controller, "grid.sublayer_keys", "")

	cfg := setConfigField(t, controller, "grid.characters", testGridCharsToSet)

	if cfg.Grid.SublayerKeys != testGridLabelsFromChars {
		t.Errorf(
			"Expected grid.sublayer_keys=%q, got %q",
			testGridLabelsFromChars, cfg.Grid.SublayerKeys,
		)
	}
}

func TestIPCController_ConfigSetOwnKeys(t *testing.T) {
	controller := newTestController()

	setConfigField(t, controller, "grid.sublayer_keys", "uiop")

	cfg := setConfigField(t, controller, "grid.characters", testGridCharsToSet)

	if cfg.Grid.SublayerKeys != "uiop" {
		t.Errorf("Expected grid.sublayer_keys=%q, got %q", "uiop", cfg.Grid.SublayerKeys)
	}
}

func TestIPCController_PausedRefuses(t *testing.T) {
	controller := newTestController()
	controller.AppState.SetEnabled(false)

	ctx := context.Background()

	for _, action := range []string{
		domain.ModeString(domain.ModeHints),
		domain.ModeString(domain.ModeScroll),
		domain.ModeString(domain.ModeCustom),
		domain.CommandQueryHints,
		ipcctrl.ActionCommand,
		domain.CommandRun,
		domain.CommandMacro,
	} {
		resp := controller.HandleCommand(
			ctx,
			ipc.Command{Action: action, Args: []string{"left_click"}},
		)

		if resp.Success || resp.Code != ipc.CodeNotRunning {
			t.Errorf("%s while paused = %+v, want a %s refusal", action, resp, ipc.CodeNotRunning)
		}
	}
}

func TestIPCController_PausedState(t *testing.T) {
	// The queries need the action service this controller wires.
	controller := newToggleTestController(state.NewAppState(), nil)
	controller.AppState.SetEnabled(false)

	ctx := context.Background()

	for _, action := range []string{
		domain.CommandPing,
		domain.CommandStatus,
		domain.CommandQueryDisplays,
		domain.CommandQueryCursor,
		domain.CommandQueryWindow,
		domain.CommandQueryApp,
		domain.CommandDescribe,
		domain.CommandToggleScrollInvert,
		domain.CommandStart,
	} {
		resp := controller.HandleCommand(ctx, ipc.Command{Action: action})

		if !resp.Success {
			t.Errorf("%s while paused = %+v, want success", action, resp)
		}
	}
}

func TestIPCController_StopPausesApp(t *testing.T) {
	appState := state.NewAppState()

	var applied []bool

	controller := ipcctrl.New(ipcctrl.Deps{
		AppState: appState,
		Config:   config.DefaultConfig(),
		SetEnabled: func(enabled bool) {
			appState.SetEnabled(enabled)
			applied = append(applied, enabled)
		},
		Logger: zap.NewNop(),
	})

	ctx := context.Background()

	if resp := controller.HandleCommand(
		ctx,
		ipc.Command{Action: domain.CommandStop},
	); !resp.Success {
		t.Fatalf("stop = %+v, want success", resp)
	}

	if resp := controller.HandleCommand(
		ctx,
		ipc.Command{Action: domain.CommandStart},
	); !resp.Success {
		t.Fatalf("start = %+v, want success", resp)
	}

	if len(applied) != 2 || applied[0] || !applied[1] {
		t.Fatalf("SetEnabled calls = %v, want [false true]", applied)
	}
}
