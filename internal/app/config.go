package app

import (
	"context"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/platform"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/config/loader"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/event"
	domainHint "github.com/y3owk1n/neru/internal/domain/hint"
)

// newConfigService builds the config service from both the running config and
// the written one it was derived from. Without the written one, later derives
// can't re-infer. The X11 inert words match main.go, so reload warns like
// launch.
func (a *App) newConfigService(logger *zap.Logger) *loader.Service {
	svc := loader.NewService(a.config, a.ConfigPath, logger, a.systemPort).
		WithWritten(a.writtenConfig)

	if platform.CurrentProfile().DisplayServer == platform.DisplayServerX11 {
		svc = svc.WithBackendInert(config.X11InertWords)
	}

	return svc
}

// SetConfigField applies one config field change in memory and reconfigures
// the app like a reload. The change goes on the written config and derived
// values are recomputed, so `neru config set grid.characters` relabels the
// grid at once. The service holds the truth for prior --no-reload changes.
func (a *App) SetConfigField(ctx context.Context, key, value string) error {
	a.prepareForConfigUpdate()

	a.configApplyMu.Lock()
	defer a.configApplyMu.Unlock()

	newCfg, newWritten, err := loader.ApplyFieldChange(a.configService.Written(), key, value)
	if err != nil {
		a.restoreHotkeysAfterFailedReload()

		return err
	}

	valErr := newCfg.Validate()
	if valErr != nil {
		a.restoreHotkeysAfterFailedReload()

		return derrors.Wrap(valErr, derrors.CodeInvalidConfig, "config-set validation")
	}

	updateErr := a.configService.Update(newCfg, newWritten)
	if updateErr != nil {
		a.restoreHotkeysAfterFailedReload()

		return updateErr
	}

	loadResult := &config.LoadResult{
		Config:     newCfg,
		Written:    newWritten,
		ConfigPath: a.ConfigPath,
	}

	a.applyClickableRoles(loadResult.Config)
	a.reconfigureAfterUpdate(loadResult)

	// Persist to the override file so it survives restarts.
	persistErr := a.configService.SaveOverrideField(key, value)
	if persistErr != nil {
		return derrors.Wrap(persistErr, derrors.CodeConfigIOFailed,
			"config set at runtime but failed to persist (the change will not survive a restart)")
	}

	// Log the key only. The value is user config content.
	a.logger.Info("Config field updated at runtime",
		zap.String("key", key),
		zap.Int("value_length", len(value)),
	)

	return nil
}

// ReloadConfig reloads the config from configPath. On validation failure it
// shows an alert and keeps the current config. App state is preserved.
func (a *App) ReloadConfig(ctx context.Context, configPath string) error {
	a.prepareForConfigUpdate()

	a.configApplyMu.Lock()
	defer a.configApplyMu.Unlock()

	loadResult, err := a.configService.ReloadWithAppContext(
		ctx,
		configPath,
		a.logger,
	)
	if err != nil {
		a.restoreHotkeysAfterFailedReload()
		a.events.Publish(event.Event{Name: event.ConfigReload, OK: false})

		return err
	}

	a.applyClickableRoles(loadResult.Config)
	a.reconfigureAfterUpdate(loadResult)

	a.events.Publish(event.Event{Name: event.ConfigReload, OK: true})

	return nil
}

// prepareForConfigUpdate exits the mode and unregisters hotkeys.
func (a *App) prepareForConfigUpdate() {
	if a.appState.CurrentMode() != ModeIdle {
		a.ExitMode()
	}

	a.hotkeys.Unregister()
}

// applyClickableRoles pushes cfg's clickable roles to the accessibility
// adapter when hints are enabled.
func (a *App) applyClickableRoles(cfg *config.Config) {
	if cfg.Hints.Enabled && a.accessibility != nil {
		roles := cfg.Hints.ResolvedClickableRoles()

		a.logger.Debug("Applying clickable roles",
			zap.Int("configured", len(cfg.Hints.ClickableRoles)),
			zap.Int("resolved", len(roles)))
		a.accessibility.UpdateClickableRoles(roles)
	}
}

// reconfigureAfterUpdate reconfigures components and services after a config
// update.
func (a *App) reconfigureAfterUpdate(loadResult *config.LoadResult) {
	a.updateConfigSnapshot(loadResult)
	a.reconfigureRuntimeFromConfig(loadResult.Config)

	// An activation refresh since prepareForConfigUpdate may have registered
	// the old config for the same bundle, and a plain refresh would skip it.
	a.hotkeys.ForceRefresh()

	// After hotkeys, as in Run, since what it arms can run an action
	// sequence.
	a.applyMissionControlDetection(loadResult.Config)

	a.prepareVimRead(loadResult.Config)

	if a.systrayComponent != nil {
		a.systrayComponent.ConfigChanged()
	}
}

