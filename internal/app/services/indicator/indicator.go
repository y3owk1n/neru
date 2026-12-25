package indicator

import (
	"context"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Base is the shared part of an indicator service: visibility, surface size and
// the cursor read. The embedding service adds what to draw.
//
// A nil overlay means a disabled indicator or a headless backend. Every method
// handles that, so callers needn't check.
type Base struct {
	indicator ports.Indicator
	system    ports.SystemPort
	overlay   ports.OverlayPort
}

// NewBase returns a Base for one indicator. Either port may be nil.
func NewBase(
	indicator ports.Indicator,
	system ports.SystemPort,
	overlay ports.OverlayPort,
) Base {
	return Base{
		indicator: indicator,
		system:    system,
		overlay:   overlay,
	}
}

// GetCursorPosition returns the current cursor position.
func (b *Base) GetCursorPosition(ctx context.Context) (int, int, error) {
	if b.system == nil {
		return 0, 0, derrors.New(derrors.CodeActionFailed, "system port not available")
	}

	point, err := b.system.CursorPosition(ctx)
	if err != nil {
		return 0, 0, derrors.WrapAccessibilityFailed(err, "get cursor position")
	}

	return point.X, point.Y, nil
}

// Show makes the indicator visible. The next position update draws it.
func (b *Base) Show() {
	if b.overlay == nil {
		return
	}

	b.overlay.ShowIndicator(b.indicator)
}

// Hide hides the indicator and its content.
func (b *Base) Hide() {
	if b.overlay == nil {
		return
	}

	b.overlay.HideIndicator(b.indicator)
}

// ResizeToActiveScreen sizes the indicator to the cursor's display. Modes with
// their own overlay windows skip the full overlay resize, which would leave it
// sized for the last display.
func (b *Base) ResizeToActiveScreen() {
	if b.overlay == nil {
		return
	}

	b.overlay.ResizeIndicatorToActiveScreen(b.indicator)
}

// Overlay returns the port to draw through, or nil.
func (b *Base) Overlay() ports.OverlayPort {
	return b.overlay
}
