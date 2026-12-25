package modes

import (
	"context"
	"image"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	hintscomponent "github.com/y3owk1n/neru/v2/internal/app/components/hints"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	domainhint "github.com/y3owk1n/neru/v2/internal/domain/hint"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	"github.com/y3owk1n/neru/v2/internal/ports"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

// newHintSearchTestHandler builds a handler in hints mode with one hint found,
// over overlayPort.
func newHintSearchTestHandler(t *testing.T, overlayPort ports.OverlayPort) *Handler {
	t.Helper()

	appState := state.NewAppState()
	appState.SetMode(domain.ModeHints)

	handler := newHandlerWithState(handlerState{
		ctx:      context.Background(),
		logger:   zap.NewNop(),
		appState: appState,
		hints: &components.HintsComponent{
			Context: &hintscomponent.Context{},
		},
		overlayPort: overlayPort,
		modes:       map[domain.Mode]Mode{},
	})

	elem, elemErr := element.NewElement("search", image.Rect(0, 0, 20, 20), element.RoleButton)
	if elemErr != nil {
		t.Fatalf("NewElement() error = %v", elemErr)
	}

	handler.mu.Lock()
	defer handler.mu.Unlock()

	handler.hints.Context.SetManager(domainhint.NewManager(handler.logger, &handler.mu))

	setErr := handler.hints.Context.SetHints(
		domainhint.NewCollection([]*domainhint.Interface{mustNewModeHint("AA", elem)}),
	)
	if setErr != nil {
		t.Fatalf("SetHints() error = %v", setErr)
	}

	return handler
}

// On Linux and Windows the search box is on the labels' surface, and a label
// redraw clears it.
func TestHintsModeRefreshForThemeChange_SearchBox(t *testing.T) {
	t.Parallel()

	searchDraws := 0
	overlayPort := &portmocks.MockOverlayPort{
		DrawHintSearchFunc: func(ports.HintSearch) error {
			searchDraws++

			return nil
		},
	}

	handler := newHintSearchTestHandler(t, overlayPort)
	mode := &HintsMode{handler: &handler.handlerState}

	handler.mu.Lock()
	defer handler.mu.Unlock()

	if !mode.RefreshForThemeChange() {
		t.Fatal("RefreshForThemeChange() = false with hints on screen")
	}

	if searchDraws != 0 {
		t.Errorf("the search box was drawn %d times with no search open, want 0", searchDraws)
	}

	handler.hints.Context.SetSearchActive(true)

	if !mode.RefreshForThemeChange() {
		t.Fatal("RefreshForThemeChange() = false with hints on screen")
	}

	if searchDraws != 1 {
		t.Errorf(
			"the search box was drawn %d times after a theme change, want 1: "+
				"the label redraw cleared it",
			searchDraws,
		)
	}
}

func TestHandleSearchInputKey_Shift(t *testing.T) {
	t.Parallel()

	overlayPort := &portmocks.MockOverlayPort{}

	handler := newHintSearchTestHandler(t, overlayPort)

	handler.mu.Lock()
	defer handler.mu.Unlock()

	err := handler.startHintSearch(false)
	if err != nil {
		t.Fatalf("startHintSearch() error = %v", err)
	}

	for _, key := range []string{"Shift+c", "a", "Shift+Space", "shift+b", "Shift+1", "Shift+1", "Shift+Delete"} {
		handler.handleSearchInputKey(key)
	}

	if got := handler.hints.Context.SearchQuery(); got != "Ca B!" {
		t.Errorf("query = %q, want %q", got, "Ca B!")
	}

	handler.handleSearchInputKey("Shift+Escape")

	if handler.hints.Context.SearchActive() {
		t.Error("Shift+Escape left the search open")
	}
}

// A tap that sends the typed character types the layout's own symbol.
// German Shift+7 is "/", where the US table says "&".
func TestHandleTypedKeyPress_HintSearch(t *testing.T) {
	t.Parallel()

	handler := newHintSearchTestHandler(t, &portmocks.MockOverlayPort{})

	handler.mu.Lock()
	err := handler.startHintSearch(false)
	handler.mu.Unlock()

	if err != nil {
		t.Fatalf("startHintSearch() error = %v", err)
	}

	handler.HandleTypedKeyPress("Shift+7", "/")
	handler.HandleKeyPress("Shift+7")

	handler.mu.Lock()
	defer handler.mu.Unlock()

	if got := handler.hints.Context.SearchQuery(); got != "/&" {
		t.Errorf("query = %q, want %q", got, "/&")
	}
}