// prepareVimRead starts accurate read preparation when cfg can open vim mode,
// so the macOS compile after an install or update happens at launch.
// Otherwise the first `neru vim` or copy_text starts it, and copy_text reads
// fast until it's done.
func (a *App) prepareVimRead(cfg *config.Config) {
	if a.vision == nil || !cfg.Vim.Enabled || !cfg.BindsMode(config.ModeNameVim) {
		return
	}

	a.vision.PrepareAccurateRead()
}

// applyMissionControlDetection arms or disarms Mission Control detection in
// the app watcher and the accessibility adapter.
func (a *App) applyMissionControlDetection(cfg *config.Config) {
	a.appWatcher.SetMCDetection(cfg.Hints.DetectMissionControl)

	if a.accessibility != nil {
		a.accessibility.UpdateMissionControlDetection(cfg.Hints.DetectMissionControl)
	}
}

func (a *App) restoreHotkeysAfterFailedReload() {
	a.hotkeys.Restore()
}

func (a *App) updateConfigSnapshot(loadResult *config.LoadResult) {
	// Before the swap, so the new keys never read with the old Primary.
	config.UsePrimaryModifier(loadResult.Config.General.PrimaryModifier)

	a.configMu.Lock()
	a.config = loadResult.Config
	a.ConfigPath = loadResult.ConfigPath
	a.configMu.Unlock()
}

func (a *App) reconfigureRuntimeFromConfig(cfg *config.Config) {
	a.configureEventTapHotkeys(cfg, a.logger)

	// One call updates every overlay.
	if a.overlayPort != nil {
		a.overlayPort.ApplyConfig(cfg)
	}

	a.updateServiceConfigs(cfg)
	a.updateControllerConfigs(cfg)
	a.syncScreenShareConfig(cfg)
	a.syncScrollInvertConfig(cfg)
}

func (a *App) updateServiceConfigs(cfg *config.Config) {
	if a.hintService != nil {
		a.hintService.UpdateConfig(cfg.Hints)

		newGen, genErr := newHintGenerator(
			cfg,
			domainHint.LabelDirectionFromString(cfg.Hints.LabelDirectionForApp("")),
		)
		if genErr != nil {
			a.logger.Warn("Failed to create hint generator during reload, keeping the previous one",
				zap.Error(genErr))
		} else {
			a.hintService.UpdateGenerator(a.ctx, newGen)
		}

		// Re-register the opposite direction generator for per-activation
		// overrides.
		registerOppositeLabelDirectionGenerator(a, a.hintService, cfg)
	}

	if a.scrollService != nil {
		a.scrollService.UpdateConfig(cfg.Scroll)
	}

	if a.actionService != nil {
		a.actionService.UpdateConfig(cfg.MouseAction)
	}
}

func (a *App) updateControllerConfigs(cfg *config.Config) {
	if a.modes != nil {
		a.modes.UpdateConfig(cfg)
	}

	if a.ipcController != nil {
		a.ipcController.UpdateConfig(cfg)
	}
}

func (a *App) syncScreenShareConfig(cfg *config.Config) {
	hidden := cfg.General.HideOverlayInScreenShare && config.HidesFromScreenShareHere()
	if a.appState.IsHiddenForScreenShare() != hidden {
		a.appState.SetHiddenForScreenShare(hidden)
	}
}

func (a *App) syncScrollInvertConfig(cfg *config.Config) {
	if a.appState.IsScrollInverted() != cfg.Scroll.InvertScroll {
		a.appState.SetScrollInverted(cfg.Scroll.InvertScroll)
		a.syncScrollInvertToService(cfg.Scroll.InvertScroll)
	}
}

// syncInitialConfigToAppState copies config values to AppState at startup,
// before any runtime toggle.
func syncInitialConfigToAppState(app *App) {
	cfg := app.configSnapshot()

	hidden := cfg.General.HideOverlayInScreenShare && config.HidesFromScreenShareHere()
	if app.appState.IsHiddenForScreenShare() != hidden {
		app.appState.SetHiddenForScreenShare(hidden)
	}

	if app.appState.IsScrollInverted() != cfg.Scroll.InvertScroll {
		app.appState.SetScrollInverted(cfg.Scroll.InvertScroll)
	}
}
