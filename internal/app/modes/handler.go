package modes

import (
	"context"
	"image"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/app/components"
	"github.com/y3owk1n/neru/internal/app/heldmotion"
	"github.com/y3owk1n/neru/internal/app/services"
	"github.com/y3owk1n/neru/internal/app/services/modeindicator"
	"github.com/y3owk1n/neru/internal/app/services/stickyindicator"
	"github.com/y3owk1n/neru/internal/app/services/virtualpointer"
	configpkg "github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/event"
	"github.com/y3owk1n/neru/internal/domain/modecmd"
	"github.com/y3owk1n/neru/internal/domain/state"
	"github.com/y3owk1n/neru/internal/ports"
)

// Mode is the interface every navigation mode implements.
type Mode interface {
	// Activate enters the mode with the flags the activation carries. Every
	// flag the mode accepts is in there. Nothing is copied out of it on the
	// way in, so a mode reads the same value the grammar produced.
	Activate(activation modecmd.Activation)

	// HandleKey processes a key press within the mode's context.
	HandleKey(key string)

	// Exit performs mode-specific cleanup and deactivation.
	Exit()

	// RefreshForMonitorMove puts the mode's Frame back on screen against
	// targetBounds after the cursor has been warped to another display. The
	// frame was taken off screen before the warp, so this is a transition onto
	// the display the cursor landed on rather than a repaint of the one it
	// left.
	//
	// The caller holds h.mu across the whole dispatch, so the mode it selected
	// is still the active one here and an implementation must not re-check.
	// Why it is core rather than an optional extension, and why the re-checks
	// are gone, is ADR 0004.
	RefreshForMonitorMove(ctx context.Context, targetBounds image.Rectangle)
}

// Handler is the locked outer shell of the mode handler. It owns the mutexes
// and the exported entry points, each of which takes mu and delegates to the
// embedded handlerState. Methods on Handler may lock, and methods on
// handlerState may not.
type Handler struct {
	handlerState

	// mu serializes access to handler state between the event tap callback thread
	// and timer goroutines (e.g., refreshHintsTimer). All public entry points
	// (HandleKeyPress, ActivateMode, ExitMode) and timer callbacks must hold this lock.
	mu sync.Mutex

	// moveMonitorMu serializes MoveMonitor invocations. Lock ordering is
	// always moveMonitorMu -> h.mu. MoveMonitor holds this while clearing the
	// frame and again while refreshActiveModeForMonitorMove dispatches the
	// refresh, each of which takes h.mu for the length of its own call. Never
	// acquire in the reverse order.
	moveMonitorMu sync.Mutex

	// snapMu runs one Snap at a time, scan and cursor move included, so a held
	// snap's repeat tick starts from where the previous step landed. Lock
	// ordering is snapMu -> h.mu. Snap takes h.mu only for its own short
	// holds, and nothing holding h.mu takes snapMu.
	snapMu sync.Mutex

	// snapPermissionOpen is true while a snap's screen-capture permission
	// dialog is open. A held snap's repeats check it and open no second one.
	snapPermissionOpen atomic.Bool

	// seqMu guards handlerState.seqInFlight, the single-flight guard a
	// binding's action sequence holds from dispatch until its last step
	// returns (key_dispatch.go). It is a leaf: dispatch claims a slot under
	// h.mu, so h.mu → seqMu, and the sequence's own goroutine takes it alone.
	// Nothing takes h.mu while holding it, which is what keeps a sequence that
	// re-enters the handler from deadlocking, and what keeps the release off
	// h.mu's queue of keystrokes.
	seqMu sync.Mutex
}

