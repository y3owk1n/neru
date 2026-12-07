package modes

import "go.uber.org/zap"

// newHandlerWithState builds a Handler around initial, wiring the outer back
// reference and the indicator services as NewHandler does.
func newHandlerWithState(initial handlerState) *Handler {
	// NewHandler guarantees a logger, so give test states one too.
	if initial.logger == nil {
		initial.logger = zap.NewNop()
	}

	// NewHandler gives every handler a focused app cell, so give test states one
	// that records what is published.
	if initial.focusedApp == nil {
		initial.focusedApp = &focusedAppCell{}
	}

	if initial.autoRefresh == nil {
		initial.autoRefresh = &hintAutoRefresh{}
	}

	handler := new(Handler)
	initial.outer = handler
	handler.handlerState = initial
	handler.autoRefresh.fire = handler.fireHintRefresh

	fillIndicatorServices(&handler.handlerState, zap.NewNop())

	// Use the mode map NewHandler builds, so tests reach the real mode
	// implementations. Caller-supplied stand-in modes are kept.
	if handler.modes == nil {
		handler.modes = newModes(&handler.handlerState)
	}

	return handler
}
