//go:build !darwin

package recursivegrid

import (
	"image"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/config"
)

// Overlay manages the rendering of recursive_grid overlays using native platform APIs (non-darwin stub).
type Overlay struct {
	config config.RecursiveGridConfig
	logger *zap.Logger
}

// NewOverlayWithWindow creates a recursive_grid overlay instance using a shared window (non-darwin stub).
func NewOverlayWithWindow(
	cfg config.RecursiveGridConfig,
	logger *zap.Logger,
	_ unsafe.Pointer,
) *Overlay {
	return &Overlay{
		config: cfg,
		logger: logger,
	}
}

// Config returns the recursive_grid config (non-darwin stub).
func (o *Overlay) Config() config.RecursiveGridConfig {
	return o.config
}

// SetConfig updates the recursive_grid configuration (non-darwin stub).
func (o *Overlay) SetConfig(cfg config.RecursiveGridConfig) {
	o.config = cfg
}

// SetVirtualPointerConfig stores the virtual pointer UI config (non-darwin stub).
func (o *Overlay) SetVirtualPointerConfig(_ config.VirtualPointerUI, _ string) {}

// ShowVirtualPointer is a non-darwin stub.
func (o *Overlay) ShowVirtualPointer(_ image.Point, _ int, _ string) {}

// HideVirtualPointer is a non-darwin stub.
func (o *Overlay) HideVirtualPointer() {}
