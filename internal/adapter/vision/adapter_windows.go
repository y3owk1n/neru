//go:build windows

package vision

import (
	"context"
	"image"
	"math"
	"time"

	"go.uber.org/zap"

	platformwindows "github.com/y3owk1n/neru/internal/adapter/platform/windows"
	"github.com/y3owk1n/neru/internal/adapter/vision/contour"
	"github.com/y3owk1n/neru/internal/adapter/vision/segment"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/element"
	"github.com/y3owk1n/neru/internal/ports"
)

// Windows captures with GDI BitBlt (platform/windows/screencapture.go). As on
// macOS and Linux, yomi reads text and the contour detector finds rectangles
// over the same frame at the same time (detect_elements.go).
//
// The process is per-monitor-v2 DPI aware, so a capture is the region's own
// size in physical pixels, which is also Neru's coordinates on Windows. Text
// is drawn at the monitor's DPI scale, which yomi reads at.
//
// Recognized text is screen content. It goes to element title and search text
// only. Never log it.

// captureText captures region for DetectElements and returns the frame, the
// region it shows, which is region itself, and the scale its text is drawn
// at, the monitor's DPI scale.
func (a *Adapter) captureText(
	ctx context.Context,
	region image.Rectangle,
) (*image.RGBA, image.Rectangle, int, error) {
	img, err := a.captureRegion(ctx, region)
	if err != nil {
		return nil, image.Rectangle{}, 0, err
	}

	return img, region, textScale(region), nil
}

// textScale is the whole-number scale yomi reads region's text at, from the
// DPI scale of the monitor holding it.
func textScale(region image.Rectangle) int {
	return wholeScale(platformwindows.DPIScaleAt(regionCenter(region)))
}

// AccurateReadDiffers is false. yomi reads every script in one pass, so an
// accurate read would read the same lines again.
func (a *Adapter) AccurateReadDiffers() bool {
	return false
}

// CaptureExcludesOwnWindows is true from Windows 10 2004, where display
// affinity keeps Neru's windows out of BitBlt. Older builds capture the
// overlay too.
func (a *Adapter) CaptureExcludesOwnWindows() bool {
	return platformwindows.CaptureExcludesOwnWindows()
}

// CaptureScreen captures the monitor under the cursor.
func (a *Adapter) CaptureScreen(ctx context.Context) (*image.RGBA, error) {
	return a.captureRegion(ctx, image.Rectangle{})
}

// DetectContours captures screenBounds (global unscaled pixels) and runs the
// contour detector over it. An empty rect is refused.
func (a *Adapter) DetectContours(
	ctx context.Context,
	screenBounds image.Rectangle,
	cfg config.HintsContourConfig,
) ([]*element.Element, error) {
	frame, err := a.captureDetectionFrame(ctx, screenBounds, "contour")
	if err != nil {
		return nil, err
	}

	dpi := platformwindows.DPIScaleAt(regionCenter(frame.region))

	rects, err := contour.Detect(ctx, frame.img, dpi, contour.ParamsFromConfig(cfg))
	if err != nil {
		return nil, err
	}

	return targetElements(frame, scaleRects(rects, dpi), element.SourceContour), nil
}

// DetectSegments is DetectContours with the segment detector.
func (a *Adapter) DetectSegments(
	ctx context.Context,
	screenBounds image.Rectangle,
	cfg config.HintsSegmentConfig,
) ([]*element.Element, error) {
	frame, err := a.captureDetectionFrame(ctx, screenBounds, "segment")
	if err != nil {
		return nil, err
	}

	return detectSegmentsIn(ctx, frame, cfg)
}

// detectSegmentsIn runs the segment detector on frame.
func detectSegmentsIn(
	ctx context.Context,
	frame detectionFrame,
	cfg config.HintsSegmentConfig,
) ([]*element.Element, error) {
	dpi := platformwindows.DPIScaleAt(regionCenter(frame.region))

	rects, err := segment.Detect(ctx, frame.img, dpi, cfg.Targets)
	if err != nil {
		return nil, err
	}

	return targetElements(frame, scaleRects(rects, dpi), element.SourceSegment), nil
}

// captureDetectionFrame captures screenBounds at scale 1. The process is per
// monitor v2 DPI aware, so frame pixels are Neru's physical coordinates.
// Detector sizes are in points, so callers pass the DPI scale and scale boxes
// back up (scaleRects).
func (a *Adapter) captureDetectionFrame(
	ctx context.Context,
	screenBounds image.Rectangle,
	detector string,
) (detectionFrame, error) {
	region, err := detectionRegion(ctx, screenBounds, detector)
	if err != nil {
		return detectionFrame{}, err
	}

	img, err := a.captureRegion(ctx, region)
	if err != nil {
		return detectionFrame{}, err
	}

	return detectionFrameOf(img, region), nil
}

