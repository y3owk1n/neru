package modes

import (
	domainHint "github.com/y3owk1n/neru/v2/internal/domain/hint"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// drawHints is the hint manager's update callback. It runs on activation, on
// each narrowing keystroke and on reset. The first draw of an activation shows
// the overlay, later ones redraw it. Caller must hold h.mu (the manager calls
// it synchronously from SetHints, Reset, HandleInput and HandleBackspace).
func (h *handlerState) drawHints(filteredHints []*domainHint.Interface) {
	if h.overlayPort == nil {
		return
	}

	frame := ports.HintsFrame{
		Screen: h.screenBounds,
		Hints:  filteredHints,
	}

	if h.hintsFrameOnScreen {
		h.redrawFrame(frame, "update hints overlay")

		return
	}

	h.showFrame(frame, "show hints overlay")

	// Shown even if the backend had no surface, so the next draw is a redraw.
	h.hintsFrameOnScreen = true
}
