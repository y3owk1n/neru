package modes

import (
	"context"
	"image"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	"github.com/y3owk1n/neru/v2/internal/app/heldmotion"
	"github.com/y3owk1n/neru/v2/internal/app/services"
	"github.com/y3owk1n/neru/v2/internal/app/services/modeindicator"
	"github.com/y3owk1n/neru/v2/internal/app/services/stickyindicator"
	"github.com/y3owk1n/neru/v2/internal/app/services/virtualpointer"
	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/event"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Mode is the interface every navigation mode implements.
type Mode interface {
	// Activate enters the mode with the activation's flags.
	Activate(activation modecmd.Activation)

	// HandleKey handles a key press in the mode.
	HandleKey(key string)

	// Exit tears the mode down.
	Exit()

	// RefreshForMonitorMove shows the mode's Frame on targetBounds after the
	// cursor warped to another display. The frame was cleared before the warp.
	//
	// Caller holds h.mu across the dispatch, so don't re-check the active
	// mode (ADR 0004).
	RefreshForMonitorMove(ctx context.Context, targetBounds image.Rectangle)
}

// Handler is the locked outer shell of the mode handler. Its exported entry
// points take mu and delegate to handlerState. Methods on Handler may lock,
// methods on handlerState may not.
type Handler struct {
	handlerState

	// mu protects handler state across the event tap thread and timer
	// goroutines. Every entry point and timer callback holds it.
	mu sync.Mutex

	// moveMonitorMu serializes MoveMonitor. It sits above h.mu. MoveMonitor
	// holds it across the frame clear and the refresh, each a separate h.mu
	// hold. Never take it under h.mu.
	moveMonitorMu sync.Mutex

	// snapMu runs one Snap at a time, so a held snap's repeat starts where
	// the last step ended. It sits above h.mu. Snap takes h.mu only in short
	// holds, and nothing holding h.mu takes snapMu.
	snapMu sync.Mutex

	// captureAnswer takes the choice from the open screen capture permission
	// dialog. It is nil while none is open.
	captureAnswer atomic.Pointer[func(ports.ScreenCaptureConsent)]

	// seqMu protects handlerState.seqInFlight (key_dispatch.go). It is a leaf
	// below h.mu. Dispatch claims a slot under h.mu and the sequence goroutine
	// releases it holding nothing else. Never take h.mu while holding it, or a
	// sequence that re-enters the handler deadlocks.
	seqMu sync.Mutex
}

// handlerState holds every handler field and every method that runs with
// Handler.mu held. It has no mutex and can't reach the locking Handler
// methods, so the compiler enforces "caller holds the lock". Modes get a
// *handlerState.
//
// outer points back to the Handler, only for deferred work (timers,
// goroutines) that takes the lock when it fires. Never call a locking method
// on outer synchronously from a handlerState method. It self-deadlocks.
type handlerState struct {
	// outer is the owning Handler. Deferred callbacks only.
	outer *Handler

	// activationRefusal is why the activation in progress did not open its
	// mode, or nil. ActivateEnabledMode clears it, activates, and reports it.
	activationRefusal error

	config        *configpkg.Config
	system        ports.SystemPort
	logger        *zap.Logger
	appState      *state.AppState
	cursorState   *state.CursorState
	modifierState *state.ModifierState
	// overlayPort is the package's only overlay reference (#1213). Modes hand
	// it a Frame and the overlay sequences the transition.
	//
	// It is typed overlaySurface so calls that invert the lock order don't
	// compile (overlay.go).
	overlayPort overlaySurface
	// hintsFrameOnScreen records whether this activation already showed the
	// hints Frame, so narrowing keystrokes redraw without a window show.
	//
	// Clear it right before SetHints wherever a new collection goes on screen
	// (`hints.go`, `monitor.go`, `handler_refresh.go`).
	hintsFrameOnScreen bool
	// vim is the open vim session, or nil.
	vim *vimSession
	// Services
	hintService            *services.HintService
	gridService            *services.GridService
	actionService          *services.ActionService
	scrollService          *services.ScrollService
	modeIndicatorService   *modeindicator.Service
	stickyIndicatorService *stickyindicator.Service
	virtualPointerService  *virtualpointer.Service

	hints         *components.HintsComponent
	grid          *components.GridComponent
	scroll        *components.ScrollComponent
	recursiveGrid *components.RecursiveGridComponent
	bisect        *components.BisectComponent
	monitorSelect *monitorSelectSession

	// Mode implementations
	modes map[domain.Mode]Mode

	// screenBounds is for coordinate conversion (grid and hints).
	screenBounds image.Rectangle

	// events receives mode changes. publishedMode is the last mode published
	// as open, or idle. Both belong to setAppMode (mode_setup.go).
	events        *event.Bus
	publishedMode string
	// switchPending is set between closing the old mode and opening the next
	// in a transition. The idle between publishes nothing. The old mode's exit
	// is reported as switched on open, or canceled if the activation gives up.
	switchPending bool
	// exitAction is the action a completed mode ran, for the exit event. The
	// next mode change reports and clears it.
	exitAction string

	// focusedApp is where the app watcher publishes the focused app. The
	// keymaps below settle from it. Rules are in keymap.go. Keep it lock free.
	focusedApp *focusedAppCell
	// keymap is the mode's bindings in force. globalHotkeys is the [hotkeys]
	// modifier chords it falls back to. They settle together from the same
	// inputs.
	//
	// keymapSettledFor is what they settled for, and keymapSettled whether
	// they have settled. Empty keymaps are valid, so they can't mean unsettled.
	keymap        configpkg.Keymap
	globalHotkeys configpkg.Keymap
	// selectWith is hints' select_with entries in force. Settles with the
	// keymaps. Empty outside hints.
	selectWith configpkg.SelectWith
	// selectWithInFlight is set while a select_with selection runs its steps
	// in session selectWithSession. Label keys are dropped meanwhile.
	selectWithInFlight bool
	selectWithSession  uint64
	// holdLabelKeys is set while a --repeat copy runs. Label keys go to
	// heldLabelKeys then, for the hints it reopens.
	holdLabelKeys bool
	heldLabelKeys []labelKey
	// hintSelected is set once a hint is selected after a mode opens.
	// selectedHintText is its text, for copy_text.
	hintSelected     bool
	selectedHintText string
	// selectedHintBounds, selectedHintReadable and selectedHintSession tell
	// copy_text whether it can read a hint with no text off the screen.
	// Readable means the hint came from a capture and no step has run since.
	selectedHintBounds   image.Rectangle
	selectedHintReadable bool
	selectedHintSession  uint64
	keymapSettledFor     keymapInputs
	keymapSettled        bool

	// eventTap is nil until phase 8 calls SetEventTap. Use the nil safe
	// helpers in eventtap.go.
	eventTap              ports.EventTapPort
	refreshHotkeys        func()
	executeActionSequence func(source string, steps []string, env []string)
	clipboard             ports.ClipboardPort
	vision                ports.VisionPort
	keyFeed               ports.KeyFeedPort
	shutdown              func()
	refreshHintsTimer     *time.Timer
	modeSession           uint64
	hotkeyLastKey         string
	hotkeyLastKeyTime     int64

	// seqInFlight holds the bindings (key plus mode) with a sequence running.
	// Guarded by Handler.seqMu. A second dispatch of a running binding is
	// dropped. Two runs would share cursor slots and buttons, drifting the
	// pointer and losing drags.
	seqInFlight map[sequenceSlot]struct{}

	// Modifier taps waiting out a short window before committing. Any regular
	// key cancels them.
	pendingModifierKeys   map[action.Modifiers]time.Time
	pendingModifierTimers map[action.Modifiers]*time.Timer
	heldModifiers         action.Modifiers
	usedInChordModifiers  action.Modifiers
	suppressedModifiers   action.Modifiers
	suppressedUntil       time.Time
	modifierFreshPress    map[action.Modifiers]bool
	debounceNotify        chan struct{} // test-only: signaled when a debounce callback completes

	// Indicator polling (shared by all modes)
	indicatorTicker *time.Ticker
	indicatorStopCh chan struct{}
	indicatorDoneCh chan struct{}

	// systemCursorHidden is set while hide_cursor holds the system cursor
	// hidden. It gates the cursor following virtual pointer. Grid mode
	// pointers are unrelated.
	systemCursorHidden bool

	// lastCursorRehideTime rate limits RehideSystemCursor in the poll loop.
	lastCursorRehideTime time.Time

	// Cycle hint state
	cycleHintIndex int

	// ctx is the app context, so handler work stops on app cancel.
	ctx context.Context //nolint:containedctx

	// typedText is the character the key being handled types, "" when the tap
	// didn't send one. Set for one key, under h.mu (HandleTypedKeyPress).
	typedText string

	// heldRepeatingKey is the key held for custom repeat. While set, macOS
	// native key down repeats for it are suppressed and a goroutine repeats at
	// heldRepeatInterval.
	heldRepeatingKey    string
	heldRepeatingCancel context.CancelFunc

	// motion is this handler's group in the held key glide controller. May be
	// nil.
	motion *heldmotion.Group
	// fedPress is set while handling a key fed over IPC. It has no release,
	// so it must never glide.
	fedPress bool
	// selectPublished stops trackSelection reporting a step twice.
	selectPublished bool

	// With hints.auto_refresh on, uiWatcher reports UI changes and
	// autoRefresh turns them into scans (locking rules on its type).
	// autoRefreshScanning keeps the session alive on an empty or failed scan.
	uiWatcher           uiWatcher
	autoRefresh         *hintAutoRefresh
	autoRefreshScanning bool

	// hintLabelSelectionPending is set when a search matched several hints and
	// the user still has to type a label. Auto refresh treats it as typing.
	hintLabelSelectionPending bool
}

// HandlerDeps collects everything NewHandler needs. The event tap comes later
// through SetEventTap, since it doesn't exist yet at construction.
type HandlerDeps struct {
	Ctx context.Context //nolint:containedctx // root context, matches Handler.ctx

	Config *configpkg.Config
	Logger *zap.Logger

	AppState    *state.AppState
	CursorState *state.CursorState

	// OverlayPort is what modes draw through, narrowed to overlaySurface
	// (overlay.go).
	OverlayPort overlaySurface

	HintService            *services.HintService
	GridService            *services.GridService
	ActionService          *services.ActionService
	ScrollService          *services.ScrollService
	ModeIndicatorService   *modeindicator.Service
	StickyIndicatorService *stickyindicator.Service
	VirtualPointerService  *virtualpointer.Service

	HintsComponent         *components.HintsComponent
	GridComponent          *components.GridComponent
	ScrollComponent        *components.ScrollComponent
	RecursiveGridComponent *components.RecursiveGridComponent
	BisectComponent        *components.BisectComponent

	// RefreshHotkeys re-registers hotkeys for the focused app.
	RefreshHotkeys func()
	// ExecuteActionSequence runs action steps under the daemon's sequencing
	// rules. source identifies the caller in logs. env is added to every exec
	// step's environment and may be nil.
	ExecuteActionSequence func(source string, steps []string, env []string)
	// Shutdown quits the daemon.
	Shutdown func()

	System ports.SystemPort
	// Clipboard takes the text a copy_text session copies.
	Clipboard ports.ClipboardPort
	// Vision reads the screen's text for vim mode.
	Vision ports.VisionPort
	// KeyFeed types into the focused app for vim mode.
	KeyFeed ports.KeyFeedPort

	// Motion is the handler's group in the held key glide controller.
	Motion *heldmotion.Group

	// Events receives every mode entered and exited. Nil publishes nothing.
	Events *event.Bus

	// UIWatcher reports the focused app's UI changes while hints are open.
	// Nil turns auto refresh off.
	UIWatcher uiWatcher
}

// NewHandler creates a mode handler from deps.
func NewHandler(deps HandlerDeps) *Handler {
	logger := deps.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	logger = logger.Named("modes")

	// Initial screen bounds for coordinate conversion. CodeNotSupported is
	// expected off darwin.
	var screenBounds image.Rectangle

	if deps.System != nil {
		var boundsErr error

		screenBounds, boundsErr = deps.System.ScreenBounds(context.Background())
		if boundsErr != nil && !derrors.IsNotSupported(boundsErr) {
			logger.Warn("Failed to get initial screen bounds", zap.Error(boundsErr))
		}
	}

	handler := &Handler{}
	handler.handlerState = handlerState{
		outer:                  handler,
		ctx:                    deps.Ctx,
		config:                 deps.Config,
		logger:                 logger,
		appState:               deps.AppState,
		cursorState:            deps.CursorState,
		modifierState:          state.NewModifierState(),
		overlayPort:            deps.OverlayPort,
		hintService:            deps.HintService,
		gridService:            deps.GridService,
		actionService:          deps.ActionService,
		scrollService:          deps.ScrollService,
		modeIndicatorService:   deps.ModeIndicatorService,
		stickyIndicatorService: deps.StickyIndicatorService,
		virtualPointerService:  deps.VirtualPointerService,
		hints:                  deps.HintsComponent,
		grid:                   deps.GridComponent,
		scroll:                 deps.ScrollComponent,
		recursiveGrid:          deps.RecursiveGridComponent,
		bisect:                 deps.BisectComponent,
		screenBounds:           screenBounds,
		refreshHotkeys:         deps.RefreshHotkeys,
		executeActionSequence:  deps.ExecuteActionSequence,
		clipboard:              deps.Clipboard,
		vision:                 deps.Vision,
		keyFeed:                deps.KeyFeed,
		shutdown:               deps.Shutdown,
		motion:                 deps.Motion,
		system:                 deps.System,
		events:                 deps.Events,
		uiWatcher:              deps.UIWatcher,
		autoRefresh:            &hintAutoRefresh{},
		publishedMode:          domain.ModeString(domain.ModeIdle),
		focusedApp:             &focusedAppCell{},
		cycleHintIndex:         -1,
	}

	fillIndicatorServices(&handler.handlerState, logger)

	handler.autoRefresh.fire = handler.fireHintRefresh

	handler.modes = newModes(&handler.handlerState)

	return handler
}

// newModes builds the mode dispatch map on the inner state, so modes can't
// re-enter the locked surface. A mode added here must also get a row in
// TestModeExtensionMatrix.
func newModes(state *handlerState) map[domain.Mode]Mode {
	return map[domain.Mode]Mode{
		domain.ModeHints:         NewHintsMode(state),
		domain.ModeGrid:          NewGridMode(state),
		domain.ModeScroll:        NewScrollMode(state),
		domain.ModeRecursiveGrid: NewRecursiveGridMode(state),
		domain.ModeBisect:        NewBisectMode(state),
		domain.ModeMonitorSelect: NewMonitorSelectMode(state),
		domain.ModeCustom:        NewCustomMode(state),
		domain.ModeVim:           NewVimMode(state),
	}
}

// fillIndicatorServices fills any missing indicator service with a portless
// one, so mode code never nil checks. Only tests omit one, so it logs the
// substitution.
func fillIndicatorServices(state *handlerState, logger *zap.Logger) {
	if state.modeIndicatorService == nil {
		logIndicatorSubstitution(logger, ports.ModeIndicator)

		state.modeIndicatorService = modeindicator.NewService(state.system, nil)
	}

	if state.stickyIndicatorService == nil {
		logIndicatorSubstitution(logger, ports.StickyModifiersIndicator)

		state.stickyIndicatorService = stickyindicator.NewService(state.system, nil)
	}

	if state.virtualPointerService == nil {
		logIndicatorSubstitution(logger, ports.VirtualPointerIndicator)

		state.virtualPointerService = virtualpointer.NewService(state.system, nil)
	}
}

// logIndicatorSubstitution logs an indicator with no service.
func logIndicatorSubstitution(logger *zap.Logger, indicator ports.Indicator) {
	logger.Debug(
		"No service for indicator; it will not be drawn",
		zap.String("indicator", indicator.String()),
	)
}

// ActivateMode enters the mode activation names, with its flags. It and
// ActivateEnabledMode are the only activation entry points.
func (h *Handler) ActivateMode(activation modecmd.Activation) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.activateMode(activation)
}

