package modes

import (
	"context"
	"image"

	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// overlaySurface is the subset of ports.OverlayPort the handler calls. It
// omits ApplyConfig, RefreshStyles, SetHiddenInScreenShare and Destroy, which
// invert the lock order from h.mu and hang on a real display (mocks can't
// catch it). Never add them or assert the field back to the full port. See
// AGENTS.md here and ADR 0011. Indicator draws belong to their services, and
// Health, Refresh and IsVisible are asked only by the app.
type overlaySurface interface {
	// Frames, and the display their content is local to.
	ShowFrame(ctx context.Context, frame ports.Frame) error
	RedrawFrame(ctx context.Context, frame ports.Frame) error
	ClearFrame(ctx context.Context) error
	SetActiveScreen(screen image.Rectangle)

	// Hint search: the input drawn over a hints frame.
	DrawHintSearch(search ports.HintSearch) error
	HideHintSearch()

	// VimStatusBar returns the status bar's strip of region. Vim skips it
	// when reading.
	VimStatusBar(region image.Rectangle) image.Rectangle

	// Grid updates run per keystroke, off the frame path for latency
	// (ADR 0003).
	UpdateGridMatches(prefix string)
	SetGridHideUnmatched(hide bool)
	ShowGridSubgrid(cell *domainGrid.Cell, pointer ports.GridPointer)
	UpdateGridPointer(mode domain.Mode, pointer ports.GridPointer)

	// Flush commits a tick's indicator draws at once. The handler runs the
	// tick, so it keeps this one indicator method.
	Flush()
}

// Fails here if a method above drifts from the port's signature.
var _ overlaySurface = ports.OverlayPort(nil)
