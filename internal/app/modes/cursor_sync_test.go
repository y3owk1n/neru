package modes

import (
	"context"
	"image"
	"sync"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	gridcomponent "github.com/y3owk1n/neru/v2/internal/app/components/grid"
	"github.com/y3owk1n/neru/v2/internal/app/components/scroll"
	"github.com/y3owk1n/neru/v2/internal/app/services"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	"github.com/y3owk1n/neru/v2/internal/ports"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

// syncOrderSystem is a SystemPort and ports.CursorSynchronizer that records the
// order of cursor syncs and ScreenBounds reads. On Wayland ScreenBounds reads
// a cursor cache that the sync refreshes (#1279).
type syncOrderSystem struct {
	portmocks.MockSystemPort

	mu     sync.Mutex
	events []string
}

var _ ports.CursorSynchronizer = (*syncOrderSystem)(nil)

const (
	eventCursorSync   = "sync"
	eventScreenBounds = "screenBounds"
)

func (s *syncOrderSystem) SyncCursorPosition(context.Context) error {
	s.record(eventCursorSync)

	return nil
}

// record appends an event under the fixture's lock. The race test calls it
// from three goroutines.
func (s *syncOrderSystem) record(event string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.events = append(s.events, event)
}

// recorded returns a copy of the events seen so far.
func (s *syncOrderSystem) recorded() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]string(nil), s.events...)
}

// newSyncOrderSystem builds the recording system over two monitors, so
// activation and move_monitor can both resolve a screen.
func newSyncOrderSystem() *syncOrderSystem {
	system := &syncOrderSystem{}
	screens := map[string]image.Rectangle{
		"A": image.Rect(0, 0, 1920, 1080),
		"B": image.Rect(0, 1080, 1920, 2160),
	}

	system.ScreenBoundsFunc = func(context.Context) (image.Rectangle, error) {
		system.record(eventScreenBounds)

		return screens["A"], nil
	}
	system.ScreensFunc = func(context.Context) ([]ports.Screen, error) {
		return []ports.Screen{
			{Name: "A", Bounds: screens["A"]},
			{Name: "B", Bounds: screens["B"]},
		}, nil
	}

	return system
}

// syncOrderConfig enables both grid modes with enough layout to build.
func syncOrderConfig() *config.Config {
	return &config.Config{
		Grid: config.GridConfig{
			Enabled:    true,
			Characters: screenChangeGridCharacters,
			Hotkeys:    map[string]config.StringOrStringArray{},
		},
		RecursiveGrid: config.RecursiveGridConfig{
			Enabled:  true,
			Keys:     screenChangeGridCharacters,
			GridRows: 2,
			GridCols: 2,
			Hotkeys:  map[string]config.StringOrStringArray{},
		},
	}
}

// newSyncOrderHandler builds a handler wired for a full grid or
// recursive-grid activation against the recording system.
func newSyncOrderHandler(system *syncOrderSystem) *Handler {
	handler := newHandlerWithState(handlerState{
		ctx:           context.Background(),
		logger:        zap.NewNop(),
		config:        syncOrderConfig(),
		appState:      state.NewAppState(),
		cursorState:   state.NewCursorState(),
		modifierState: state.NewModifierState(),
		system:        system,
		overlayPort:   &portmocks.MockOverlayPort{},
		actionService: services.NewActionService(
			&portmocks.MockAccessibilityPort{},
			&portmocks.MockMousePort{},
			&portmocks.MockOverlayPort{},
			system,
			zap.NewNop(),
		),
		grid:   &components.GridComponent{Context: &gridcomponent.Context{}},
		scroll: &components.ScrollComponent{Context: &scroll.Context{}},
	})

	// Grid stores its instance through a cell the component factory wires, so
	// give the test context one. Recursive grid initializes itself on activation.
	gridInstance := new(*domainGrid.Grid)
	handler.grid.Context.SetGridInstance(gridInstance)

	return handler
}

