package modes

import (
	"context"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	"github.com/y3owk1n/neru/v2/internal/app/components/scroll"
	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

func TestPerformCommonCleanup_StickyFirst(t *testing.T) {
	t.Parallel()

	appState := state.NewAppState()
	appState.SetMode(domain.ModeHints)

	var callOrder []string

	eventTap := &portmocks.MockEventTapPort{
		OnCall: func(label string) {
			if strings.HasSuffix(label, "_down") {
				t.Errorf("unexpected modifier down (%s) during cleanup", label)

				return
			}

			callOrder = append(callOrder, label)
		},
	}

	handler := newHandlerWithState(handlerState{
		logger:        zap.NewNop(),
		config:        &configpkg.Config{},
		appState:      appState,
		modifierState: state.NewModifierState(),
		eventTap:      eventTap,
	})

	handler.modifierState.Toggle(action.ModCtrl)
	handler.performCommonCleanup(false)

	if len(callOrder) < 2 {
		t.Fatalf("expected modifier release and disable callbacks, got %v", callOrder)
	}

	if callOrder[0] != keyPartCtrl || callOrder[1] != "disable" {
		t.Fatalf("cleanup order = %v, want [ctrl disable ...]", callOrder)
	}

	if got := handler.modifierState.Current(); got != 0 {
		t.Fatalf("modifierState.Current() = %v, want 0", got)
	}
}

func TestPerformCommonCleanup_ClearsFrame(t *testing.T) {
	t.Parallel()

	appState := state.NewAppState()
	appState.SetMode(domain.ModeHints)

	cleared := 0
	overlayPort := &portmocks.MockOverlayPort{
		ClearFrameFunc: func(ctx context.Context) error {
			ctxErr := ctx.Err()
			if ctxErr != nil {
				return ctxErr
			}

			cleared++

			return nil
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	handler := newHandlerWithState(handlerState{
		ctx:           ctx,
		logger:        zap.NewNop(),
		config:        &configpkg.Config{},
		appState:      appState,
		modifierState: state.NewModifierState(),
		overlayPort:   overlayPort,
	})

	handler.performCommonCleanup(false)

	if cleared == 0 {
		t.Fatal("the frame was never cleared: teardown honored the canceled context")
	}
}

func TestExitModeForTransition_Keyboard(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name        string
		exit        func(*Handler)
		wantEnabled bool
	}{
		{"exitMode", func(h *Handler) { h.exitMode() }, false},
		{"exitModeForTransition", func(h *Handler) { _ = h.exitModeForTransition() }, true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			appState := state.NewAppState()
			// Monitor select has the lightest teardown. The exit is the same for every
			// mode.
			appState.SetMode(domain.ModeMonitorSelect)

			eventTap := &portmocks.MockEventTapPort{}
			_ = eventTap.Enable(context.Background())

			handler := newHandlerWithState(handlerState{
				ctx:           context.Background(),
				logger:        zap.NewNop(),
				config:        &configpkg.Config{},
				appState:      appState,
				modifierState: state.NewModifierState(),
				cursorState:   state.NewCursorState(),
				scroll:        &components.ScrollComponent{Context: &scroll.Context{}},
				eventTap:      eventTap,
			})

			testCase.exit(handler)

			if got := handler.appState.CurrentMode(); got != domain.ModeIdle {
				t.Fatalf("CurrentMode() = %v after the exit, want idle", got)
			}

			if got := eventTap.IsEnabled(); got != testCase.wantEnabled {
				t.Errorf(
					"event tap enabled = %v after %s, want %v",
					got,
					testCase.name,
					testCase.wantEnabled,
				)
			}
		})
	}
}

func TestReleaseKeyboardIfNoModeEntered(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name        string
		landedIn    domain.Mode
		wantEnabled bool
	}{
		{"activation gave up", domain.ModeIdle, false},
		{"activation landed", domain.ModeGrid, true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			appState := state.NewAppState()
			appState.SetMode(testCase.landedIn)

			eventTap := &portmocks.MockEventTapPort{}
			_ = eventTap.Enable(context.Background())

			handler := newHandlerWithState(handlerState{
				ctx:      context.Background(),
				logger:   zap.NewNop(),
				config:   &configpkg.Config{},
				appState: appState,
				eventTap: eventTap,
			})

			handler.releaseKeyboardIfNoModeEntered()

			if got := eventTap.IsEnabled(); got != testCase.wantEnabled {
				t.Errorf("event tap enabled = %v, want %v", got, testCase.wantEnabled)
			}
		})
	}
}