// ActivateEnabledMode is ActivateMode for callers that report refusals. It
// returns false if the config disables the mode. Otherwise it activates and
// returns why the mode refused to open, or nil. Check and activation share
// one lock hold.
func (h *Handler) ActivateEnabledMode(activation modecmd.Activation) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.config != nil && !h.config.ModeEnabled(domain.ModeString(activation.Mode)) {
		return false, nil
	}

	h.activationRefusal = nil
	h.activateMode(activation)

	return true, h.activationRefusal
}

// activateMode is the body of both activation entry points. Caller must hold
// h.mu.
func (h *handlerState) activateMode(activation modecmd.Activation) {
	mode := activation.Mode

	// Refuse while stopped. The systray gets here without the IPC check.
	// Going idle is always allowed.
	if mode != domain.ModeIdle && !h.appState.IsEnabled() {
		h.logger.Debug("Neru is stopped, ignoring mode activation",
			zap.String("mode", domain.ModeString(mode)))

		h.activationRefusal = derrors.New(derrors.CodeInvalidInput, "neru is stopped")

		return
	}

	// --toggle on the active mode exits. Declared modes must also match by
	// name. With a cycle list it exits only on the last entry.
	if activation.Toggle != nil && *activation.Toggle && h.appState.CurrentMode() == mode &&
		(mode != domain.ModeCustom || h.appState.CustomModeName() == activation.Name) &&
		h.cycleOnLastEntry(activation) {
		h.exitMode()

		return
	}

	if mode == domain.ModeIdle {
		h.exitMode()

		return
	}

	modeImpl, exists := h.modes[mode]
	if !exists {
		h.logger.Warn("Unknown mode", zap.String("mode", domain.ModeString(mode)))

		return
	}

	// For user activations, an omitted --on-exit clears old steps. Internal
	// refreshes skip this path and pass nil, which preserves them. Empty
	// means clear.
	if activation.OnExit == nil {
		activation.OnExit = []string{}
	}

	h.advanceCycles(&activation, modeImpl)

	modeImpl.Activate(activation)
}

