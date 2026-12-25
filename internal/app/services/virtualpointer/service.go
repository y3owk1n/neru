package virtualpointer

import (
	"github.com/y3owk1n/neru/v2/internal/app/services/indicator"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Service manages the virtual pointer, drawn in place of the system cursor
// while it's hidden. Its visibility follows cursor state and ignores the
// active mode.
type Service struct {
	indicator.Base
}

// NewService creates a virtual pointer service.
func NewService(
	system ports.SystemPort,
	overlay ports.OverlayPort,
) *Service {
	return &Service{
		Base: indicator.NewBase(ports.VirtualPointerIndicator, system, overlay),
	}
}

// UpdateIndicatorPosition draws the virtual pointer at the given position. Size
// and color come from the overlay's Style.
func (s *Service) UpdateIndicatorPosition(posX, posY int) {
	overlay := s.Overlay()
	if overlay == nil {
		return
	}

	overlay.DrawVirtualPointer(posX, posY)
}
