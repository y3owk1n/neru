//go:build !darwin

package hints

import (
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
)

// Overlay is the non-darwin hints overlay. The overlay manager draws on its
// native surface (Cairo on Linux, GDI on Windows), so this only holds config
// and the window handle.
type Overlay struct {
	window unsafe.Pointer
	config config.HintsConfig
	logger *zap.Logger
}

// NewOverlayWithWindow creates a new hint overlay instance with an existing window (non-darwin stub).
func NewOverlayWithWindow(
	hintsCfg config.HintsConfig,
	logger *zap.Logger,
	window unsafe.Pointer,
) (*Overlay, error) {
	return &Overlay{
		config: hintsCfg,
		logger: logger,
		window: window,
	}, nil
}

// DrawHints returns CodeNotSupported. Off darwin the manager's backend draws
// the labels.
func (o *Overlay) DrawHints(_ []*Hint, _ StyleMode) error {
	return derrors.New(
		derrors.CodeNotSupported,
		"hint drawing is handled by the overlay manager's native surface off darwin",
	)
}

// Show shows the hint overlay (non-darwin stub).
func (o *Overlay) Show() {}

// Hide hides the hint overlay (non-darwin stub).
func (o *Overlay) Hide() {}

// Destroy destroys the hint overlay (non-darwin stub).
func (o *Overlay) Destroy() {}

// Clear clears the hint overlay (non-darwin stub).
func (o *Overlay) Clear() {}

// SetConfig updates the hints configuration (non-darwin stub).
func (o *Overlay) SetConfig(cfg config.HintsConfig) {
	o.config = cfg
}

// Config returns the hints configuration (non-darwin stub).
func (o *Overlay) Config() config.HintsConfig {
	return o.config
}
