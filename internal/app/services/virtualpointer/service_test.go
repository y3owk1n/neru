package virtualpointer_test

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/app/services/virtualpointer"
	"github.com/y3owk1n/neru/v2/internal/ports"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

// The overlay sets size and color, so the service passes only the position.
func TestService_UpdateIndicatorPosition(t *testing.T) {
	t.Parallel()

	overlay := &portmocks.MockOverlayPort{}
	service := virtualpointer.NewService(nil, overlay)

	service.UpdateIndicatorPosition(64, 128)

	gotX, gotY, draws := overlay.LastVirtualPointerPosition()
	if gotX != 64 || gotY != 128 || draws != 1 {
		t.Errorf(
			"DrawVirtualPointer got (%d,%d) after %d draws, want (64,128) after 1",
			gotX, gotY, draws,
		)
	}
}

func TestService_ShowHide(t *testing.T) {
	t.Parallel()

	overlay := &portmocks.MockOverlayPort{}
	service := virtualpointer.NewService(nil, overlay)

	service.Show()

	if visible, asked := overlay.IndicatorVisible(ports.VirtualPointerIndicator); !asked ||
		!visible {
		t.Errorf("after Show(): visible=%v asked=%v, want both true", visible, asked)
	}

	service.Hide()

	if visible, asked := overlay.IndicatorVisible(ports.VirtualPointerIndicator); !asked ||
		visible {
		t.Errorf("after Hide(): visible=%v asked=%v, want asked and not visible", visible, asked)
	}

	if _, asked := overlay.IndicatorVisible(ports.ModeIndicator); asked {
		t.Error("the virtual pointer service touched the mode indicator")
	}
}

func TestService_NilOverlay(t *testing.T) {
	t.Parallel()

	service := virtualpointer.NewService(nil, nil)

	service.Show()
	service.UpdateIndicatorPosition(1, 2)
	service.Hide()

	if service.Overlay() != nil {
		t.Error("Overlay() = non-nil, want nil for a service with no overlay")
	}
}
