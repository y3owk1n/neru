package ipcctrl

import (
	"context"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/app/modes"
	"github.com/y3owk1n/neru/internal/app/services"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/config/loader"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/event"
	"github.com/y3owk1n/neru/internal/domain/state"
	"github.com/y3owk1n/neru/internal/ports"
)

// Controller handles IPC command routing and execution.
type Controller struct {
	// Services
	HintService   *services.HintService
	GridService   *services.GridService
	ActionService *services.ActionService
	ScrollService *services.ScrollService
	ConfigService *loader.Service

	// State
	AppState *state.AppState

	// Infrastructure
	Logger    *zap.Logger
	System    ports.SystemPort
	Overlay   ports.OverlayPort
	EventTap  ports.EventTapPort
	IPCServer ports.IPCPort
	KeyFeed   ports.KeyFeedPort
	Clipboard ports.ClipboardPort
	Hotkeys   ports.HotkeyPort

	// Mode management
	Modes *modes.Handler

	// ReloadConfig does a full app level config reload.
	ReloadConfig func(ctx context.Context, configPath string) error

	// SetConfigField changes a config field at runtime and reconfigures the app.
	// If nil, only the in-memory config changes.
	SetConfigField func(ctx context.Context, key, value string) error

	// ExecuteSequence runs an action sequence. If nil, "run" reports it
	// unavailable.
	ExecuteSequence sequenceRunner

	// SetEnabled pauses or resumes the application. See Deps.SetEnabled.
	SetEnabled func(enabled bool)

	// ExecuteMacro runs a named macro. If nil, "macro" reports it unavailable.
	ExecuteMacro macroRunner

	// Events is what `neru watch` streams. Nil refuses the stream.
	Events *event.Bus

	infoHandler *InfoHandler

	Handlers map[string]func(context.Context, ipc.Command) ipc.Response

	// Streams are the commands that reply with a stream.
	Streams map[string]ipc.StreamHandler
}

// Deps collects everything New needs. Zero values are valid. A nil service
// makes its commands report unavailable. EventTap and IPCServer stay nil until
// startup phase 8 calls SetInfrastructure.
type Deps struct {
	// Services
	HintService   *services.HintService
	GridService   *services.GridService
	ActionService *services.ActionService
	ScrollService *services.ScrollService
	ConfigService *loader.Service

	// State
	AppState *state.AppState
	Config   *config.Config

	// Mode management
	Modes *modes.Handler

	// Infrastructure ports
	System ports.SystemPort
	// Overlay reports the live overlay capability for status and health. Nil
	// keeps the system port's preset.
	Overlay   ports.OverlayPort
	EventTap  ports.EventTapPort
	IPCServer ports.IPCPort
	KeyFeed   ports.KeyFeedPort
	Clipboard ports.ClipboardPort
	// Health asks Hotkeys whether its listener is running.
	Hotkeys ports.HotkeyPort

	// ReloadConfig performs a full app-level config reload.
	ReloadConfig func(ctx context.Context, configPath string) error

	// ExecuteSequence runs an action sequence on behalf of the "run" command.
	ExecuteSequence sequenceRunner

	// ExecuteMacro runs a named macro on behalf of the "macro" command.
	ExecuteMacro macroRunner

	// SetEnabled pauses or resumes the app for "stop" and "start". It flips the
	// flag, exits the mode and unregisters or restores global hotkeys. When nil,
	// hotkeys wait for the binder's next refresh.
	SetEnabled func(enabled bool)

	// Events is the bus `neru watch` streams.
	Events *event.Bus

	Logger *zap.Logger
}

// New creates a new IPC controller with the given dependencies.
func New(deps Deps) *Controller {
	logger := deps.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	ipcController := &Controller{
		HintService:     deps.HintService,
		GridService:     deps.GridService,
		ActionService:   deps.ActionService,
		ScrollService:   deps.ScrollService,
		ConfigService:   deps.ConfigService,
		AppState:        deps.AppState,
		Modes:           deps.Modes,
		System:          deps.System,
		Overlay:         deps.Overlay,
		EventTap:        deps.EventTap,
		IPCServer:       deps.IPCServer,
		KeyFeed:         deps.KeyFeed,
		Clipboard:       deps.Clipboard,
		Hotkeys:         deps.Hotkeys,
		ReloadConfig:    deps.ReloadConfig,
		ExecuteSequence: deps.ExecuteSequence,
		ExecuteMacro:    deps.ExecuteMacro,
		SetEnabled:      deps.SetEnabled,
		Events:          deps.Events,
		Logger:          logger.Named("ipc.controller"),
		Handlers:        make(map[string]func(context.Context, ipc.Command) ipc.Response),
	}

	ipcController.Streams = map[string]ipc.StreamHandler{
		domain.CommandWatch: ipcController.HandleWatch,
	}

	ipcController.registerHandlers(deps.Config)

	return ipcController
}

