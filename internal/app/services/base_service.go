package services

import (
	"context"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

// BaseService holds the dependencies services share.
type BaseService struct {
	accessibility ports.AccessibilityPort
	overlay       ports.OverlayPort
	system        ports.SystemPort
}

// NewBaseService creates a base service.
func NewBaseService(
	accessibility ports.AccessibilityPort,
	overlay ports.OverlayPort,
	system ports.SystemPort,
) BaseService {
	return BaseService{
		accessibility: accessibility,
		overlay:       overlay,
		system:        system,
	}
}

// Health returns each dependency's health error by name.
func (s *BaseService) Health(ctx context.Context) map[string]error {
	return map[string]error{
		"accessibility": s.accessibility.Health(ctx),
		"overlay":       s.overlay.Health(ctx),
	}
}
