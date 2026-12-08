package app

import (
	"context"
	"sync"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/clipboard"
	eventtapadapter "github.com/y3owk1n/neru/internal/adapter/eventtap"
	ipcadapter "github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/adapter/keyfeed"
	"github.com/y3owk1n/neru/internal/adapter/mouse"
	"github.com/y3owk1n/neru/internal/adapter/platform"
	infrasystray "github.com/y3owk1n/neru/internal/adapter/systray"
	visionAdapter "github.com/y3owk1n/neru/internal/adapter/vision"
	"github.com/y3owk1n/neru/internal/app/components"
	"github.com/y3owk1n/neru/internal/app/components/systray"
	"github.com/y3owk1n/neru/internal/app/heldmotion"
	"github.com/y3owk1n/neru/internal/app/ipcctrl"
	"github.com/y3owk1n/neru/internal/app/keybinding"
	"github.com/y3owk1n/neru/internal/app/modes"
	"github.com/y3owk1n/neru/internal/app/services"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/event"
	domainHint "github.com/y3owk1n/neru/internal/domain/hint"
	"github.com/y3owk1n/neru/internal/domain/motion"
	"github.com/y3owk1n/neru/internal/domain/state"
	"github.com/y3owk1n/neru/internal/ports"
)

// initializeInfrastructure builds the core platform adapters.
func initializeInfrastructure(app *App) error {
	logger := app.logger

	if app.systemPort == nil {
		systemPort, err := platform.NewSystemPort()
		if err != nil {
			return err
		}

		app.systemPort = systemPort
	}

	// No native backend when an overlay port was injected.
	if app.overlayPort == nil {
		app.overlayManager = initializeOverlayManager(logger)
	}

	if app.appWatcher == nil {
		app.appWatcher = initializeAppWatcher(logger)
	}

	if app.hotkeyManager == nil {
		app.hotkeyManager = initializeHotkeyService(logger)
	}

	if app.keyFeed == nil {
		app.keyFeed = keyfeed.NewAdapter(logger)
	}

	if app.mouse == nil {
		app.mouse = mouse.NewAdapter(logger)
	}

	if app.clipboard == nil {
		app.clipboard = clipboard.NewAdapter(logger)
	}

	// Global, so style builders needn't thread the resolver through.
	if resolver := platform.NewFontResolver(); resolver != nil {
		ports.SetFontResolver(resolver)
	}

	// Same for the text measurer.
	if measurer := platform.NewTextMeasurer(); measurer != nil {
		ports.SetTextMeasurer(measurer)
	}

	return nil
}

// initializeServicesAndAdapters builds the services and their adapters.
func initializeServicesAndAdapters(app *App) error {
	cfg := app.config
	logger := app.logger

	cfgService := app.newConfigService(logger)
	configurePlatformRuntimeConfigProviders(cfgService, logger)

	// Kept on the App, since focus changes call PrimeApplication directly.
	accAdapter, overlayAdapter := initializeAdapters(
		app,
		cfg,
		cfgService,
		logger,
		app.overlayManager,
		app.systemPort,
	)
	app.accessibility = accAdapter
	app.overlayPort = overlayAdapter
	app.applyClickableRoles(cfg)
	connectUIChangeSource(app)

	// Built here since vim mode shares it with the hint service.
	if app.vision == nil {
		app.vision = visionAdapter.NewAdapter(
			logger,
			visionAdapter.WithLinesHelper(app.linesHelper),
		)
	}

	hintService, gridService, actionService, scrollService, indicators, err := initializeServices(
		cfg,
		accAdapter,
		app.mouse,
		overlayAdapter,
		app.systemPort,
		app.vision,
		logger,
	)
	if err != nil {
		return err
	}

	registerOppositeLabelDirectionGenerator(app, hintService, cfg)

	app.hintService = hintService
	app.gridService = gridService
	app.actionService = actionService
	app.scrollService = scrollService
	app.indicators = indicators
	app.configService = cfgService

	return nil
}

// registerOppositeLabelDirectionGenerator registers a generator for the
// opposite label direction, so `hints --label-direction <opposite>` doesn't
// silently fall back to the default.
func registerOppositeLabelDirectionGenerator(
	app *App,
	hintService *services.HintService,
	cfg *config.Config,
) {
	if hintService == nil {
		return
	}

	primaryDirection := domainHint.LabelDirectionFromString(
		cfg.Hints.LabelDirectionForApp(""),
	)

	oppositeDirection := primaryDirection.Opposite()

	if primaryDirection == oppositeDirection {
		return
	}

	oppositeGen, oppositeGenErr := newHintGenerator(cfg, oppositeDirection)
	if oppositeGenErr != nil {
		app.logger.Warn(
			"Failed to build opposite-direction hint generator",
			zap.String("direction", oppositeDirection.String()),
			zap.Error(oppositeGenErr),
		)

		return
	}

	hintService.UpdateGenerator(app.ctx, oppositeGen)
}

