package app

import (
	"runtime"
	"strings"

	"go.uber.org/zap"

	accessibilityAdapter "github.com/y3owk1n/neru/v2/internal/adapter/accessibility"
	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/v2/internal/adapter/appwatcher"
	"github.com/y3owk1n/neru/v2/internal/adapter/hotkeys"
	"github.com/y3owk1n/neru/v2/internal/adapter/logger"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay"
	visionAdapter "github.com/y3owk1n/neru/v2/internal/adapter/vision"
	"github.com/y3owk1n/neru/v2/internal/app/keybinding"
	"github.com/y3owk1n/neru/v2/internal/app/services"
	"github.com/y3owk1n/neru/v2/internal/app/services/modeindicator"
	"github.com/y3owk1n/neru/v2/internal/app/services/stickyindicator"
	"github.com/y3owk1n/neru/v2/internal/app/services/virtualpointer"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	domainHint "github.com/y3owk1n/neru/v2/internal/domain/hint"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// initializeLogger builds the app logger from cfg.
func initializeLogger(cfg *config.Config) (*zap.Logger, error) {
	initConfigErr := logger.Init(
		cfg.Logging.LogLevel,
		cfg.Logging.LogFile,
		cfg.Logging.DisableFileLogging,
		cfg.Logging.MaxFileSize,
		cfg.Logging.MaxBackups,
		cfg.Logging.MaxAge,
		nil,
	)
	if initConfigErr != nil {
		return nil, derrors.Wrap(initConfigErr, derrors.CodeInternal, "failed to initialize logger")
	}

	logger := logger.Get().Named("app")
	initializePlatformLogger(logger)

	return logger, nil
}

// OverlayManager is the overlay backend behind the port. Only the
// composition root names it. Everything else uses ports.OverlayPort.
type OverlayManager = overlay.ManagerInterface

// initializeOverlayManager creates the overlay manager.
func initializeOverlayManager(logger *zap.Logger) OverlayManager {
	return overlay.Init(logger.Named("overlay"))
}

// initializeHotkeyService creates the hotkey service.
func initializeHotkeyService(logger *zap.Logger) HotkeyService {
	return hotkeys.NewManager(logger)
}

// initializeAppWatcher creates the app watcher.
func initializeAppWatcher(logger *zap.Logger) Watcher {
	return appwatcher.NewWatcher(logger)
}

// initializeAdapters creates the accessibility and overlay adapters, unless
// they were injected.
func initializeAdapters(
	app *App,
	cfg *config.Config,
	cfgService *loader.Service,
	logger *zap.Logger,
	overlayManager OverlayManager,
	systemPort ports.SystemPort,
) (ports.AccessibilityPort, ports.OverlayPort) {
	accAdapter := app.accessibility
	if accAdapter == nil {
		axClient := accessibilityAdapter.NewPlatformAXClient(
			logger,
			accessibilitySettings(cfgService),
		)

		// So Cleanup can release it.
		app.axClient = axClient

		accAdapter = accessibilityAdapter.NewAdapter(
			logger,
			axClient,
			cfg.Hints.DetectMissionControl,
		)
	}

	overlayPort := app.overlayPort
	if overlayPort == nil {
		// The adapter holds the style resolver. Reloads and theme changes go
		// through the port alone.
		overlayPort = overlay.NewAdapter(
			overlayManager,
			overlay.NewStyleResolver(
				overlayManager,
				cfg,
				newThemeProvider(systemPort),
				logger,
			),
			logger,
		)
	}

	return accAdapter, overlayPort
}

// indicatorServices holds the mode, sticky modifier and virtual pointer
// indicator services. Each service shows and hides its own indicator.
type indicatorServices struct {
	mode           *modeindicator.Service
	sticky         *stickyindicator.Service
	virtualPointer *virtualpointer.Service
}

// newIndicatorServices builds the service for each indicator.
func newIndicatorServices(
	overlayAdapter ports.OverlayPort,
	systemPort ports.SystemPort,
) indicatorServices {
	return indicatorServices{
		mode:           modeindicator.NewService(systemPort, overlayAdapter),
		sticky:         stickyindicator.NewService(systemPort, overlayAdapter),
		virtualPointer: virtualpointer.NewService(systemPort, overlayAdapter),
	}
}

// initializeServices creates the domain services.
func initializeServices(
	cfg *config.Config,
	accAdapter ports.AccessibilityPort,
	mousePort ports.MousePort,
	overlayAdapter ports.OverlayPort,
	systemPort ports.SystemPort,
	visionPort ports.VisionPort,
	logger *zap.Logger,
) (*services.HintService, *services.GridService, *services.ActionService, *services.ScrollService, indicatorServices, error) {
	hintGen, hintGenErr := newHintGenerator(
		cfg,
		domainHint.LabelDirectionFromString(cfg.Hints.LabelDirectionForApp("")),
	)
	if hintGenErr != nil {
		return nil, nil, nil, nil, indicatorServices{}, derrors.Wrap(
			hintGenErr,
			derrors.CodeHintGenerationFailed,
			"failed to create hint generator",
		)
	}

	// For the vision hint strategies.
	if visionPort == nil {
		visionPort = visionAdapter.NewAdapter(logger)
	}

	hintService := services.NewHintService(
		accAdapter,
		overlayAdapter,
		systemPort,
		hintGen,
		cfg.Hints,
		logger,
		visionPort,
	)

	// The grid service only reports overlay health for grid mode.
	gridService := services.NewGridService(overlayAdapter)

	actionService := services.NewActionService(
		accAdapter,
		mousePort,
		overlayAdapter,
		systemPort,
		logger,
	)
	actionService.UpdateConfig(cfg.MouseAction)

	scrollService := services.NewScrollService(
		accAdapter,
		mousePort,
		systemPort,
		cfg.Scroll,
		logger,
	)

	indicators := newIndicatorServices(overlayAdapter, systemPort)

	return hintService, gridService, actionService, scrollService, indicators, nil
}

// processHotkeyBindings returns the canonical keys of the active hotkey
// bindings.
func processHotkeyBindings(cfg *config.Config, logger *zap.Logger) []string {
	keys := make([]string, 0, len(cfg.Hotkeys.Bindings))
	for key, actions := range cfg.Hotkeys.Bindings {
		if strings.TrimSpace(key) == "" || len(actions) == 0 {
			logger.Debug(
				"Skipping empty hotkey binding",
				zap.String("key", key),
				zap.Int("action_count", len(actions)),
			)

			continue
		}

		if keybinding.ActionsReferenceDisabledMode(actions, cfg) {
			continue
		}

		// Turns "Primary" into the platform modifier ("Cmd" on macOS).
		canonicalKey := keyvocab.CanonicalHotkeyForPlatform(key)
		keys = append(keys, canonicalKey)
	}

	return keys
}

// configureEventTapHotkeys sets the event tap's layout and hotkeys from cfg.
func (a *App) configureEventTapHotkeys(cfg *config.Config, logger *zap.Logger) {
	layoutID := strings.TrimSpace(cfg.General.KBLayoutToUse.ForOS(runtime.GOOS))

	layoutResolved := a.eventTap.SetKeyboardLayout(layoutID)
	if layoutID != "" && !layoutResolved {
		logger.Warn("Configured keyboard layout was not found, using automatic fallback",
			zap.String("layout_id", layoutID))
	}

	keys := processHotkeyBindings(cfg, logger)

	if len(keys) == 0 {
		logger.Info("No hotkeys configured, modes can be triggered through CLI commands")
	}

	a.eventTap.SetHotkeys(keys)

	err := a.eventTap.Disable(a.ctx)
	if err != nil {
		logger.Warn("Failed to disable event tap after setting hotkeys", zap.Error(err))
	}
}

// accessibilitySettings gives the accessibility backends the live config on
// each read, or an untyped nil before one loads. A new pointer per reload
// clears the darwin visible-check cache.
func accessibilitySettings(cfgService *loader.Service) ax.SettingsSource {
	return func() ax.Settings {
		cfg := cfgService.Get()
		if cfg == nil {
			return nil
		}

		return cfg
	}
}
