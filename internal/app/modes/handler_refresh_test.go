package modes

import (
	"context"
	"image"
	"sync"
	"sync/atomic"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	gridcomponent "github.com/y3owk1n/neru/v2/internal/app/components/grid"
	hintscomponent "github.com/y3owk1n/neru/v2/internal/app/components/hints"
	"github.com/y3owk1n/neru/v2/internal/app/components/scroll"
	"github.com/y3owk1n/neru/v2/internal/app/services"
	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	domainHint "github.com/y3owk1n/neru/v2/internal/domain/hint"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

// newThemeChangeHintsHandler builds a handler in hints mode with a collection
// on screen. A theme refresh redraws the labels in new colors without
// regenerating them.
func newThemeChangeHintsHandler(overlay *portmocks.MockOverlayPort) *Handler {
	handler := newHandlerWithState(handlerState{
		ctx:           context.Background(),
		logger:        zap.NewNop(),
		config:        &configpkg.Config{Hints: configpkg.HintsConfig{Enabled: true}},
		appState:      state.NewAppState(),
		cursorState:   state.NewCursorState(),
		modifierState: state.NewModifierState(),
		hints:         &components.HintsComponent{Context: &hintscomponent.Context{}},
		scroll:        &components.ScrollComponent{Context: &scroll.Context{}},
		overlayPort:   overlay,
	})

	handler.appState.SetMode(domain.ModeHints)

	_ = handler.hints.Context.SetHints(domainHint.NewCollection(nil))

	return handler
}

// TestRefreshActiveModeForThemeChange_Lock needs
// -race to catch a read outside h.mu.
func TestRefreshActiveModeForThemeChange_Lock(t *testing.T) {
	var redraws atomic.Int64

	handler := newThemeChangeHintsHandler(&portmocks.MockOverlayPort{})

	// The loops below may never overlap, so first check a refresh gets through.
	if !handler.RefreshActiveModeForThemeChange() {
		t.Fatal("a theme refresh did not reach an open hints session")
	}

	const rounds = 200

	start := make(chan struct{})
	done := make(chan struct{})

	var waitGroup sync.WaitGroup

	waitGroup.Go(func() {
		<-start

		defer close(done)

		for range rounds {
			// Re-enter hints so the next exit has a session to tear down. The exit resets
			// the collection the refresh reads.
			handler.mu.Lock()
			handler.appState.SetMode(domain.ModeHints)
			_ = handler.hints.Context.SetHints(domainHint.NewCollection(nil))
			handler.mu.Unlock()

			handler.ExitMode()
		}
	})

	// Refresh until the enter/exit loop finishes. Under -race the exit side is
	// the slower one.
	waitGroup.Go(func() {
		<-start

		for {
			select {
			case <-done:
				return
			default:
			}

			if handler.RefreshActiveModeForThemeChange() {
				redraws.Add(1)
			}
		}
	})

	close(start)
	waitGroup.Wait()

	t.Logf("%d of the concurrent refreshes found a session open", redraws.Load())

	if got := handler.appState.CurrentMode(); got != domain.ModeIdle {
		t.Fatalf("mode after the last exit = %v, want idle", got)
	}
}

func TestRefreshActiveModeForThemeChange_Idle(t *testing.T) {
	overlay := &portmocks.MockOverlayPort{}

	handler := newHandlerWithState(handlerState{
		ctx:         context.Background(),
		logger:      zap.NewNop(),
		appState:    state.NewAppState(),
		overlayPort: overlay,
	})

	if handler.RefreshActiveModeForThemeChange() {
		t.Error("an idle theme change reported a redraw")
	}

	if got := overlay.Frames(); len(got) != 0 {
		t.Fatalf("an idle theme change put %d frame(s) on screen, want none", len(got))
	}
}

// Fixture values for screen-change refresh tests.
const (
	// screenChangeFilterRole is a role a hint session was activated with. A mode
	// exit resets it.
	screenChangeFilterRole = "button"

	// screenChangeGridCharacters labels the cells of a rebuilt grid.
	screenChangeGridCharacters = "ABCD"
)

// newScreenChangeHintsHandler builds a handler in hints mode with what a full
// screen-change refresh reads.
func newScreenChangeHintsHandler(
	regenerations *atomic.Int64,
	overlay *portmocks.MockOverlayPort,
) *Handler {
	accessibility := &portmocks.MockAccessibilityPort{
		// Regenerating labels asks for focus first, so this counts refreshes that
		// reached the session.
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
		overlayPort:   overlay,
		hintService: services.NewHintService(
			accessibility,
			overlay,
			&portmocks.MockSystemPort{},
			nil,
			configpkg.HintsConfig{},
			zap.NewNop(),
			nil,
		),
	})

	handler.appState.SetMode(domain.ModeHints)
	handler.hints.Context.SetFilterRoles([]string{screenChangeFilterRole})

	return handler
}

