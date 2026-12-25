package modes

import (
	"slices"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/state"
	"github.com/y3owk1n/neru/v2/internal/ports"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

// cursorHidingSystem is a SystemPort that can hide the cursor and records
// each call.
type cursorHidingSystem struct {
	portmocks.MockSystemPort

	calls []string
}

var _ ports.SystemCursorHider = (*cursorHidingSystem)(nil)

func (s *cursorHidingSystem) HideSystemCursor()   { s.calls = append(s.calls, "hide") }
func (s *cursorHidingSystem) ShowSystemCursor()   { s.calls = append(s.calls, "show") }
func (s *cursorHidingSystem) RehideSystemCursor() { s.calls = append(s.calls, "rehide") }

func TestHandler_HideSystemCursor(t *testing.T) {
	system := &cursorHidingSystem{}
	handler := newHandlerWithState(handlerState{system: system, appState: state.NewAppState()})

	if !handler.CursorVisibilitySupported() {
		t.Fatal("CursorVisibilitySupported() = false on a system that can hide the cursor")
	}

	handler.HideSystemCursor()
	handler.HideSystemCursor()
	handler.rehideSystemCursor()
	handler.ShowSystemCursor()
	handler.ShowSystemCursor()

	want := []string{"hide", "rehide", "show"}
	if !slices.Equal(system.calls, want) {
		t.Fatalf("system cursor calls = %v, want %v", system.calls, want)
	}
}

func TestHandler_CursorVisibilityNoHider(t *testing.T) {
	handler := newHandlerWithState(handlerState{system: &portmocks.MockSystemPort{}})

	if handler.CursorVisibilitySupported() {
		t.Fatal("CursorVisibilitySupported() = true on a system that cannot hide the cursor")
	}
}
