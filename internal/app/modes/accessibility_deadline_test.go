package modes

// Every element walk under h.mu has a deadline because h.mu serializes key
// handling. These tests check the deadline the port receives at each call
// site. No timeout expires.

import (
	"context"
	"image"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	hintscomponent "github.com/y3owk1n/neru/v2/internal/app/components/hints"
	"github.com/y3owk1n/neru/v2/internal/app/components/scroll"
	"github.com/y3owk1n/neru/v2/internal/app/services"
	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	"github.com/y3owk1n/neru/v2/internal/ports"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

// capturedDeadline records the deadline on an accessibility call's context,
// if any. mu is needed because the walk runs on several goroutines.
type capturedDeadline struct {
	mu     sync.Mutex
	budget time.Duration
	bound  bool
	called bool
}

// capture records what ctx allows the call it was passed to.
func (c *capturedDeadline) capture(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.called = true

	deadline, ok := ctx.Deadline()
	c.bound = ok

	if ok {
		c.budget = time.Until(deadline)
	}
}

// assertBoundedBy fails unless the call had a deadline of at most want and
// close to want.
func (c *capturedDeadline) assertBoundedBy(t *testing.T, what string, want time.Duration) {
	t.Helper()

	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.called {
		t.Fatalf("%s never reached the accessibility port, so nothing was measured", what)
	}

	if !c.bound {
		t.Fatalf("%s ran with no deadline: a tree that never answers holds h.mu, "+
			"and with it every keystroke, for as long as it takes", what)
	}

	if c.budget > want {
		t.Errorf("%s was allowed %v, want at most %v", what, c.budget, want)
	}

	// A much shorter deadline came from elsewhere. The floor scales with the
	// budget so it still catches that on short budgets.
	if floor := want / 2; c.budget < floor {
		t.Errorf("%s was allowed only %v, want about %v", what, c.budget, want)
	}
}

// newBoundedWalkHintsHandler builds a handler in hints mode wired for hint
// regeneration, recording the deadline the walk got.
func newBoundedWalkHintsHandler(walk *capturedDeadline, cfg *configpkg.Config) *Handler {
	accessibility := &portmocks.MockAccessibilityPort{
		// The walk is the only call here that reads a deadline.
		ClickableElementsFunc: func(
			ctx context.Context,
			_ ports.ElementFilter,
		) ([]*element.Element, error) {
			walk.capture(ctx)

			return nil, nil
		},
	}

	handler := newHandlerWithState(handlerState{
		ctx:           context.Background(),
		logger:        zap.NewNop(),
		config:        cfg,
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

	return handler
}

// hintsEnabledConfig is the minimal config for hint regeneration.
func hintsEnabledConfig() *configpkg.Config {
	return &configpkg.Config{Hints: configpkg.HintsConfig{Enabled: true}}
}

func TestRefreshActiveModeForScreenChange_Deadline(t *testing.T) {
	var walk capturedDeadline

	handler := newBoundedWalkHintsHandler(&walk, hintsEnabledConfig())

	handler.RefreshActiveModeForScreenChange(context.Background())

	walk.assertBoundedBy(t, "the screen-change hint walk", HintTimeout)
}

func TestRefreshActiveModeForMonitorMove_Deadline(t *testing.T) {
	var walk capturedDeadline

	handler := newBoundedWalkHintsHandler(&walk, hintsEnabledConfig())

	handler.refreshActiveModeForMonitorMove(context.Background(), image.Rect(1920, 0, 3840, 1080))

	walk.assertBoundedBy(t, "the monitor-move hint walk", HintTimeout)
}