// handlerState carries every field of the mode handler and every method that
// runs with Handler.mu already held. It deliberately has no mutex. A
// handlerState method cannot lock, and it cannot reach the exported (locking)
// Handler surface, so "caller must hold the lock" is enforced by the compiler
// instead of by the old *Locked naming convention. Mode implementations receive
// a *handlerState.
//
// The one escape hatch is outer, the back-reference to the owning Handler.
// It exists solely so handlerState methods can schedule deferred work (timers,
// goroutines) whose callbacks must take the lock when they later fire. Never
// call anything on outer synchronously from a handlerState method. That is
// the self-deadlock the split exists to prevent.
type handlerState struct {
	// outer is the owning Handler. Deferred callbacks only. See the type comment.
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
	// overlayPort is the one way a mode reaches the screen. It hands over a
	// Frame describing what should be on it and never sequences a transition
	// itself. Since #1213 it is the only overlay reference this package has.
	// The Linux keyboard grab goes through this same port rather than through
	// the overlay package's singleton (indicator_polling.go).
	//
	// Its type is overlaySurface, not ports.OverlayPort. The calls the handler
	// must never make are not on it, so making one is a compile error rather
	// than a rule to remember (overlay.go).
	overlayPort overlaySurface
	// hintsFrameOnScreen records whether this activation has already put the
	// hints Frame on screen. The hint manager's update callback fires on
	// activation and again on every narrowing keystroke. Only the first needs
	// the overlay shown and switched, and paying for a window show per
	// keystroke is the latency regression AGENTS.md forbids.
	//
	// Each site that puts a new collection on screen clears it immediately
	// before SetHints, whose synchronous update callback performs the window
	// transition (`hints.go`, `monitor.go`, `handler_refresh.go`).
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

	// Screen bounds for coordinate conversion (grid and hints)
	screenBounds image.Rectangle

	// events is where mode changes are published, and publishedMode is the
	// mode name the last of them left open: the idle name when none is. Both
	// belong to setAppMode (mode_setup.go).
	events        *event.Bus
	publishedMode string
	// switchPending is set while a mode-to-mode transition has closed the old
	// mode and not yet opened the next. The idle in between publishes nothing.
	// setAppMode reports the old mode's exit as switched when the next mode
	// opens, and the transition's release reports it as canceled when the
	// activation gives up.
	switchPending bool
	// exitAction is the action a mode closing as completed ran, for the exit
	// event. The next mode change reports and clears it.
	exitAction string

	// focusedApp is the cell the application watcher publishes the focused app
	// into, and the keymap fields below are what the handler settles from it.
	// Both belong to keymap.go, which is where the rules about them are
	// written. The cell is lock-free on purpose and must stay that way.
	focusedApp *focusedAppCell
	// keymap is the mode's own bindings in force and globalHotkeys is the global
	// [hotkeys] table it falls back to for a chord it does not bind, filtered to
	// modifier chords. The two settle together and from the same inputs, so a
	// keystroke that consults both still asks the platform nothing.
	//
	// keymapSettledFor is what they were settled for, and keymapSettled says they
	// have been settled at all. Two zero keymaps are a legitimate answer (a mode
	// that binds nothing, with no global chords), so neither can double as "not
	// settled yet".
	keymap        configpkg.Keymap
	globalHotkeys configpkg.Keymap
	// selectWith is hints' select_with entries in force. It settles with the
	// keymaps, from the same inputs, and is empty outside hints.
	selectWith configpkg.SelectWith
	// selectWithInFlight says a select_with selection is running its steps,
	// and selectWithSession is the mode session it was made in. Label keys are
	// dropped while both hold for the current session.
	selectWithInFlight bool
	selectWithSession  uint64
	// hintSelected says a hint has been selected since a mode last opened, and
	// selectedHintText is its text, for copy_text.
	hintSelected     bool
	selectedHintText string
	// selectedHintBounds is the hint's box, selectedHintRereadable says it
	// was found by reading the screen and nothing the selection ran before
	// copying can have changed what is there, and selectedHintSession is the
	// mode session it was selected in. Together they say whether copy_text
	// can read the hint again.
	selectedHintBounds     image.Rectangle
	selectedHintRereadable bool
	selectedHintSession    uint64
	keymapSettledFor       keymapInputs
	keymapSettled          bool

	// eventTap is nil until the app's phase 8 calls SetEventTap. Every use
	// goes through the nil-guarded helpers in eventtap.go.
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

	// seqInFlight holds the sequenceSlots with a sequence running right now,
	// guarded by Handler.seqMu. A slot is one binding, a key and the mode it was
	// pressed in, since the same key bound in two modes is two bindings. A second
	// dispatch of one of them is a key repeat or a second tap landing inside the
	// run, and is dropped rather than stacked: two runs of one binding share the
	// cursor slots their steps save and the buttons they press, so stacking them
	// drifts the pointer and loses drags.
	seqInFlight map[sequenceSlot]struct{}

	// Pending modifier taps waiting to be committed after a short "no follow-up"
	// window. A regular key press cancels all pending taps.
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

	// systemCursorHidden tracks whether the hide_cursor action is holding the
	// system cursor hidden. It is also what gates the standalone
	// cursor-following virtual pointer that stands in for it. The in-frame
	// pointers the grid modes draw are unrelated, and no mode sets this.
	systemCursorHidden bool

	// lastCursorRehideTime records the last time RehideSystemCursor was called
	// to avoid excessive re-hide calls in the polling loop.
	lastCursorRehideTime time.Time

	// Cycle hint state
	cycleHintIndex int

	// Base context for Handler methods. Injected by the App via NewHandler so
	// all Handler operations observe app-level cancellation.
	ctx context.Context //nolint:containedctx

	// heldRepeatingKey tracks which key is currently held for custom repeat.
	// When non-empty, macOS native key-down events for this key are suppressed
	// and a custom goroutine drives the repeat at heldRepeatInterval.
	heldRepeatingKey    string
	heldRepeatingCancel context.CancelFunc

	// motion is this handler's namespace in the held-key glide controller. It
	// is nil (or a nil-safe empty group) when the app runs without one.
	motion *heldmotion.Group
	// fedPress is set for the duration of a key fed over IPC, which has no
	// release event and so must take the discrete path, never the glide.
	fedPress bool
	// selectPublished is set when a select event is published, so
	// trackSelection does not report the same step twice.
	selectPublished bool

	// While hints are open with hints.auto_refresh on, uiWatcher reports the
	// focused app's UI changes, and autoRefresh turns them into scans. Its
	// locking rules are on its type. autoRefreshScanning is set while the
	// automatic scan runs, so the activation skips the debounce gate and keeps
	// the session on an empty or failed scan.
	uiWatcher           uiWatcher
	autoRefresh         *hintAutoRefresh
	autoRefreshScanning bool

	// hintLabelSelectionPending is set when a search confirm matches several
	// hints and the user still has to type a label. Auto-refresh treats it as
	// typing. The next activation and the hints cleanup clear it.
	hintLabelSelectionPending bool
}

