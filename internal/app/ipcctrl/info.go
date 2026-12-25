package ipcctrl

import (
	"context"
	"os"
	"path/filepath"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
)

// healthNotInitialized is the status for components that weren't initialized.
const healthNotInitialized = "not initialized"

// detailSuffix marks prose keys in capabilitiesMap (such as
// "dark_mode_detection_detail") for the `neru doctor` header. The health row
// loop skips them.
const detailSuffix = "_detail"

// minConfigSetArgs is the config-set argument count (key and value).
const minConfigSetArgs = 2

// ResolveConfigPath determines the configuration file path for status reporting.
func (c *Controller) ResolveConfigPath() string {
	configPath := c.ConfigService.GetConfigPath()

	if configPath == "" {
		return "using default config"
	}

	_, err := os.Stat(configPath)
	if os.IsNotExist(err) {
		return "using default config"
	}

	absPath, err := filepath.Abs(configPath)
	if err == nil {
		return absPath
	}

	return configPath
}

// UpdateConfig updates the stored config.
func (c *Controller) UpdateConfig(cfg *config.Config) {
	c.configMu.Lock()
	defer c.configMu.Unlock()

	c.config = cfg
}

// configSnapshot returns the current config pointer under a read lock.
func (c *Controller) configSnapshot() *config.Config {
	c.configMu.RLock()
	defer c.configMu.RUnlock()

	return c.config
}

func (c *Controller) handleStatus(_ context.Context, _ ipc.Command) ipc.Response {
	status, ok := c.statusData()
	if !ok {
		c.Logger.Debug("Config is nil in handleStatus")

		return c.configNotAvailableResponse()
	}

	return ipc.Response{
		Success: true,
		Message: "status retrieved successfully",
		Data:    status,
		Code:    ipc.CodeOK,
	}
}

// statusData is what `neru status --json` prints and what the watch stream
// opens with. False while no config is loaded.
func (c *Controller) statusData() (ipc.StatusData, bool) {
	cfg := c.configSnapshot()
	if cfg == nil {
		return ipc.StatusData{}, false
	}

	return ipc.StatusData{
		Enabled:              c.AppState.IsEnabled(),
		Mode:                 c.AppState.ModeName(),
		Config:               c.ResolveConfigPath(),
		HintsEnabled:         cfg.Hints.Enabled,
		GridEnabled:          cfg.Grid.Enabled,
		RecursiveGridEnabled: cfg.RecursiveGrid.Enabled,
		BisectEnabled:        cfg.Bisect.Enabled,
		Capabilities:         capabilitiesMap(c.systemCapabilities()),
		Profile:              profileMap(platform.CurrentProfile()),

		// Runtime toggles, named as their toggle-* commands name them.
		ScrollInverted:        c.AppState.IsScrollInverted(),
		HiddenForScreenShare:  c.AppState.IsHiddenForScreenShare(),
		CursorFollowSelection: c.cursorFollowSelection(),
		SavedCursorSlots:      c.savedCursorSlots(),
		StickyModifiers:       c.stickyModifiers(),
	}, true
}

// stickyModifiers reports the sticky modifiers held, as the sticky_modifiers
// event names them.
func (c *Controller) stickyModifiers() string {
	if c.Modes == nil {
		return ""
	}

	return c.Modes.StickyModifiers().Canonical()
}

// cursorFollowSelection reports the active mode's cursor follow selection
// setting, or nil when no mode has one. Nil means no mode, false means off.
func (c *Controller) cursorFollowSelection() *bool {
	if c.Modes == nil {
		return nil
	}

	enabled, ok := c.Modes.CursorFollowSelection()
	if !ok {
		return nil
	}

	return &enabled
}

// savedCursorSlots reports the occupied cursor slots by name. Points use
// lowercase x and y to match the snake_case payload.
func (c *Controller) savedCursorSlots() map[string]ipc.CursorSlotData {
	slots := map[string]ipc.CursorSlotData{}

	if c.cursorSlots == nil {
		return slots
	}

	for name, pos := range c.cursorSlots.Snapshot() {
		slots[name] = ipc.CursorSlotData{X: pos.X, Y: pos.Y}
	}

	return slots
}

func (c *Controller) handleConfig(ctx context.Context, cmd ipc.Command) ipc.Response {
	// Subcommands such as "config set ..." come from hotkey bindings.
	if len(cmd.Args) > 0 {
		switch cmd.Args[0] {
		case "set":
			return c.handleConfigSet(ctx, ipc.Command{
				Action: domain.CommandConfigSet,
				Args:   cmd.Args[1:],
			})
		case "reset":
			return c.handleConfigReset(ctx, ipc.Command{
				Action: "config-reset",
				Args:   cmd.Args[1:],
			})
		case "reload":
			return c.handleReloadConfig(ctx, ipc.Command{})
		default:
			return refuseAction("unknown config subcommand: " + cmd.Args[0])
		}
	}

	// Default: dump the full config, as config.toml writes it.
	cfg := c.configSnapshot()
	if cfg == nil {
		c.Logger.Debug("Config is nil in handleConfig")

		return c.configNotAvailableResponse()
	}

	return ipc.Response{
		Success: true,
		Data:    config.Document(cfg),
		Code:    ipc.CodeOK,
	}
}

func (c *Controller) handleReloadConfig(ctx context.Context, _ ipc.Command) ipc.Response {
	if c.ReloadConfig == nil {
		c.Logger.Debug("Reload config callback is not set")

		return failAction("reload config not available")
	}

	configPath := c.ConfigService.GetConfigPath()

	err := c.ReloadConfig(ctx, configPath)
	if err != nil {
		// The error can quote config values, so only the client gets it.
		c.Logger.Warn("Failed to reload config, keeping the previous one")

		return failAction("failed to reload config: " + err.Error())
	}

	return succeed("config reloaded successfully")
}
