package modes

import (
	"context"
	"image"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	hintscomponent "github.com/y3owk1n/neru/v2/internal/app/components/hints"
	"github.com/y3owk1n/neru/v2/internal/app/components/scroll"
	"github.com/y3owk1n/neru/v2/internal/app/services"
	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/domain/hint"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

// The focused window stays on the old display after move_monitor.
func TestRefreshActiveModeForMonitorMove_TargetDisplay(t *testing.T) {
	focusedWindow := image.Rect(100, 100, 900, 700)
	target := image.Rect(1920, 0, 3840, 1080)

	tests := []struct {
		name     string
		strategy string
	}{
		{name: "vision", strategy: domain.StrategyVision},
		{name: "contour", strategy: domain.StrategyContour},
		{name: "segment", strategy: domain.StrategySegment},
	}

	// Vision keeps only the platform's clickable roles, and each platform names
	// a button differently.
	clickableRoles := configpkg.DefaultConfig().Hints.ClickableRolesForApp("")
	if len(clickableRoles) == 0 {
		t.Fatal("the default config resolves no clickable roles on this platform")
	}

	targetRole := element.Role(clickableRoles[0])

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var scanned []image.Rectangle

			// Each detector records the region it reads and finds one target in it.
			detect := func(bounds image.Rectangle) ([]*element.Element, error) {
				scanned = append(scanned, bounds)

				found, err := element.NewElement(
					"capture-target",
					image.Rect(bounds.Min.X+40, bounds.Min.Y+40, bounds.Min.X+100, bounds.Min.Y+70),
					targetRole,
				)
				if err != nil {
					return nil, err
				}

				return []*element.Element{found}, nil
			}

			vision := &portmocks.MockVisionPort{
				DetectElementsFunc: func(
					_ context.Context,
					bounds image.Rectangle,
					_ configpkg.HintsVisionConfig,
					_ bool,
				) ([]*element.Element, error) {
					return detect(bounds)
				},
				DetectContoursFunc: func(
					_ context.Context,
					bounds image.Rectangle,
					_ configpkg.HintsContourConfig,
				) ([]*element.Element, error) {
					return detect(bounds)
				},
				DetectSegmentsFunc: func(
					_ context.Context,
					bounds image.Rectangle,
					_ configpkg.HintsSegmentConfig,
				) ([]*element.Element, error) {
					return detect(bounds)
				},
			}

			handler := newDisplayScanHintsHandler(t, focusedWindow, target, vision)
			handler.hints.Context.SetStrategyOverride(testCase.strategy)

			handler.refreshActiveModeForMonitorMove(context.Background(), target)

			if len(scanned) != 1 || scanned[0] != target {
				t.Fatalf(
					"the monitor move scanned %v, want the display moved to %v",
					scanned,
					target,
				)
			}

			if got := handler.appState.CurrentMode(); got != domain.ModeHints {
				t.Errorf("mode after the monitor move = %v, want hints", got)
			}

			if got := handler.hints.Context.ActiveCaptureScope(); got != domain.CaptureScopeScreen {
				t.Errorf("active capture scope after the monitor move = %q, want %q",
					got, domain.CaptureScopeScreen)
			}
		})
	}
}

// newDisplayScanHintsHandler builds a hints mode handler with focusedWindow
// focused and the cursor on target, as a monitor move leaves it.
func newDisplayScanHintsHandler(
	t *testing.T,
	focusedWindow, target image.Rectangle,
	vision *portmocks.MockVisionPort,
) *Handler {
	t.Helper()

	system := &portmocks.MockSystemPort{
		FocusedWindowBoundsFunc: func(context.Context) (image.Rectangle, bool, error) {
			return focusedWindow, true, nil
		},
		ScreenBoundsFunc: func(context.Context) (image.Rectangle, error) {
			return target, nil
		},
	}

	generator, err := hint.NewAlphabetGenerator("asdf", hint.LabelDirectionNormal)
	if err != nil {
		t.Fatalf("NewAlphabetGenerator() error = %v", err)
	}

	cfg := configpkg.DefaultConfig()

	handler := newHandlerWithState(handlerState{
		ctx:           context.Background(),
		logger:        zap.NewNop(),
		overlayPort:   &portmocks.MockOverlayPort{},
		system:        system,
		config:        cfg,
		appState:      state.NewAppState(),
		cursorState:   state.NewCursorState(),
		modifierState: state.NewModifierState(),
		hints:         &components.HintsComponent{Context: &hintscomponent.Context{}},
		scroll:        &components.ScrollComponent{Context: &scroll.Context{}},
		hintService: services.NewHintService(
			&portmocks.MockAccessibilityPort{},
			&portmocks.MockOverlayPort{},
			system,
			generator,
			cfg.Hints,
			zap.NewNop(),
			vision,
		),
	})

	handler.appState.SetMode(domain.ModeHints)

	return handler
}