// HandlerDeps collects everything NewHandler needs.
//
// It is a struct rather than a positional list because the list had reached
// twenty-nine arguments, seven of which were closures that together formed an
// open-coded ports.EventTapPort. Those seven are gone. The handler holds the
// port itself, injected after construction via SetEventTap because the event
// tap does not exist yet when the handler is built.
type HandlerDeps struct {
	Ctx context.Context //nolint:containedctx // root context, matches Handler.ctx

	Config *configpkg.Config
	Logger *zap.Logger

	AppState    *state.AppState
	CursorState *state.CursorState

	// OverlayPort is what the modes draw through. It is narrowed to
	// overlaySurface here rather than taken as ports.OverlayPort. A caller
	// passes the full port and the handler keeps only the part it may call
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
	// ExecuteActionSequence runs an ordered list of action steps. The daemon
	// owns the sequencing rules (bail handling, error reporting), so a binding
	// behaves the same whether it is dispatched from here or from anywhere
	// else. source names the caller (a bind key, "on-exit") for logging, and
	// env is added to every exec step's environment, nil for nothing.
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

	// Motion is the handler's namespace in the held-key glide controller.
	Motion *heldmotion.Group

	// Events receives every mode entered and exited. Nil publishes nothing.
	Events *event.Bus

	// UIWatcher reports the focused app's UI changes while hints are open.
	// Nil turns hints auto-refresh off.
	UIWatcher uiWatcher
}

