//go:build linux

package vision

import (
	"context"
	"image"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/platform"
	platformlinux "github.com/y3owk1n/neru/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/internal/adapter/vision/contour"
	"github.com/y3owk1n/neru/internal/adapter/vision/segment"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/element"
	"github.com/y3owk1n/neru/internal/ports"
)

// Linux captures with wlr-screencopy, XGetImage, or a portal PipeWire stream
// on KDE. yomi (yomi_linux.go) reads text while the contour detector finds
// rectangles (rectangles.go).
//
// Recognized text is screen content. It goes to element title and search text
// only. Never log it.

// DetectElements captures screenBounds (global unscaled pixels, usually the
// focused window) and returns the text and button shapes in it as elements.
// Full display OCR takes seconds, so the region is never widened. An empty
// rect is refused.
func (a *Adapter) DetectElements(
	ctx context.Context,
	screenBounds image.Rectangle,
	cfg config.HintsVisionConfig,
	splitWord bool,
) ([]*element.Element, error) {
	region, err := detectionRegion(ctx, screenBounds, "vision")
	if err != nil {
		return nil, err
	}

	if !cfg.DetectText && !cfg.DetectRectangles {
		// Skip the capture when nothing would read the frame.
		a.logger.Debug("Vision detection skipped: text and rectangle detection are disabled")

		return nil, nil
	}

	img, err := a.captureRegion(ctx, region)
	if err != nil {
		return nil, err
	}

	// Canceling on return stops the rectangle pass when the text half fails.
	rectCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	rectangles := a.startRectangles(rectCtx, img, region, cfg)

	var (
		words       []recognizedWord
		recognition time.Duration
		text        []DetectedRegion
	)

	if cfg.DetectText {
		readCtx := ctx

		if cfg.RequestTimeoutMS > 0 {
			var cancelRead context.CancelFunc

			readCtx, cancelRead = context.WithTimeout(
				ctx, time.Duration(cfg.RequestTimeoutMS)*time.Millisecond,
			)
			defer cancelRead()
		}

		started := time.Now()
		lines, readErr := readYomi(readCtx, img, region)
		recognition = time.Since(started)

		if readErr != nil {
			// Cost and budget tell an early give up from a timeout. Never
			// include the recognized text.
			return nil, derrors.Wrapf(
				readErr,
				derrors.GetCode(readErr),
				"text recognition failed after %s (budget %d ms, frame %dx%d)",
				recognition,
				cfg.RequestTimeoutMS,
				img.Rect.Dx(),
				img.Rect.Dy(),
			)
		}

		words = yomiWords(lines, splitWord)
		text = regionsFromWords(words, region, img.Rect, cfg.MinimumConfidence)
	}

	found, err := rectangles()
	if err != nil && !cfg.DetectText {
		return nil, err
	}

	rects := withoutTextOverlap(found, text, cfg.MergeIOUThreshold)
	merged := MergeRegions(append(text, rects...), cfg.MergeIOUThreshold)

	classifier := newRegionClassifier(cfg)

	elements, skipped := elementsFromRegions(merged, &classifier)

	a.logger.Debug("Vision detection complete",
		zap.Duration("recognition", recognition),
		zap.Int("frame_width", img.Rect.Dx()),
		zap.Int("frame_height", img.Rect.Dy()),
		zap.Int("raw_words", len(words)),
		zap.Int("rectangles", len(rects)),
		zap.Int("merged_elements", len(elements)),
		zap.Int("skipped_regions", skipped),
		zap.Bool("word_level", splitWord),
	)

	return elements, nil
}

// AccurateReadDiffers is false. yomi reads every script in one pass, so an
// accurate read would read the same lines again.
func (a *Adapter) AccurateReadDiffers() bool {
	return false
}

// CaptureExcludesOwnWindows is true once the overlay is built. Linux capture
// can't skip a window, so the overlay hides around each capture
// (platform/linux capture_exclusion.go).
func (a *Adapter) CaptureExcludesOwnWindows() bool {
	return platformlinux.CaptureExcludesOwnWindows()
}

