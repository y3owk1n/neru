package ipcctrl

import (
	"context"
	"sync"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/app/modes"
	"github.com/y3owk1n/neru/v2/internal/app/services"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/event"
	"github.com/y3owk1n/neru/v2/internal/domain/parity"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	"github.com/y3owk1n/neru/v2/internal/ports"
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

	// config is the live config, swapped by UpdateConfig under configMu.
	config   *config.Config
	configMu sync.RWMutex

	// cursorSlots holds save_cursor_pos positions by slot name.
	cursorSlots *state.CursorSlots

	// platform returns the platform `neru toggle-screen-share` reports for.
	platform func() (parity.Platform, bool)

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
		config:          deps.Config,
		cursorSlots:     state.NewCursorSlots(),
		platform:        parity.Current,
	}

	ipcController.cursorSlots.PublishTo(deps.Events)

	ipcController.Streams = map[string]ipc.StreamHandler{
		domain.CommandWatch: ipcController.HandleWatch,
	}

	ipcController.registerHandlers()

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
		return failWith(ipc.CodeUnknownCommand, "unknown command: "+command.Action)
	}

	// `neru stop` turns off every mode and action until `neru start`. CLI,
	// hotkey, macro and --on-exit steps all pass through here.
	if !c.AppState.IsEnabled() && !answeredWhilePaused[command.Action] {
		return failWith(ipc.CodeNotRunning, "neru is stopped. Run `neru start` first")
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

// SetConfigFieldCallback sets the runtime config field callback. Call it after
// New, since the callback needs the fully built app.
func (c *Controller) SetConfigFieldCallback(
	cb func(ctx context.Context, key, value string) error,
) {
	c.SetConfigField = cb
}

// SetInfrastructure sets the event tap and IPC server. Called in startup
// phase 8, after New in phase 7.
func (c *Controller) SetInfrastructure(eventTap ports.EventTapPort, ipcServer ports.IPCPort) {
	c.EventTap = eventTap
	c.IPCServer = ipcServer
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

// registerHandlers maps every command to its handler.
func (c *Controller) registerHandlers() {
	c.Handlers = map[string]func(context.Context, ipc.Command) ipc.Response{
		domain.CommandPing:  c.handlePing,
		domain.CommandStart: c.handleStart,
		domain.CommandStop:  c.handleStop,

		domain.CommandQueryHints:                  c.handleQueryHints,
		domain.CommandToggleCursorFollowSelection: c.handleToggleCursorFollowSelection,

		ActionCommand: c.handleAction,

		domain.CommandStatus:        c.handleStatus,
		domain.CommandConfig:        c.handleConfig,
		domain.CommandReloadConfig:  c.handleReloadConfig,
		domain.CommandHealth:        c.handleHealth,
		domain.CommandConfigSet:     c.handleConfigSet,
		domain.CommandQueryDisplays: c.handleQueryDisplays,
		domain.CommandQueryCursor:   c.handleQueryCursor,
		domain.CommandQueryWindow:   c.handleQueryWindow,
		domain.CommandQueryApp:      c.handleQueryApp,
		domain.CommandDescribe:      c.handleDescribe,

		domain.CommandToggleScreenShare:  c.handleToggleScreenShare,
		domain.CommandToggleScrollInvert: c.handleToggleScrollInvert,

		domain.CommandRun:   c.handleRun,
		domain.CommandMacro: c.handleMacro,
	}

	for mode, activated := range activationMessages {
		c.Handlers[domain.ModeString(mode)] = c.activationHandler(mode, activated)
	}
}
