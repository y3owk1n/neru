package modes

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

func TestHandler_ActivateWhenStopped(t *testing.T) {
	appState := state.NewAppState()
	appState.SetEnabled(false)

	handler := newHandlerWithState(handlerState{appState: appState})
	handler.modes = map[domain.Mode]Mode{
		domain.ModeScroll: NewScrollMode(&handler.handlerState),
		domain.ModeCustom: NewCustomMode(&handler.handlerState),
	}

	for _, mode := range []domain.Mode{domain.ModeScroll, domain.ModeCustom} {
		handler.ActivateMode(modecmd.Activation{Mode: mode, Name: "any"})

		if got := appState.CurrentMode(); got != domain.ModeIdle {
			t.Fatalf("after activating %s while stopped, mode = %s, want idle",
				domain.ModeString(mode), domain.ModeString(got))
		}
	}
}