// newHintGenerator builds the hint label generator for direction.
func newHintGenerator(
	cfg *config.Config,
	direction domainHint.LabelDirection,
) (*domainHint.AlphabetGenerator, error) {
	generator, err := domainHint.NewAlphabetGenerator(cfg.Hints.HintCharacters, direction)
	if err != nil {
		return nil, err
	}

	generator.UpdateLabelAlternation(
		domainHint.LabelAlternationFromString(cfg.Hints.LabelAlternation),
	)

	return generator, nil
}

// initializeApplicationState creates the app state, cursor state and event
// bus.
func initializeApplicationState(app *App) {
	app.appState = state.NewAppState()
	app.cursorState = state.NewCursorState()
	app.events = event.NewBus(app.logger)
	app.appState.PublishTo(app.events)
}

// initializeUIComponents has the overlay build its render components, then
// builds the per-mode components. No app component holds a render object
// (#1213). Only a virtual pointer failure fails this phase. Others are logged
// and left nil. An injected port skips the overlay step.
func initializeUIComponents(app *App) error {
	if app.overlayManager != nil {
		_, err := app.overlayManager.BuildComponents(
			app.config,
			newThemeProvider(app.systemPort),
		)
		if err != nil {
			// Release any partly built native windows here. The unwind only
			// runs for phases that succeeded.
			app.overlayManager.Destroy()

			return err
		}
	}

	factory := NewComponentFactory(
		app.config,
		app.logger,
		app.overlayPort,
	)

	app.hintsComponent = factory.CreateHintsComponent()
	app.gridComponent = factory.CreateGridComponent()
	app.scrollComponent = factory.CreateScrollComponent()
	app.recursiveGridComponent = factory.CreateRecursiveGridComponent()
	app.bisectComponent = factory.CreateBisectComponent()

	return nil
}

// initializeSystrayComponent creates and configures the systray component.
func initializeSystrayComponent(app *App) {
	tray := app.systrayPort
	if tray == nil {
		tray = infrasystray.NewAdapter()
	}

	systrayComponent := systray.NewComponent(
		app,
		tray,
		app.systemPort,
		app.logger,
	)
	app.systrayComponent = systrayComponent
}

// configureRenderComponents configures the render components the same way a
// reload does, so the first draw takes the same path as later ones.
func configureRenderComponents(app *App) {
	if app.overlayPort != nil {
		app.overlayPort.RefreshStyles()
	}
}

// initializeModeHandler creates the held motion controller and the mode
// handler.
func initializeModeHandler(app *App) {
	cfg := app.config
	logger := app.logger

	deps := struct {
		config      *config.Config
		logger      *zap.Logger
		appState    *state.AppState
		cursorState *state.CursorState
		overlayPort ports.OverlayPort
		services    struct {
			hint       *services.HintService
			grid       *services.GridService
			action     *services.ActionService
			scroll     *services.ScrollService
			indicators indicatorServices
		}
		components struct {
			hints         *components.HintsComponent
			grid          *components.GridComponent
			scroll        *components.ScrollComponent
			recursivegrid *components.RecursiveGridComponent
			bisect        *components.BisectComponent
		}
		callbacks struct {
			refreshHotkeys        func()
			executeActionSequence func(source string, steps []string, env []string)
		}
	}{
		config:      cfg,
		logger:      logger,
		appState:    app.appState,
		cursorState: app.cursorState,
		overlayPort: app.overlayPort,
		services: struct {
			hint       *services.HintService
			grid       *services.GridService
			action     *services.ActionService
			scroll     *services.ScrollService
			indicators indicatorServices
		}{
			hint:       app.hintService,
			grid:       app.gridService,
			action:     app.actionService,
			scroll:     app.scrollService,
			indicators: app.indicators,
		},
		components: struct {
			hints         *components.HintsComponent
			grid          *components.GridComponent
			scroll        *components.ScrollComponent
			recursivegrid *components.RecursiveGridComponent
			bisect        *components.BisectComponent
		}{
			hints:         app.hintsComponent,
			grid:          app.gridComponent,
			scroll:        app.scrollComponent,
			recursivegrid: app.recursiveGridComponent,
			bisect:        app.bisectComponent,
		},
		callbacks: struct {
			refreshHotkeys        func()
			executeActionSequence func(source string, steps []string, env []string)
		}{
			refreshHotkeys:        func() { app.hotkeys.RefreshFor("") },
			executeActionSequence: app.runActionSequenceWithEnv,
		},
	}

	app.motion = heldmotion.New(
		app.ctx,
		app.systemPort,
		func() motion.Ramp { return app.configSnapshot().HeldRepeat.Ramp() },
		deps.logger,
	)

	app.modes = modes.NewHandler(modes.HandlerDeps{
		Ctx:                    app.ctx,
		Config:                 deps.config,
		Logger:                 deps.logger,
		AppState:               deps.appState,
		CursorState:            deps.cursorState,
		OverlayPort:            deps.overlayPort,
		HintService:            deps.services.hint,
		GridService:            deps.services.grid,
		ActionService:          deps.services.action,
		ScrollService:          deps.services.scroll,
		ModeIndicatorService:   deps.services.indicators.mode,
		StickyIndicatorService: deps.services.indicators.sticky,
		VirtualPointerService:  deps.services.indicators.virtualPointer,
		HintsComponent:         deps.components.hints,
		GridComponent:          deps.components.grid,
		ScrollComponent:        deps.components.scroll,
		RecursiveGridComponent: deps.components.recursivegrid,
		BisectComponent:        deps.components.bisect,
		RefreshHotkeys:         deps.callbacks.refreshHotkeys,
		ExecuteActionSequence:  deps.callbacks.executeActionSequence,
		Shutdown:               app.Quit,
		System:                 app.systemPort,
		Clipboard:              app.clipboard,
		Vision:                 app.vision,
		KeyFeed:                app.keyFeed,
		Motion:                 app.motion.Group("modes"),
		Events:                 app.events,
		UIWatcher:              app.appWatcher,
	})
}