// TestRefreshActiveModeForScreenChange_Lock
// needs -race to catch a read outside h.mu.
func TestRefreshActiveModeForScreenChange_Lock(t *testing.T) {
	var regenerations atomic.Int64

	handler := newScreenChangeHintsHandler(&regenerations, &portmocks.MockOverlayPort{})

	// The loops below may never overlap, so first check a refresh gets through.
	handler.RefreshActiveModeForScreenChange(context.Background())

	if regenerations.Load() == 0 {
		t.Fatal("a screen-change refresh did not reach an open hints session")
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
			// Re-enter hints so the next exit has a session to tear down. The exit resets
			// the session flags the refresh reads.
			handler.mu.Lock()
			handler.appState.SetMode(domain.ModeHints)
			handler.hints.Context.SetFilterRoles([]string{screenChangeFilterRole})
			handler.mu.Unlock()

			handler.ExitMode()
		}
	})

	// Refresh until the enter/exit loop finishes. Under -race the exit side is
	// the slower one.
	waitGroup.Go(func() {
		<-start

		for {
			select {
			case <-done:
				return
			default:
			}

			handler.RefreshActiveModeForScreenChange(context.Background())
		}
	})

	close(start)
	waitGroup.Wait()

	// Only logged. How many refreshes find a session open is up to the
	// scheduler, and asserting on it would be flaky.
	t.Logf("%d of the concurrent refreshes reached an open session", regenerations.Load())

	if got := handler.appState.CurrentMode(); got != domain.ModeIdle {
		t.Fatalf("mode after the last exit = %v, want idle", got)
	}
}

func TestRefreshActiveModeForScreenChange_ScrollDeclines(t *testing.T) {
	core, logs := observer.New(zap.DebugLevel)

	overlay := &portmocks.MockOverlayPort{}

	handler := newHandlerWithState(handlerState{
		ctx:         context.Background(),
		logger:      zap.New(core),
		appState:    state.NewAppState(),
		overlayPort: overlay,
	})

	handler.appState.SetMode(domain.ModeScroll)

	if !handler.RefreshActiveModeForScreenChange(context.Background()) {
		t.Error("a screen change in scroll mode left the overlay sized for the old display")
	}

	if got := overlay.Frames(); len(got) != 0 {
		t.Fatalf("a screen change in scroll mode put %d frame(s) on screen, want none", len(got))
	}

	declined := logs.FilterLevelExact(zap.DebugLevel).All()
	if len(declined) != 1 {
		t.Fatalf("a screen change in scroll mode logged %d debug entries, want 1", len(declined))
	}

	fields := declined[0].ContextMap()
	if got := fields["extension"]; got != string(extensionScreenRefresh) {
		t.Errorf("declined effect named extension %v, want %q", got, extensionScreenRefresh)
	}

	if got, want := fields["mode"], domain.ModeString(domain.ModeScroll); got != want {
		t.Errorf("declined effect named mode %v, want %q", got, want)
	}
}

func TestRefreshActiveModeForScreenChange_GridDisabled(t *testing.T) {
	for _, testCase := range []struct {
		name            string
		enabled         bool
		wantNeedsResize bool
		wantFrames      int
	}{
		{name: "grid enabled", enabled: true, wantNeedsResize: false, wantFrames: 1},
		{name: "grid disabled", enabled: false, wantNeedsResize: true, wantFrames: 0},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			overlay := &portmocks.MockOverlayPort{}

			// The rebuild writes through this pointer.
			var gridInstance *domainGrid.Grid

			gridContext := &gridcomponent.Context{}
			gridContext.SetGridInstance(&gridInstance)

			handler := newHandlerWithState(handlerState{
				ctx:      context.Background(),
				logger:   zap.NewNop(),
				appState: state.NewAppState(),
				config: &configpkg.Config{
					Grid: configpkg.GridConfig{
						Enabled:    testCase.enabled,
						Characters: screenChangeGridCharacters,
					},
				},
				grid:         &components.GridComponent{Context: gridContext},
				overlayPort:  overlay,
				screenBounds: image.Rect(0, 0, 100, 100),
			})

			handler.appState.SetMode(domain.ModeGrid)

			got := handler.RefreshActiveModeForScreenChange(context.Background())
			if got != testCase.wantNeedsResize {
				t.Errorf(
					"screen change reported the overlay needs a resize = %t, want %t",
					got, testCase.wantNeedsResize,
				)
			}

			if frames := overlay.Frames(); len(frames) != testCase.wantFrames {
				t.Fatalf(
					"screen change put %d frame(s) on screen, want %d",
					len(frames), testCase.wantFrames,
				)
			}
		})
	}
}

func TestRefreshActiveModeForThemeChange_ScrollDeclines(t *testing.T) {
	core, logs := observer.New(zap.DebugLevel)

	overlay := &portmocks.MockOverlayPort{}

	handler := newHandlerWithState(handlerState{
		ctx:         context.Background(),
		logger:      zap.New(core),
		appState:    state.NewAppState(),
		overlayPort: overlay,
	})

	handler.appState.SetMode(domain.ModeScroll)

	if handler.RefreshActiveModeForThemeChange() {
		t.Error("scroll mode reported a theme redraw")
	}

	if got := overlay.Frames(); len(got) != 0 {
		t.Fatalf("a theme change in scroll mode put %d frame(s) on screen, want none", len(got))
	}

	declined := logs.FilterLevelExact(zap.DebugLevel).All()
	if len(declined) != 1 {
		t.Fatalf("a theme change in scroll mode logged %d debug entries, want 1", len(declined))
	}

	fields := declined[0].ContextMap()
	if got := fields["extension"]; got != string(extensionThemeRefresh) {
		t.Errorf("declined effect named extension %v, want %q", got, extensionThemeRefresh)
	}

	if got, want := fields["mode"], domain.ModeString(domain.ModeScroll); got != want {
		t.Errorf("declined effect named mode %v, want %q", got, want)
	}
}