// CaptureScreen returns the pixels currently on the active screen.
func (a *Adapter) CaptureScreen(ctx context.Context) (*image.RGBA, error) {
	return a.captureRegion(ctx, image.Rectangle{})
}

// DetectContours captures screenBounds and runs the contour detector over it.
func (a *Adapter) DetectContours(
	ctx context.Context,
	screenBounds image.Rectangle,
	cfg config.HintsContourConfig,
) ([]*element.Element, error) {
	frame, err := a.captureDetectionFrame(ctx, screenBounds, "contour")
	if err != nil {
		return nil, err
	}

	rects, err := contour.Detect(ctx, frame.img, frame.scale, contour.ParamsFromConfig(cfg))
	if err != nil {
		return nil, err
	}

	return targetElements(frame, rects, element.SourceContour), nil
}

// DetectSegments captures screenBounds and runs the segment detector over it.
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
	rects, err := segment.Detect(ctx, frame.img, frame.scale, cfg.Targets)
	if err != nil {
		return nil, err
	}

	return targetElements(frame, rects, element.SourceSegment), nil
}

// captureDetectionFrame captures screenBounds. Backends read at native
// resolution, so scale is frame height over region height.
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
	scale := 1.0
	if img.Rect.Dy() > 0 {
		scale = float64(img.Rect.Dy()) / float64(region.Dy())
	}

	return detectionFrame{img: img, origin: region.Min, region: region, scale: scale}
}

// Health reports whether the vision strategy can run, without taking a frame.
//
// Capture checks the backend label (no display server, GNOME, unknown Wayland
// compositor). KDE screen sharing consent is a permission, left to
// SystemPort.CheckScreenCapturePermission so the user gets asked.
//
// Recognition loads yomi's compiled-in recognizers, so it fails only on a
// broken build. The daemon doesn't call this today.
func (a *Adapter) Health(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return derrors.Wrap(ctx.Err(), derrors.CodeContextCanceled, "operation canceled")
	default:
	}

	captureErr := platformlinux.ScreenCaptureSupported(a.backend())
	if captureErr != nil {
		return captureErr
	}

	_, err := yomiEngine()

	return err
}

// backend returns the live display server from platform.DetectLinuxBackend
// (internal/adapter/platform/AGENTS.md).
func (a *Adapter) backend() string {
	return platform.DetectLinuxBackend().String()
}

// captureRegion captures region (global unscaled pixels) through the live
// backend. An empty rect means the whole active screen. Log only duration and
// size.
func (a *Adapter) captureRegion(ctx context.Context, region image.Rectangle) (*image.RGBA, error) {
	select {
	case <-ctx.Done():
		return nil, derrors.Wrap(ctx.Err(), derrors.CodeContextCanceled, "operation canceled")
	default:
	}

	started := time.Now()

	img, err := platformlinux.CaptureScreenRegion(ctx, a.backend(), region)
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

// captureProbe captures region with the overlay shown. Probes run every
// settleInterval, and hiding the overlay each time would make it blink.
func (a *Adapter) captureProbe(ctx context.Context, region image.Rectangle) (*image.RGBA, error) {
	return platformlinux.CaptureScreenRegionWithOverlay(ctx, a.backend(), region)
}

// overlayDrawnOn returns where the overlay drew, for masking probes.
func (a *Adapter) overlayDrawnOn() []image.Rectangle {
	return platformlinux.OwnWindowsDrawnOn()
}

// ReadText reports CodeNotSupported. The detection pass already reads
// accurately, so copy_text uses the hint's text.
func (a *Adapter) ReadText(_ context.Context, _ image.Rectangle) (string, error) {
	return "", derrors.New(derrors.CodeNotSupported, "accurate re-reading is not needed on Linux")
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

	lines, err := readYomiLines(ctx, img, region)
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
