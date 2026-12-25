//go:build linux && cgo

package linux

/*
#cgo linux pkg-config: wayland-client
#include <stdlib.h>
#include "wlroots_screencopy.h"
*/
import "C"

import (
	"image"
	"os"

	// Links the generated protocol objects (zwlr_screencopy_manager_v1,
	// zxdg_output_manager_v1).
	_ "github.com/y3owk1n/neru/v2/internal/adapter/platform/linux/wlr_protocol"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// wlrootsCaptureRegion reads region through wlr-screencopy-unstable-v1. Only
// wlroots gets here, KDE goes to the portal. budgetMS bounds the exchange.
func wlrootsCaptureRegion(region image.Rectangle, budgetMS int) (*image.RGBA, error) {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		return nil, derrors.New(
			derrors.CodeNotSupported,
			"WAYLAND_DISPLAY is not set, so Wayland screen capture is unavailable",
		)
	}

	var (
		capture   C.NeruCapture
		transform C.int
	)

	status := C.neru_screencopy_capture_region(
		C.int(region.Min.X),
		C.int(region.Min.Y),
		C.int(region.Dx()),
		C.int(region.Dy()),
		C.int(budgetMS),
		&capture,
		&transform,
	)

	if status != C.NERU_CAPTURE_OK {
		return nil, captureError(captureStatus(status), captureLabelCompositor)
	}

	img, err := captureResult(&capture)
	if err != nil {
		return nil, err
	}

	return orientToOutput(img, int(transform)), nil
}