// detectionFrameOf wraps img, a capture of region, for a detector.
func detectionFrameOf(img *image.RGBA, region image.Rectangle) detectionFrame {
	return detectionFrame{img: img, origin: region.Min, region: region, scale: 1}
}

// Health reports whether the vision strategy can run. Capture needs no probe.
// Text recognition is compiled in, so loading it fails only on a broken build.
func (a *Adapter) Health(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return derrors.Wrap(ctx.Err(), derrors.CodeContextCanceled, "operation canceled")
	default:
	}

	_, err := yomiEngine()

	return err
}

// captureProbe is captureRegion. Captures already skip Neru's windows.
func (a *Adapter) captureProbe(ctx context.Context, region image.Rectangle) (*image.RGBA, error) {
	return a.captureRegion(ctx, region)
}

// overlayDrawnOn returns nil because probes skip Neru's windows.
func (a *Adapter) overlayDrawnOn() []image.Rectangle { return nil }

// captureRegion captures region (global unscaled pixels) off the desktop. An
// empty rect means the whole active screen. Log only duration and size.
func (a *Adapter) captureRegion(ctx context.Context, region image.Rectangle) (*image.RGBA, error) {
	started := time.Now()

	img, err := platformwindows.CaptureScreenRegion(ctx, region)
	if err != nil {
		return nil, err
	}

	a.logger.Debug("Captured screen region",
		zap.Duration("duration", time.Since(started)),
		zap.Int("width", img.Rect.Dx()),
		zap.Int("height", img.Rect.Dy()),
	)

	return img, nil
}

// regionCenter returns region's midpoint, for monitor lookup.
//
//nolint:mnd // the midpoint
func regionCenter(region image.Rectangle) image.Point {
	return image.Pt((region.Min.X+region.Max.X)/2, (region.Min.Y+region.Max.Y)/2)
}

// scaleRects multiplies rects by factor, rounding outward. Detectors report
// points and Windows places results in physical pixels.
func scaleRects(rects []image.Rectangle, factor float64) []image.Rectangle {
	if factor == 1 {
		return rects
	}

	out := make([]image.Rectangle, len(rects))
	for i, rect := range rects {
		out[i] = image.Rect(
			int(math.Floor(float64(rect.Min.X)*factor)),
			int(math.Floor(float64(rect.Min.Y)*factor)),
			int(math.Ceil(float64(rect.Max.X)*factor)),
			int(math.Ceil(float64(rect.Max.Y)*factor)),
		)
	}

	return out
}

// ReadText reports CodeNotSupported. The detection pass already reads
// accurately, so copy_text uses the hint's text.
func (a *Adapter) ReadText(_ context.Context, _ image.Rectangle) (string, error) {
	return "", derrors.New(derrors.CodeNotSupported, "accurate re-reading is not needed on Windows")
}

// ReadLines captures region and has yomi read it. Both levels read the same
// way, since one pass reads every script accurately.
func (a *Adapter) ReadLines(
	ctx context.Context,
	region image.Rectangle,
	level ports.TextLevel,
) ([][]ports.TextPiece, error) {
	if region.Empty() {
		return nil, derrors.New(
			derrors.CodeInvalidInput,
			"reading lines needs a region with an area",
		)
	}

	img, err := a.captureRegion(ctx, region)
	if err != nil {
		return nil, err
	}

	lines, err := a.readFrameLines(ctx, region, img, level)
	if err == nil && level == ports.TextFast {
		a.lastRead.remember(region, img, lines)
	}

	return lines, err
}

// readFrameLines reads img, a capture of region. level only goes to the log,
// since both levels read alike.
func (a *Adapter) readFrameLines(
	ctx context.Context,
	region image.Rectangle,
	img *image.RGBA,
	level ports.TextLevel,
) ([][]ports.TextPiece, error) {
	started := time.Now()

	lines, err := readYomiLines(ctx, img, region, textScale(region))
	if err != nil {
		return nil, derrors.Wrapf(
			err,
			derrors.GetCode(err),
			"reading lines failed after %s (frame %dx%d)",
			time.Since(started),
			img.Rect.Dx(),
			img.Rect.Dy(),
		)
	}

	a.logger.Debug("Read lines",
		zap.Bool("accurate", level == ports.TextAccurate),
		zap.Int("line_count", len(lines)),
		zap.Duration("recognition", time.Since(started)))

	return lines, nil
}

// accurateReadPreparation is nil. yomi compiles nothing.
func (a *Adapter) accurateReadPreparation() func() error { return nil }
