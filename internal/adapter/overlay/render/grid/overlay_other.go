//go:build !darwin

package grid

import (
	"image"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
)

// Overlay is the non-darwin grid overlay. The overlay manager draws on its
// native surface (Cairo on Linux, GDI on Windows), so this only holds config.
type Overlay struct {
	config config.GridConfig
	logger *zap.Logger
}

// NewOverlayWithWindow creates a grid overlay instance using a shared window (non-darwin stub).
func NewOverlayWithWindow(
	cfg config.GridConfig,
	logger *zap.Logger,
	_ unsafe.Pointer,
) *Overlay {
	return &Overlay{
		config: cfg,
		logger: logger,
	}
}

// DrawGrid returns CodeNotSupported. Off darwin the manager's backend draws
// the grid.
func (o *Overlay) DrawGrid(_ *domainGrid.Grid) error {
	return derrors.New(
		derrors.CodeNotSupported,
		"grid drawing is handled by the overlay manager's native surface off darwin",
	)
}

// ShowVirtualPointer is a non-darwin stub.
func (o *Overlay) ShowVirtualPointer(_ image.Point, _ int, _ string) {}

// HideVirtualPointer is a non-darwin stub.
func (o *Overlay) HideVirtualPointer() {}

// SetConfig updates the grid configuration (non-darwin stub).
func (o *Overlay) SetConfig(cfg config.GridConfig) {
	o.config = cfg
}

// SetVirtualPointerConfig stores the virtual pointer UI config (non-darwin stub).
func (o *Overlay) SetVirtualPointerConfig(_ config.VirtualPointerUI, _ string) {}

// Config returns the grid configuration (non-darwin stub).
func (o *Overlay) Config() config.GridConfig {
	return o.config
}