// initializeIPCController creates the IPC controller, the sequence executor
// and the hotkey binder. The event tap and IPC server come later through
// SetInfrastructure (phase 8).
func initializeIPCController(app *App) {
	app.ipcController = ipcctrl.New(ipcctrl.Deps{
		HintService:   app.hintService,
		GridService:   app.gridService,
		ActionService: app.actionService,
		ScrollService: app.scrollService,
		ConfigService: app.configService,
		AppState:      app.appState,
		Config:        app.config,
		Modes:         app.modes,
		System:        app.systemPort,
		Overlay:       app.overlayPort,
		// EventTap and IPCServer come in phase 8.
		KeyFeed:         app.keyFeed,
		Clipboard:       app.clipboard,
		Hotkeys:         app.hotkeyManager,
		ReloadConfig:    app.ReloadConfig,
		ExecuteSequence: app.executeActionSequenceWithPolicy,
		ExecuteMacro:    app.executeMacro,
		SetEnabled:      app.SetEnabled,
		Events:          app.events,
		Logger:          app.logger,
	})

	// Now that the controller exists. Before this, sequences() builds one per
	// call.
	app.sequenceExecutor = app.newSequenceExecutor()

	// The binder needs the executor.
	app.hotkeys = keybinding.New(hotkeyBinderDeps(app))

	// SetConfigField needs the fully built app, so New can't take it.
	app.ipcController.SetConfigFieldCallback(app.SetConfigField)
}

// setupScreenShareStateSubscription keeps the overlay in sync with the
// screen share state.
func setupScreenShareStateSubscription(app *App) {
	// The callback below fires right away with the current state.
	if app.config != nil && app.config.General.HideOverlayInScreenShare &&
		config.HidesFromScreenShareHere() {
		app.appState.SetHiddenForScreenShare(true)
	}

	// Callbacks run on separate goroutines and can arrive out of order. Each
	// reads the current state under applyMu, so the last one wins.
	var applyMu sync.Mutex

	app.screenShareSubscriptionID = app.appState.OnScreenShareStateChanged(func(bool) {
		if app.overlayPort == nil {
			return
		}

		applyMu.Lock()
		defer applyMu.Unlock()

		app.overlayPort.SetHiddenInScreenShare(app.appState.IsHiddenForScreenShare())
	})
}

// cleanupScreenShareStateSubscription drops the screen share subscription.
func cleanupScreenShareStateSubscription(app *App) {
	if app.screenShareSubscriptionID != 0 {
		app.appState.OffScreenShareStateChanged(app.screenShareSubscriptionID)
		app.screenShareSubscriptionID = 0
	}
}