// HandleCommand routes an IPC command to the appropriate handler.
func (c *Controller) HandleCommand(ctx context.Context, command ipc.Command) ipc.Response {
	c.Logger.Debug(
		"Handling IPC command",
		zap.String("action", command.Action),
	)

	handler, ok := c.Handlers[command.Action]
	if !ok {
		return ipc.Response{
			Success: false,
			Message: "unknown command: " + command.Action,
			Code:    ipc.CodeUnknownCommand,
		}
	}

	// `neru stop` turns off every mode and action until `neru start`. CLI,
	// hotkey, macro and --on-exit steps all pass through here.
	if !c.AppState.IsEnabled() && !answeredWhilePaused[command.Action] {
		return ipc.Response{
			Success: false,
			Message: "neru is stopped. Run `neru start` first",
			Code:    ipc.CodeNotRunning,
		}
	}

	return handler(ctx, command)
}

// answeredWhilePaused lists commands that still work while stopped:
// lifecycle, status, queries, describe, config and preference toggles.
var answeredWhilePaused = map[string]bool{
	domain.CommandPing:                        true,
	domain.CommandStart:                       true,
	domain.CommandStop:                        true,
	domain.CommandStatus:                      true,
	domain.CommandQueryDisplays:               true,
	domain.CommandQueryCursor:                 true,
	domain.CommandQueryWindow:                 true,
	domain.CommandQueryApp:                    true,
	domain.CommandDescribe:                    true,
	domain.CommandConfig:                      true,
	domain.CommandReloadConfig:                true,
	domain.CommandHealth:                      true,
	domain.CommandConfigSet:                   true,
	domain.CommandToggleScreenShare:           true,
	domain.CommandToggleScrollInvert:          true,
	domain.CommandToggleCursorFollowSelection: true,
	domain.ModeString(domain.ModeIdle):        true,
}

// UpdateConfig updates the stored config.
func (c *Controller) UpdateConfig(cfg *config.Config) {
	if c.infoHandler != nil {
		c.infoHandler.UpdateConfig(cfg)
	}
}

// SetConfigFieldCallback sets the runtime config field callback on the
// controller and its info handler. Call it after New, since the callback needs
// the fully built app.
func (c *Controller) SetConfigFieldCallback(
	cb func(ctx context.Context, key, value string) error,
) {
	c.SetConfigField = cb
	if c.infoHandler != nil {
		c.infoHandler.setConfigField = cb
	}
}

// SetInfrastructure sets the event tap and IPC server on the controller and
// its info handler. Called in startup phase 8, after New in phase 7.
func (c *Controller) SetInfrastructure(eventTap ports.EventTapPort, ipcServer ports.IPCPort) {
	c.EventTap = eventTap

	c.IPCServer = ipcServer
	if c.infoHandler != nil {
		c.infoHandler.eventTap = eventTap
		c.infoHandler.ipcServer = ipcServer
	}
}

// setEnabled calls Deps.SetEnabled. When none was wired it flips the flag and
// exits the mode itself.
func (c *Controller) setEnabled(enabled bool) {
	if c.SetEnabled != nil {
		c.SetEnabled(enabled)

		return
	}

	c.AppState.SetEnabled(enabled)

	if !enabled && c.Modes != nil {
		c.Modes.ExitMode()
	}
}

// registerHandlers registers all command handlers by delegating to sub-controllers.
func (c *Controller) registerHandlers(cfg *config.Config) {
	lifecycleHandler := NewLifecycleHandler(c.AppState, c.Modes, c.setEnabled, c.Logger)
	modesHandler := NewModesHandler(c.Modes, c.Logger)
	// The actions handler writes the slots and the info handler reports them.
	cursorSlots := state.NewCursorSlots()
	cursorSlots.PublishTo(c.Events)

	actionsHandler := NewActionsHandler(
		c.ActionService,
		c.ScrollService,
		c.Modes,
		c.AppState,
		c.KeyFeed,
		c.Clipboard,
		cursorSlots,
		c.Logger,
	)
	// SetConfigFieldCallback fills SetConfigField in later.
	c.infoHandler = NewInfoHandler(InfoHandlerDeps{
		ConfigService: c.ConfigService,
		AppState:      c.AppState,
		Config:        cfg,
		Modes:         c.Modes,
		HintService:   c.HintService,
		GridService:   c.GridService,
		ActionService: c.ActionService,
		ScrollService: c.ScrollService,
		System:        c.System,
		Overlay:       c.Overlay,
		EventTap:      c.EventTap,
		IPCServer:     c.IPCServer,
		Hotkeys:       c.Hotkeys,
		ReloadConfig:  c.ReloadConfig,
		CursorSlots:   cursorSlots,
		Logger:        c.Logger,
	})

	lifecycleHandler.RegisterHandlers(c.Handlers)
	modesHandler.RegisterHandlers(c.Handlers)
	actionsHandler.RegisterHandlers(c.Handlers)

	c.infoHandler.RegisterHandlers(c.Handlers)

	overlayHandler := NewOverlayHandler(c.AppState, c.Logger)
	overlayHandler.RegisterHandlers(c.Handlers)

	scrollHandler := NewScrollHandler(c.AppState, c.ScrollService, c.Logger)
	scrollHandler.RegisterHandlers(c.Handlers)

	sequenceHandler := NewSequenceHandler(c.ExecuteSequence, c.ExecuteMacro, c.Logger)
	sequenceHandler.RegisterHandlers(c.Handlers)
}
