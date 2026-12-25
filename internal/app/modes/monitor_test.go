package modes

import (
	"context"
	"image"
	"sync"
	"sync/atomic"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	hintscomponent "github.com/y3owk1n/neru/v2/internal/app/components/hints"
	"github.com/y3owk1n/neru/v2/internal/app/components/scroll"
	"github.com/y3owk1n/neru/v2/internal/app/services"
	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

// targetDisplay is the display a monitor move goes to in these tests. It only
// has to differ from where the mode was.
var targetDisplay = image.Rect(1920, 0, 3840, 1080)

// monitorMoveFilterRole is the hint session's filter role. Exiting resets it,
// and a concurrent refresh reads it.
const monitorMoveFilterRole = "button"

// newMonitorMoveHintsHandler builds a handler in hints mode with what the
// monitor move refresh and a mode exit use.
func newMonitorMoveHintsHandler(regenerations *atomic.Int64) *Handler {
	accessibility := &portmocks.MockAccessibilityPort{
		// Regenerating labels asks what's focused first, so this counts
		// refreshes that reached the session.
		FocusedAppBundleIDFunc: func(context.Context) (string, error) {
			regenerations.Add(1)

			return "", nil
		},
	}

	handler := newHandlerWithState(handlerState{
		ctx:           context.Background(),
		logger:        zap.NewNop(),
		config:        &configpkg.Config{Hints: configpkg.HintsConfig{Enabled: true}},
		appState:      state.NewAppState(),
		cursorState:   state.NewCursorState(),
		modifierState: state.NewModifierState(),
		hints:         &components.HintsComponent{Context: &hintscomponent.Context{}},
		scroll:        &components.ScrollComponent{Context: &scroll.Context{}},
		hintService: services.NewHintService(
			accessibility,
			&portmocks.MockOverlayPort{},
			&portmocks.MockSystemPort{},
			nil,
			configpkg.HintsConfig{},
			zap.NewNop(),
			nil,
		),
	})

	handler.appState.SetMode(domain.ModeHints)
	handler.hints.Context.SetFilterRoles([]string{monitorMoveFilterRole})

	return handler
}

// Fails under -race. A move can race an exit because escape works during the warp.
func TestRefreshActiveModeForMonitorMove_Lock(t *testing.T) {
	var regenerations atomic.Int64

	handler := newMonitorMoveHintsHandler(&regenerations)

	// The loops below may never overlap, so check one refresh gets to the session.
	handler.refreshActiveModeForMonitorMove(context.Background(), targetDisplay)

	if regenerations.Load() == 0 {
		t.Fatal("a monitor-move refresh did not reach an open hints session")
	}

	regenerations.Store(0)

	const rounds = 200

	start := make(chan struct{})
	done := make(chan struct{})

	var waitGroup sync.WaitGroup

	waitGroup.Go(func() {
		<-start

		defer close(done)

		for range rounds {
			// Re-enter hints so the next exit has a session to tear down. The
			// exit resets the session flags the refresh reads.
			handler.mu.Lock()
			handler.appState.SetMode(domain.ModeHints)
			handler.hints.Context.SetFilterRoles([]string{monitorMoveFilterRole})
			handler.mu.Unlock()

			handler.ExitMode()
		}
	})

	// The refresher runs until the enter and exit loop stops. Under -race the
	// exit side is much slower.
	waitGroup.Go(func() {
		<-start

		for {
			select {
			case <-done:
				return
			default:
			}

			handler.refreshActiveModeForMonitorMove(context.Background(), targetDisplay)
		}
	})

	close(start)
	waitGroup.Wait()

	// The count depends on scheduling, so it's logged. Asserting it would be
	// flaky.
	t.Logf("%d of the concurrent refreshes reached an open session", regenerations.Load())

	if got := handler.appState.CurrentMode(); got != domain.ModeIdle {
		t.Fatalf("mode after the last exit = %v, want idle", got)
	}
}

func TestRefreshActiveModeForMonitorMove_Idle(t *testing.T) {
	overlay := &portmocks.MockOverlayPort{}

	handler := newHandlerWithState(handlerState{
		ctx:         context.Background(),
		logger:      zap.NewNop(),
		appState:    state.NewAppState(),
		overlayPort: overlay,
	})

	handler.refreshActiveModeForMonitorMove(context.Background(), targetDisplay)

	if got := overlay.Frames(); len(got) != 0 {
		t.Fatalf("an idle monitor move put %d frame(s) on screen, want none", len(got))
	}
}