// advanceCycles picks the --strategy or --capture-scope cycle entry. A fresh
// entry keeps the first. If the mode is open, it takes the entry after the
// current one. Only user activations advance a cycle.
func (h *handlerState) advanceCycles(activation *modecmd.Activation, target Mode) {
	if h.appState.CurrentMode() != activation.Mode {
		return
	}

	if reporter, ok := target.(strategyReporter); ok && len(activation.StrategyCycle) > 0 {
		next := modecmd.NextInCycle(activation.StrategyCycle, reporter.ActiveStrategy())
		activation.Strategy = &next
	}

	if reporter, ok := target.(captureScopeReporter); ok && len(activation.CaptureScopeCycle) > 0 {
		next := modecmd.NextInCycle(activation.CaptureScopeCycle, reporter.ActiveCaptureScope())
		activation.CaptureScope = &next
	}
}

// cycleOnLastEntry reports whether the session is on the cycle list's last
// entry, where --toggle exits. True with no list.
func (h *handlerState) cycleOnLastEntry(activation modecmd.Activation) bool {
	target := h.modes[activation.Mode]

	if reporter, ok := target.(strategyReporter); ok && len(activation.StrategyCycle) > 0 {
		return reporter.ActiveStrategy() == activation.StrategyCycle[len(activation.StrategyCycle)-1]
	}

	if reporter, ok := target.(captureScopeReporter); ok && len(activation.CaptureScopeCycle) > 0 {
		return reporter.ActiveCaptureScope() ==
			activation.CaptureScopeCycle[len(activation.CaptureScopeCycle)-1]
	}

	return true
}