// hotkeyBinderDeps returns the hotkey binder's dependencies. This runs
// before the event tap exists, so dependencies must read fields late. A
// method value on a nil field panics at startup
// (TestHotkeyBinderDeps_EarlyPublish).
func hotkeyBinderDeps(app *App) keybinding.Deps {
	return keybinding.Deps{
		Manager:     app.hotkeyManager,
		Modes:       app.modes,
		State:       app.appState,
		FocusedApp:  app.actionService,
		Config:      app.configSnapshot,
		RunSequence: app.runActionSequence,
		// Tell the taps what registration actually took. Late bound, since
		// phase 8 sets the tap.
		PublishRegisteredHotkeys: func(keys []string) {
			if app.eventTap != nil {
				app.eventTap.SetHotkeys(keys)
			}
		},
		Context: func() context.Context { return app.ctx },
		Motion:  app.motion.Group("hotkeys"),
		Logger:  app.logger,
	}
}

// initializeEventTapAndIPC builds the event tap and the IPC server.
func initializeEventTapAndIPC(app *App) error {
	cfg := app.config
	logger := app.logger

	if app.eventTap == nil {
		tap := eventtapadapter.NewEventTap(app.HandleKeyPress, logger)
		if tap != nil {
			app.eventTap = eventtapadapter.NewAdapter(tap, logger)

			// Backends that press real modifier keys for an action must tell
			// the tap, or it reads them as the user's. Per platform, and only
			// the concrete tap is in reach here.
			registerSyntheticModifierSink(tap, logger)
			registerKeyboardYielder(tap, logger)
		}
	}

	if app.eventTap == nil {
		logger.Warn("Event tap creation failed, key capture is unavailable")
	}

	if app.eventTap != nil {
		app.configureEventTapHotkeys(cfg, logger)
	}

	app.registerLayoutChangeHandler()

	if app.ipcServer == nil {
		server, err := ipcadapter.NewServer(app.ipcController.HandleCommand, logger)
		if err != nil {
			return derrors.Wrap(
				err,
				derrors.CodeIPCFailed,
				"failed to create IPC server",
			)
		}

		for action, stream := range app.ipcController.Streams {
			server.HandleStream(action, stream)
		}

		app.ipcServer = ipcadapter.NewAdapter(server, logger)
	}

	// For the health handler.
	if app.ipcController != nil {
		app.ipcController.SetInfrastructure(app.eventTap, app.ipcServer)
	}

	// The mode handler predates the tap, so it gets it here.
	if app.modes != nil {
		app.modes.SetEventTap(app.eventTap)
	}

	return nil
}

// initializeShutdownChannel creates the stop channel for programmatic shutdown.
func initializeShutdownChannel(app *App) {
	app.stopChan = make(chan struct{})
}

// cleanupInfrastructure undoes initializeInfrastructure.
func cleanupInfrastructure(app *App) {
	app.unregisterLayoutChangeHandler()

	// Nil if startup failed before phase 7.
	if app.hotkeys != nil {
		app.hotkeys.Unregister()
	}

	app.hotkeyManager = nil

	if app.appWatcher != nil {
		app.appWatcher.Stop()
		app.appWatcher = nil
	}

	// Cleanup handles overlayManager.
}

// cleanupServicesAndAdapters undoes initializeServicesAndAdapters.
func cleanupServicesAndAdapters(app *App) {
	// A partial startup only drops the references.
	app.hintService = nil
	app.gridService = nil
	app.actionService = nil
	app.scrollService = nil
	app.indicators = indicatorServices{}
	app.configService = nil
}

// cleanupUIComponents undoes initializeUIComponents.
func cleanupUIComponents(app *App) {
	// The overlay frees them. A partial startup only drops the references.
	app.hintsComponent = nil
	app.gridComponent = nil
	app.scrollComponent = nil
	app.recursiveGridComponent = nil
	app.bisectComponent = nil
}

// cleanupEventTapAndIPC undoes initializeEventTapAndIPC.
func cleanupEventTapAndIPC(app *App) {
	if app.ipcServer != nil {
		// Fresh context, since app.ctx may be canceled.
		stopCtx, stopCancel := context.WithTimeout(context.Background(), StopTimeout)

		stopErr := app.ipcServer.Stop(stopCtx)

		stopCancel()

		if stopErr != nil {
			app.logger.Error("Failed to stop IPC server during cleanup", zap.Error(stopErr))
		}

		app.ipcServer = nil
	}

	if app.eventTap != nil {
		app.eventTap.Destroy()
		app.eventTap = nil

		// The injection backend holds the tap in a package slot that outlives
		// the App.
		registerSyntheticModifierSink(nil, app.logger)
		registerKeyboardYielder(nil, app.logger)
	}

	app.ipcController = nil
}