// NewHandler creates a mode handler from deps.
func NewHandler(deps HandlerDeps) *Handler {
	logger := deps.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	logger = logger.Named("modes")

	// Initialize screen bounds for coordinate conversion.
	// Use a background context since this runs during startup.
	// CodeNotSupported is expected on non-darwin platforms and is ignored. Any
	// other error is logged as a warning.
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

// newModes builds the map the handler dispatches every mode operation through.
// Modes run with the lock already held, so they are built on the inner state
// and cannot re-enter the locked surface.
//
// Registering a mode here is what puts it in front of TestModeExtensionMatrix,
// which then fails until the mode states which optional extensions it carries
// (extensions.go).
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

// fillIndicatorServices gives the handler a service for every indicator,
// substituting a portless one for anything the caller left out.
//
// Mode logic then drives an indicator unconditionally. Whether the indicator
// was ever constructed (a disabled one, a headless backend) is answered
// inside the service instead of by a pointer test at each call site.
//
// Only a test builds a handler without one, so a substitution in a real
// session is a wiring mistake, and it says so rather than leaving an
// indicator silently dead.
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

// logIndicatorSubstitution reports an indicator the handler was not given a
// service for. It names the indicator and nothing it would draw.
func logIndicatorSubstitution(logger *zap.Logger, indicator ports.Indicator) {
	logger.Debug(
		"No service for indicator; it will not be drawn",
		zap.String("indicator", indicator.String()),
	)
}

// ActivateMode enters the mode an activation names, with every flag it was
// given.
//
// It and ActivateEnabledMode are the handler's only activation entry points.
// Both take the same Activation the grammar parses, the CLI builds and the
// configuration validator reads. Nothing is copied on the way in, so a flag a
// mode accepts cannot be lost between being read and being applied.
func (h *Handler) ActivateMode(activation modecmd.Activation) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.activateMode(activation)
}

// ActivateEnabledMode is ActivateMode for a caller that has to report a
// refusal. It returns false, and does nothing, when the configuration disables
// the mode. Otherwise it activates and returns the reason the mode refused to
// open, such as an excluded focused app, or nil. The check and the activation
// share one hold of the lock, so a reload cannot disable the mode between them.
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

// activateMode is the body of both activation entry points.
//
// Caller must hold h.mu.
func (h *handlerState) activateMode(activation modecmd.Activation) {
	mode := activation.Mode

	// `neru stop` switches every mode off. The IPC controller refuses while
	// paused, but the systray reaches this method directly. Leaving is always
	// allowed, since it is what stop itself does.
	if mode != domain.ModeIdle && !h.appState.IsEnabled() {
		h.logger.Debug("Neru is stopped, ignoring mode activation",
			zap.String("mode", domain.ModeString(mode)))

		h.activationRefusal = derrors.New(derrors.CodeInvalidInput, "neru is stopped")

		return
	}

	// Toggle: if the mode is already active and --toggle was specified,
	// exit to idle instead of re-activating. Every declared mode shares one
	// enum value, so there "already active" also means the same name. Toggling
	// one declared mode from inside another switches rather than exits. With a
	// cycle list, it exits only when the session is on the list's last entry.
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

	// Normalize --on-exit for external (re-)activations. The two entry points
	// above are the only ones for user-driven activations (IPC, hotkeys,
	// systray). Internal refreshes (repeat re-activation, space/screen change,
	// cycle) bypass them and call the activate* helpers directly with a nil
	// onExit to preserve the stored steps. An omitted --on-exit on a fresh
	// external command must clear any steps left over from a prior activation
	// of the same mode rather than inheriting them, so a later completed action
	// does not run a stale command. A nil slice reaching those helpers means
	// "preserve". The non-nil empty slice substituted here means "clear", and it
	// is a no-op at dispatch time.
	if activation.OnExit == nil {
		activation.OnExit = []string{}
	}

	h.advanceCycles(&activation, modeImpl)

	modeImpl.Activate(activation)
}