// UpdateConfig applies a new config. Overlay styles are handled by the
// overlay.
func (h *Handler) UpdateConfig(config *configpkg.Config) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.config = config

	h.updateComponentConfigs(config)

	// A declared mode dropped from the config has no keymap or way out, so
	// exit it here.
	if h.appState.CurrentMode() == domain.ModeCustom {
		name := h.appState.CustomModeName()
		if _, declared := config.Modes[name]; !declared {
			h.logger.Info("Custom mode exited: the reloaded configuration no longer declares it",
				zap.String("mode", name))
			h.exitMode()
		}
	}

	// Settle now so the keystroke path never queries the platform (ADR 0005).
	h.settledKeymap()

	h.syncModifierPassthrough(h.appState.CurrentMode())
}

// updateComponentConfigs rebuilds component state derived from config. It
// runs under h.mu because keystrokes read it, and the grid manager has no
// lock (#1277).
func (h *handlerState) updateComponentConfigs(config *configpkg.Config) {
	if h.grid != nil {
		h.grid.UpdateConfig(config, h.logger)
	}

	if h.scroll != nil {
		h.scroll.UpdateConfig(config, h.logger)
	}
}

// setScreenBounds records the active screen and tells the overlay. Surfaces
// draw screen local, so a desktop wide backend needs it to pick the monitor.
func (h *handlerState) setScreenBounds(bounds image.Rectangle) {
	h.screenBounds = bounds

	if h.overlayPort != nil {
		h.overlayPort.SetActiveScreen(bounds)
	}
}

// screenScale returns the display scale of bounds, or 1 if the platform
// can't say.
func (h *handlerState) screenScale(bounds image.Rectangle) float64 {
	if h.system == nil || bounds.Empty() {
		return 1
	}

	scale, err := h.system.ScreenScale(h.ctx, bounds)
	if err != nil {
		if !derrors.IsNotSupported(err) {
			h.logger.Warn("Failed to get screen scale", zap.Error(err))
		}

		return 1
	}

	return scale
}

// stopHeldRepeat cancels any running held key repeat.
func (h *handlerState) stopHeldRepeat() {
	if h.heldRepeatingCancel != nil {
		h.heldRepeatingCancel()
		h.heldRepeatingCancel = nil
	}

	h.heldRepeatingKey = ""
}
