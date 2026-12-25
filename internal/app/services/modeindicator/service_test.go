package modeindicator_test

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/app/services/modeindicator"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

func TestService_UpdateIndicatorPosition(t *testing.T) {
	t.Parallel()

	overlay := &portmocks.MockOverlayPort{}
	service := modeindicator.NewService(nil, overlay)

	service.UpdateIndicatorPosition(7, 11)

	gotX, gotY := overlay.LastModeIndicatorPosition()
	if gotX != 7 || gotY != 11 {
		t.Errorf("DrawModeIndicator got (%d,%d), want (7,11)", gotX, gotY)
	}
}

func TestService_NilOverlay(t *testing.T) {
	t.Parallel()

	service := modeindicator.NewService(nil, nil)

	service.Show()
	service.UpdateIndicatorPosition(1, 2)
	service.ResizeToActiveScreen()
	service.Hide()

	if service.Overlay() != nil {
		t.Error("Overlay() = non-nil, want nil for a service with no overlay")
	}
}
