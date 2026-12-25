package modeindicator

import (
	"github.com/y3owk1n/neru/v2/internal/app/services/indicator"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Service manages the mode indicator's visibility, size and position.
type Service struct {
	indicator.Base
}

// NewService creates a mode indicator service.
func NewService(
	system ports.SystemPort,
	overlay ports.OverlayPort,
) *Service {
	return &Service{
		Base: indicator.NewBase(ports.ModeIndicator, system, overlay),
	}
}

// UpdateIndicatorPosition draws the mode indicator at the given position.
func (s *Service) UpdateIndicatorPosition(posX, posY int) {
	overlay := s.Overlay()
	if overlay == nil {
		return
	}

	overlay.DrawModeIndicator(posX, posY)
}
