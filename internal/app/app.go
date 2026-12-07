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
	// ConfigChanged tells the menu a new config was applied so it can update
	// the mode items. Never blocks.
	ConfigChanged()
}

// App is the main application instance containing all state and dependencies.
type App struct {
	ctx    context.Context //nolint:containedctx // Root context for all App operations
	cancel context.CancelFunc
	// linesHelper is the hidden command the vision adapter runs as a separate
	// process to read text lines.
	linesHelper string
	config      *config.Config
	// writtenConfig is config before derived values were filled in, so a later
	// `neru config set` derives from what the user wrote.
	writtenConfig *config.Config
	// configWarnings are warnings from the launch load, logged once the logger
	// exists (WithConfigWarnings).
	configWarnings []string
	ConfigPath     string
	logger         *zap.Logger

	systemPort    ports.SystemPort
	motion        *heldmotion.Controller
	accessibility ports.AccessibilityPort
	vision        ports.VisionPort

	appState    *state.AppState
	cursorState *state.CursorState
	// events is the bus for the daemon's lifecycle events.
	events *event.Bus
	// hookRunner runs the [hooks] steps for those events.
	hookRunner *hookRunner

	// Core services
	//
	// overlayManager is the backend behind overlayPort. Only startup touches
	// it. Everything else goes through overlayPort.
	overlayManager OverlayManager
	// overlayPort is the app's only contract with the overlay. See ADR 0003.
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

	// sequenceExecutor runs action sequences. See newSequenceExecutor.
	sequenceExecutor *sequence.Executor

	// axClient is closed in Cleanup. On Linux that resets AT-SPI status and
	// drops the D-Bus connection. Elsewhere it's a no-op.
	axClient io.Closer

	// Control channels
	stopChan    chan struct{}
	stopOnce    sync.Once
	cleanupOnce sync.Once

	// configMu protects config-dependent component state from concurrent
	// writers (theme observer, IPC reload, systray reload).
	configMu sync.RWMutex

	// configApplyMu serializes `config set` and reload from read to apply, so
	// the later one wins. Taken after the active mode exits, since an on-exit
	// step may change the config.
	configApplyMu sync.Mutex

	// enabledMu serializes pause and resume with their effects on the mode
	// handler and hotkey binder. Take it before modes.Handler's lock, never
	// under it.
	enabledMu sync.Mutex

	// primingMu protects primingCancel, which stops the accessibility priming
	// started by the last app activation.
	primingMu     sync.Mutex
	primingCancel context.CancelFunc

	// Services
	hintService   *services.HintService
	gridService   *services.GridService
	actionService *services.ActionService
	scrollService *services.ScrollService
	// indicators holds one service each for mode, sticky modifiers and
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

	// Observer teardown funcs, set by platform setup and used by observers.go.
	// Closures keep platform types off this struct. observerMu protects them
	// because Run sets them after IPC is already serving.
	observerMu        sync.Mutex
	themeObserverStop func()
	sleepObserverStop func()

	// livenessDone closes when the liveness watcher returns. liveness is its
	// last result.
	livenessDone chan struct{}
	livenessMu   sync.Mutex
	liveness     livenessState

	// State subscriptions
	screenShareSubscriptionID uint64

	ipcController *ipcctrl.Controller
}
