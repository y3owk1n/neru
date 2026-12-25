//go:build linux && !cgo

package linux

import (
	"context"
	"image"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Every capture backend needs cgo (XGetImage, wl_shm screencopy, PipeWire), so
// these return CodeNotSupported.

func x11CaptureRegion(region image.Rectangle) (*image.RGBA, error) {
	_ = region

	return nil, derrors.New(
		derrors.CodeNotSupported,
		"X11 screen capture requires CGO-enabled Linux builds",
	)
}

func wlrootsCaptureRegion(region image.Rectangle, budgetMS int) (*image.RGBA, error) {
	_, _ = region, budgetMS

	return nil, derrors.New(
		derrors.CodeNotSupported,
		"wlroots screen capture requires CGO-enabled Linux builds",
	)
}

// pipewireCaptureNode is unreachable since kdeCaptureRegion refuses first.
// Exists so the KDE path compiles.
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
	_, _, _ = ctx, remoteFD, nodeID
	_, _, _ = crop, logicalWidth, logicalHeight
	_, _ = hideOverlay, region

	return nil, derrors.New(
		derrors.CodeNotSupported,
		"portal screen capture requires CGO-enabled Linux builds",
	)
}

// captureBuilt refuses, since every capture backend needs cgo.
func captureBuilt() error {
	return derrors.New(derrors.CodeNotSupported, "screen capture requires CGO-enabled Linux builds")
}
