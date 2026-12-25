package services

import (
	"context"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

// GridService reports the health of the overlay grid mode draws on. Drawing
// lives in the mode handler. It doesn't embed BaseService, whose nil
// accessibility and system ports would panic through promoted methods.
type GridService struct {
	overlay ports.OverlayPort
}

// NewGridService creates a grid service.
func NewGridService(overlay ports.OverlayPort) *GridService {
	return &GridService{overlay: overlay}
}

// Health returns the overlay's health error.
func (s *GridService) Health(ctx context.Context) map[string]error {
	return map[string]error{
		"overlay": s.overlay.Health(ctx),
	}
}
