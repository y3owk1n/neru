package app

import (
	"context"
	"io"
	"sync"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/app/components"
	"github.com/y3owk1n/neru/internal/app/heldmotion"
	"github.com/y3owk1n/neru/internal/app/ipcctrl"
	"github.com/y3owk1n/neru/internal/app/keybinding"
	"github.com/y3owk1n/neru/internal/app/modes"
	"github.com/y3owk1n/neru/internal/app/sequence"
	"github.com/y3owk1n/neru/internal/app/services"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/config/loader"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/event"
	"github.com/y3owk1n/neru/internal/domain/state"
	"github.com/y3owk1n/neru/internal/ports"
)

// Mode is the current mode of the application.
type Mode = domain.Mode

// Mode constants from domain package.
const (
	ModeIdle   = domain.ModeIdle
	ModeHints  = domain.ModeHints
	ModeGrid   = domain.ModeGrid
	ModeScroll = domain.ModeScroll
)

// SystrayComponent is the interface for systray functionality.
type SystrayComponent interface {
	OnReady()
	OnExit()
	Close()
	// ConfigChanged tells the menu that a new configuration was applied, so it
	// can update the mode items. It never blocks.
	ConfigChanged()
}

// App is the main application instance containing all state and dependencies.
type App struct {
	ctx    context.Context //nolint:containedctx // Root context for all App operations
	cancel context.CancelFunc
	// linesHelper is the hidden command the vision adapter reads text lines
	// accurately with, in a process of its own.
	linesHelper string
	config      *config.Config
	// writtenConfig is config before the loader settled its derived values,
	// handed to the config service so a later `neru config set` derives from
	// what the user wrote rather than from what was derived for them.
	writtenConfig *config.Config
	// configWarnings are what the launch-time load found wrong but loadable,
	// logged once the logger exists (WithConfigWarnings).
	configWarnings []string
	ConfigPath     string
	logger         *zap.Logger

	systemPort    ports.SystemPort
	motion        *heldmotion.Controller
	accessibility ports.AccessibilityPort
	vision        ports.VisionPort

	appState    *state.AppState
	cursorState *state.CursorState
	// events carries every lifecycle event the daemon raises (Events).
	events *event.Bus
	// hookRunner runs the [hooks] steps for those events (hooks.go).
	hookRunner *hookRunner

	// Core services
	//
	// overlayManager is the backend the composition root built the port over.
	// Only the composition root names it, with construction in phase 1, the port
	// in phase 3 and its render components in phase 4. Everything the running
	// app says to the overlay goes through overlayPort instead.
	overlayManager OverlayManager
	// overlayPort is the one contract the app has with the overlay: frames for
	// transitions, calls for updates, and the configuration and theme changes
	// the overlay resolves its own Styles from (ADR 0003).
	overlayPort   ports.OverlayPort
	hotkeyManager HotkeyService
	hotkeys       *keybinding.Binder
	eventTap      ports.EventTapPort
	keyFeed       ports.KeyFeedPort
	mouse         ports.MousePort
	clipboard     ports.ClipboardPort
	systrayPort   ports.SystrayPort
	ipcServer     ports.IPCPort
	appWatcher    Watcher

	modes *modes.Handler

	// sequenceExecutor runs action sequences. It is built during initialization
	// from the App's own components. See newSequenceExecutor.
	sequenceExecutor *sequence.Executor

	// axClient is stored so it can be closed during Cleanup.
	// On Linux this resets AT-SPI accessibility status and releases the
	// D-Bus connection. On other platforms it is a no-op.
	axClient io.Closer

	// Control channels
	stopChan    chan struct{}
	stopOnce    sync.Once
	cleanupOnce sync.Once

	// configMu serializes access to config-dependent component state between
	// concurrent writers (theme change observer, IPC config reload, systray reload).
	configMu sync.RWMutex

	// configApplyMu is held by `config set` and reload from reading the new
	// config until every reader has it. Two commands arriving together then
	// apply one after the other, and the later one wins. They take it after
	// the active mode has exited, since an on-exit step may itself change the
	// config.
	configApplyMu sync.Mutex

	// enabledMu orders a pause or resume with its effects on the mode handler
	// and the hotkey binder, so a stop racing a start cannot exit a mode the
	// start allowed. It is taken before modes.Handler's lock and never under it.
	enabledMu sync.Mutex

	// primingMu guards primingCancel, which stops the accessibility priming
	// the last application activation started.
	primingMu     sync.Mutex
	primingCancel context.CancelFunc

	// Services
	hintService   *services.HintService
	gridService   *services.GridService
	actionService *services.ActionService
	scrollService *services.ScrollService
	// indicators owns one service per indicator: mode, sticky modifiers,
	// virtual pointer.
	indicators    indicatorServices
	configService *loader.Service

	// Feature components
	hintsComponent         *components.HintsComponent
	gridComponent          *components.GridComponent
	scrollComponent        *components.ScrollComponent
	recursiveGridComponent *components.RecursiveGridComponent
	bisectComponent        *components.BisectComponent
	systrayComponent       SystrayComponent

	// Lifecycle management
	gcCancel         context.CancelFunc
	gcAggressiveMode bool

	// Per-instance observer teardown and hooks, assigned by the platform
	// setup functions and consumed by the shared entry points in
	// observers.go. Closures keep platform types off this struct.
	//
	// observerMu guards the three. Run assigns them after the IPC server is
	// already accepting a reload, and the reload path reads postReloadVerify.
	observerMu        sync.Mutex
	themeObserverStop func()
	sleepObserverStop func()
	postReloadVerify  func()

	// livenessDone closes when the liveness watcher has returned, and liveness
	// is what its last check found.
	livenessDone chan struct{}
	livenessMu   sync.Mutex
	liveness     livenessState

	// State subscriptions
	screenShareSubscriptionID uint64

	ipcController *ipcctrl.Controller
}
