package modes

import (
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

// No components are wired, so routing the key anywhere panics.
func TestScrollMode_HandleKey_DoesNothing(t *testing.T) {
	appState := state.NewAppState()
	appState.SetMode(domain.ModeScroll)

	handler := newHandlerWithState(handlerState{
		appState: appState,
		logger:   zap.NewNop(),
	})
	handler.modes = map[domain.Mode]Mode{
		domain.ModeScroll: NewScrollMode(&handler.handlerState),
	}

	handler.handleModeSpecificKey("x")

	if got := appState.CurrentMode(); got != domain.ModeScroll {
		t.Fatalf("mode after an unbound key = %v, want %v", got, domain.ModeScroll)
	}
}