// advanceCycles picks which entry of a --strategy or --capture-scope cycle
// list this activation uses. Parsing already chose the first entry, and that
// is kept when the mode is being entered. When the mode is already open, the
// entry after the value in use replaces it.
//
// It runs here rather than in the modes because only a user-driven activation
// advances a cycle. The internal refreshes bypass ActivateMode and carry no list.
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

// cycleOnLastEntry reports whether the open session is on the last entry of
// the activation's cycle list, which is where --toggle exits rather than
// advancing. An activation without a list counts as on its last entry, so a
// plain --toggle exits on the second press.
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

// UpdateConfig updates the handler with new configuration. Overlay appearance
// is not part of it. The overlay resolves its own Style and the handler reads
// the result.
func (h *Handler) UpdateConfig(config *configpkg.Config) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.config = config

	h.updateComponentConfigs(config)

	// A declared mode the new configuration no longer declares has no keymap
	// to settle and no way out but this one, so the session ends here rather
	// than leaving the keyboard captured by a mode that answers nothing.
	if h.appState.CurrentMode() == domain.ModeCustom {
		name := h.appState.CustomModeName()
		if _, declared := config.Modes[name]; !declared {
			h.logger.Info("Custom mode exited: the reloaded configuration no longer declares it",
				zap.String("mode", name))
			h.exitMode()
		}
	}

	// Replacing the configuration replaces what is bound, and settling it here
	// rather than on the next keystroke is what keeps the keystroke path unable
	// to ask the platform anything (ADR 0005).
	h.settledKeymap()

	h.syncModifierPassthrough(h.appState.CurrentMode())
}

// updateComponentConfigs rebuilds the domain state the mode components derive
// from configuration. Overlay appearance is not here. It reaches the render
// components through the overlay's own Style notification.
//
// It runs here rather than on the app's reconfigure path because the state it
// rebuilds is the state a keystroke reads. The grid manager is the one that
// matters and it carries no lock of its own. The handler assigns it on
// activation and reads it on every key, both under `h.mu`, so a reload writing
// it from the app layer was a plain data race on live mode state (#1277).
func (h *handlerState) updateComponentConfigs(config *configpkg.Config) {
	if h.grid != nil {
		h.grid.UpdateConfig(config, h.logger)
	}

	if h.scroll != nil {
		h.scroll.UpdateConfig(config, h.logger)
	}
}

// setScreenBounds records the active screen bounds used for overlay coordinate
// conversion and names that display to the overlay. The grid, recursive-grid
// and hint surfaces are drawn in screen-local coordinates (origin 0,0), so a
// backend whose surface spans the whole desktop needs the screen to place that
// content on the right monitor. Where each screen owns a window, it is
// ignored.
func (h *handlerState) setScreenBounds(bounds image.Rectangle) {
	h.screenBounds = bounds

	if h.overlayPort != nil {
		h.overlayPort.SetActiveScreen(bounds)
	}
}

// screenScale is the display scale of bounds, 1 wherever the platform cannot
// say. Sizes a user perceives, grid cells among them, are multiplied by it
// before being laid out in the pixels bounds is measured in.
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

// stopHeldRepeat cancels any running held-key repeat goroutine.
func (h *handlerState) stopHeldRepeat() {
	if h.heldRepeatingCancel != nil {
		h.heldRepeatingCancel()
		h.heldRepeatingCancel = nil
	}

	h.heldRepeatingKey = ""
}
