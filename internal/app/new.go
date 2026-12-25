package app

import (
	"context"
	"slices"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/config"
)

// New creates an App from opts. Unset fields get defaults.
func New(opts ...Option) (*App, error) {
	ctx, cancel := context.WithCancel(context.Background())
	app := &App{ctx: ctx, cancel: cancel}

	for _, opt := range opts {
		err := opt(app)
		if err != nil {
			return nil, err
		}
	}

	if app.config == nil {
		app.config = config.DefaultConfig()
	}

	// Before any hotkey binds or keymap builds, since key comparisons read it.
	config.UsePrimaryModifier(app.config.General.PrimaryModifier)

	if app.logger == nil {
		logger, err := initializeLogger(app.config)
		if err != nil {
			return nil, err
		}

		app.logger = logger
	}

	// Same logger name and message as the config service's reload warnings.
	for _, warning := range app.configWarnings {
		app.logger.Named("config").Warn("Configuration warning", zap.String("warning", warning))
	}

	return initializeApp(app)
}

// initializeApp runs the startup phases in order and unwinds the completed
// ones if a phase fails.
func initializeApp(app *App) (*App, error) {
	var initializedPhases []func() // Cleanup functions for successful phases

	var (
		initializationFailed bool
		failurePhase         string
		failureErr           error
	)

	defer func() {
		if initializationFailed {
			app.logger.Error("Initialization failed, cleaning up partially allocated resources",
				zap.String("phase", failurePhase),
				zap.Error(failureErr))
			// Reverse order.
			for _, v := range slices.Backward(initializedPhases) {
				v()
			}
		}
	}()

	// Phase 1: Initialize core infrastructure
	err := initializeInfrastructure(app)
	if err != nil {
		initializationFailed = true
		failurePhase = "infrastructure"
		failureErr = err

		return nil, err
	}

	initializedPhases = append(initializedPhases, func() {
		cleanupInfrastructure(app)
	})

	// Phase 2: Initialize services and adapters
	err = initializeServicesAndAdapters(app)
	if err != nil {
		initializationFailed = true
		failurePhase = "services"
		failureErr = err

		return nil, err
	}

	initializedPhases = append(initializedPhases, func() {
		cleanupServicesAndAdapters(app)
	})

	// Phase 3: Initialize application state
	initializeApplicationState(app)
	// No cleanup, in-memory only.

	syncInitialConfigToAppState(app)

	// Phase 4: Initialize UI components
	err = initializeUIComponents(app)
	if err != nil {
		initializationFailed = true
		failurePhase = "ui_components"
		failureErr = err

		return nil, err
	}

	initializedPhases = append(initializedPhases, func() {
		cleanupUIComponents(app)
	})

	// Phase 4.5: Initialize systray component
	if app.config.Systray.Enabled {
		initializeSystrayComponent(app)
	}

	initializedPhases = append(initializedPhases, func() {
		if app.systrayComponent != nil {
			app.systrayComponent.Close()
		}

		app.systrayComponent = nil
	})

	// Phase 5: Configure the render components the overlay built
	configureRenderComponents(app)
	// Cleaned up with the UI components.

	// Phase 6: Initialize mode handler
	initializeModeHandler(app)
	// Cleans up after itself.

	// Phase 7: Initialize IPC controller
	initializeIPCController(app)
	// No cleanup beyond the services'.

	// Keep the overlay in sync with screen share state.
	setupScreenShareStateSubscription(app)

	initializedPhases = append(initializedPhases, func() {
		cleanupScreenShareStateSubscription(app)
	})

	// Phase 8: Initialize event tap and IPC server
	err = initializeEventTapAndIPC(app)
	if err != nil {
		initializationFailed = true
		failurePhase = "eventtap_ipc"
		failureErr = err

		return nil, err
	}

	initializedPhases = append(initializedPhases, func() {
		cleanupEventTapAndIPC(app)
	})

	// Phase 9: Initialize shutdown channel
	initializeShutdownChannel(app)
	// No cleanup.

	return app, nil
}
