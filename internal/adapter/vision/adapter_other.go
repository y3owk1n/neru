//go:build !darwin && !linux && !windows

package vision

import (
	"context"
	"image"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// DetectElements reports CodeNotSupported.
func (a *Adapter) DetectElements(
	_ context.Context,
	_ image.Rectangle,
	_ config.HintsVisionConfig,
	_ bool,
) ([]*element.Element, error) {
	return nil, derrors.New(
		derrors.CodeNotSupported,
		"vision element detection is not implemented on this platform",
	)
}

// DetectContours reports CodeNotSupported. There's no capture backend here.
func (a *Adapter) DetectContours(
	_ context.Context,
	_ image.Rectangle,
	_ config.HintsContourConfig,
) ([]*element.Element, error) {
	return nil, derrors.New(
		derrors.CodeNotSupported,
		"contour element detection needs a screen capture backend, which this platform lacks",
	)
}

// DetectSegments reports CodeNotSupported. There's no capture backend here.
func (a *Adapter) DetectSegments(
	_ context.Context,
	_ image.Rectangle,
	_ config.HintsSegmentConfig,
) ([]*element.Element, error) {
	return nil, derrors.New(
		derrors.CodeNotSupported,
		"segment element detection needs a screen capture backend, which this platform lacks",
	)
}

// DetectSegmentsAsRead reports CodeNotSupported, as DetectSegments does.
func (a *Adapter) DetectSegmentsAsRead(
	ctx context.Context,
	region image.Rectangle,
	cfg config.HintsSegmentConfig,
) ([]*element.Element, error) {
	return a.DetectSegments(ctx, region, cfg)
}

// ReadLinesOnceChanged reports CodeNotSupported, as ReadLines does.
func (a *Adapter) ReadLinesOnceChanged(
	ctx context.Context,
	region image.Rectangle,
) ([][]ports.TextPiece, error) {
	return a.ReadLines(ctx, region, ports.TextFast)
}

// AccurateReadDiffers is false. This slot reads nothing.
func (a *Adapter) AccurateReadDiffers() bool { return false }

// CaptureExcludesOwnWindows is false. This slot captures nothing.
func (a *Adapter) CaptureExcludesOwnWindows() bool { return false }

// CaptureScreen reports CodeNotSupported.
func (a *Adapter) CaptureScreen(_ context.Context) (*image.RGBA, error) {
	return nil, derrors.New(
		derrors.CodeNotSupported,
		"screen capture is not implemented on this platform",
	)
}

// Health reports CodeNotSupported, so the hint pipeline skips vision.
func (a *Adapter) Health(_ context.Context) error {
	return derrors.New(
		derrors.CodeNotSupported,
		"the vision strategy is not implemented on this platform",
	)
}

// ReadText reports CodeNotSupported.
func (a *Adapter) ReadText(_ context.Context, _ image.Rectangle) (string, error) {
	return "", derrors.New(
		derrors.CodeNotSupported,
		"text reading is not supported on this platform",
	)
}

// ReadLines reports CodeNotSupported.
func (a *Adapter) ReadLines(
	_ context.Context,
	_ image.Rectangle,
	_ ports.TextLevel,
) ([][]ports.TextPiece, error) {
	return nil, derrors.New(derrors.CodeNotSupported, "reading lines needs macOS, Linux or Windows")
}

// accurateReadPreparation is nil. Nothing to prepare.
func (a *Adapter) accurateReadPreparation() func() error { return nil }
