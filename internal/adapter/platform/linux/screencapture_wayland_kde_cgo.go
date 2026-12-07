//go:build linux && cgo

package linux

/*
#cgo linux pkg-config: libpipewire-0.3
#include <stdlib.h>
#include "pipewire_capture.h"
*/
import "C"

import (
	"context"
	"image"

	"golang.org/x/sys/unix"
)

// pipewireCaptureNode reads one frame off a monitor's ScreenCast node and
// returns the crop rectangle. crop is in monitor local logical coordinates,
// logicalWidth/logicalHeight is the logical size, and C scales to physical.
// C closes remoteFD unless the hider fails or ctx ends first. Then this closes
// it. hideOverlay hides the overlay over region (global pixels) for the frame.
func pipewireCaptureNode(
	ctx context.Context,
	remoteFD int,
	nodeID uint32,
	crop image.Rectangle,
	logicalWidth int,
	logicalHeight int,
	hideOverlay bool,
	region image.Rectangle,
) (*image.RGBA, error) {
	handedOver := false

	// The compositor renders the frame on connect, so hide the overlay first.
	img, err := withOwnWindowsHidden(hideOverlay, region, func() (*image.RGBA, error) {
		err := captureCanceled(ctx)
		if err != nil {
			return nil, err
		}

		handedOver = true

		request := C.NeruPipewireRequest{
			fd:             C.int(remoteFD),
			node_id:        C.uint(nodeID),
			x:              C.int(crop.Min.X),
			y:              C.int(crop.Min.Y),
			w:              C.int(crop.Dx()),
			h:              C.int(crop.Dy()),
			logical_width:  C.int(logicalWidth),
			logical_height: C.int(logicalHeight),
			timeout_ms:     C.int(captureBudgetMS(ctx)),
		}

		var capture C.NeruCapture

		status := C.neru_pipewire_capture(&request, &capture)
		if status != C.NERU_CAPTURE_OK {
			return nil, pipewireCaptureError(captureStatus(status))
		}

		return captureResult(&capture)
	})

	if !handedOver {
		_ = unix.Close(remoteFD)
	}

	return img, err
}