// assertSyncBeforeScreenBounds fails unless the cursor sync happened, a
// ScreenBounds read happened, and every read came after the sync.
func assertSyncBeforeScreenBounds(t *testing.T, events []string) {
	t.Helper()

	syncIndex, boundsIndex := -1, -1

	for index, event := range events {
		if event == eventCursorSync && syncIndex == -1 {
			syncIndex = index
		}

		if event == eventScreenBounds && boundsIndex == -1 {
			boundsIndex = index
		}
	}

	if syncIndex == -1 {
		t.Fatalf("the cursor cache was never synced; events = %v", events)
	}

	if boundsIndex == -1 {
		t.Fatalf("ScreenBounds was never read; events = %v", events)
	}

	if boundsIndex < syncIndex {
		t.Fatalf(
			"ScreenBounds was read before the cursor sync, so monitor selection "+
				"used the stale cache; events = %v",
			events,
		)
	}
}

func TestActivateMode_GridCursorSync(t *testing.T) {
	system := newSyncOrderSystem()
	handler := newSyncOrderHandler(system)

	handler.ActivateMode(modecmd.Activation{Mode: domain.ModeGrid})

	if got := handler.appState.CurrentMode(); got != domain.ModeGrid {
		t.Fatalf("mode after activation = %v, want grid", got)
	}

	assertSyncBeforeScreenBounds(t, system.recorded())
}

func TestActivateMode_RecursiveCursorSync(t *testing.T) {
	system := newSyncOrderSystem()
	handler := newSyncOrderHandler(system)

	handler.ActivateMode(modecmd.Activation{Mode: domain.ModeRecursiveGrid})

	if got := handler.appState.CurrentMode(); got != domain.ModeRecursiveGrid {
		t.Fatalf("mode after activation = %v, want recursive-grid", got)
	}

	assertSyncBeforeScreenBounds(t, system.recorded())
}

func TestMoveMonitor_CursorSync(t *testing.T) {
	system := newSyncOrderSystem()
	handler := newSyncOrderHandler(system)

	err := handler.MoveMonitor(context.Background(), MonitorDirectionNext)
	if err != nil {
		t.Fatalf("MoveMonitor() error = %v", err)
	}

	assertSyncBeforeScreenBounds(t, system.recorded())
}

func TestMoveMonitorByName_CursorSync(t *testing.T) {
	system := newSyncOrderSystem()
	handler := newSyncOrderHandler(system)

	err := handler.MoveMonitorByName(context.Background(), "B")
	if err != nil {
		t.Fatalf("MoveMonitorByName() error = %v", err)
	}

	assertSyncBeforeScreenBounds(t, system.recorded())
}

// MoveMonitor syncs holding only moveMonitorMu. Under -race this fails if the
// sync reads h.config or a mode component.
func TestMoveMonitor_SyncRace(t *testing.T) {
	system := newSyncOrderSystem()
	handler := newSyncOrderHandler(system)

	const rounds = 100

	start := make(chan struct{})

	var waitGroup sync.WaitGroup

	waitGroup.Go(func() {
		<-start

		for range rounds {
			handler.ActivateMode(modecmd.Activation{Mode: domain.ModeGrid})
			handler.ExitMode()
		}
	})

	waitGroup.Go(func() {
		<-start

		for range rounds {
			handler.UpdateConfig(syncOrderConfig())
		}
	})

	waitGroup.Go(func() {
		<-start

		for range rounds {
			// Only the unlocked sync's race behavior matters here.
			_ = handler.MoveMonitor(context.Background(), MonitorDirectionNext)
		}
	})

	close(start)
	waitGroup.Wait()

	// The activation loop ends with an exit, so the handler ends idle. Both
	// racing entry points must have called the sync.
	if got := handler.appState.CurrentMode(); got != domain.ModeIdle {
		t.Fatalf("mode after the last exit = %v, want idle", got)
	}

	syncs := 0

	for _, event := range system.recorded() {
		if event == eventCursorSync {
			syncs++
		}
	}

	if syncs < rounds {
		t.Fatalf(
			"saw %d cursor syncs across %d activations and %d monitor moves, want at least %d",
			syncs, rounds, rounds, rounds,
		)
	}
}
