package modes

import (
	"context"
	"testing"

	"go.uber.org/zap"
)

// newEventTapHandler builds the minimal Handler for the event tap helpers: a
// context and a logger.
func newEventTapHandler(t *testing.T) *Handler {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	return newHandlerWithState(handlerState{ctx: ctx, logger: zap.NewNop()})
}

// TestHandler_NilEventTap exists because the handler is built
// in startup phase 7 and the event tap arrives in phase 8.
func TestHandler_NilEventTap(t *testing.T) {
	t.Parallel()

	handler := newEventTapHandler(t)

	if handler.hasEventTap() {
		t.Error("hasEventTap() = true with no tap injected")
	}

	// None of these may panic.
	handler.enableEventTap()
	handler.disableEventTap()
	handler.setModifierPassthrough(true, []string{"Cmd+Q"})
	handler.setInterceptedModifierKeys([]string{"Cmd+W"})
	handler.setPassthroughCallback(func() {})
	handler.setStickyModifierToggle(true)
	handler.postModifierEvent("cmd", true)
}
