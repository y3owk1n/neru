//go:build linux

package vision

import (
	"context"
	"image"
	"sync"
	"time"

	"go.uber.org/zap"
	"golang.org/x/image/draw"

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
// on KDE. tesseract (platform/linux/ocr.c) reads text while the contour
// detector finds rectangles (rectangles.go).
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

	// Check the engine before capturing, so a machine with no language data
	// doesn't capture for nothing. Cached after the first call.
	if cfg.DetectText {
		engineErr := platformlinux.OCRHealth()
		if engineErr != nil {
			return nil, engineErr
		}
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
		words []platformlinux.OCRWord
		stats platformlinux.OCRStats
		text  []DetectedRegion
	)

	if cfg.DetectText {
		words, stats, err = platformlinux.RecognizeText(img, platformlinux.OCRParams{
			WordLevel: splitWord,
			TimeoutMS: cfg.RequestTimeoutMS,
		})
		if err != nil {
			// The refusal says what to install. Pass it through as is.
			if derrors.IsNotSupported(err) {
				return nil, err
			}

			// Cost and budget tell an early give up from a timeout. Never
			// include the recognized text.
			return nil, derrors.Wrapf(
				err,
				derrors.GetCode(err),
				"text recognition failed after %s (budget %d ms, frame %dx%d)",
				stats.Recognition,
				cfg.RequestTimeoutMS,
				img.Rect.Dx(),
				img.Rect.Dy(),
			)
		}

		text = regionsFromWords(toRecognizedWords(words), region, img.Rect, cfg.MinimumConfidence)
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
		zap.Duration("recognition", stats.Recognition),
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

// toRecognizedWords converts the bridge's words to recognizedWord, so the
// mapping stays testable off Linux.
func toRecognizedWords(words []platformlinux.OCRWord) []recognizedWord {
	converted := make([]recognizedWord, 0, len(words))

	for _, word := range words {
		converted = append(converted, recognizedWord{
			Text:       word.Text,
			Bounds:     word.Bounds,
			Confidence: word.Confidence,
		})
	}

	return converted
}

// AccurateReadDiffers is true when the locale's language is installed and
// uses another script. An accurate read adds nothing else. ReadLines uses the
// same check.
func (a *Adapter) AccurateReadDiffers() bool {
	return a.secondLanguage() != ""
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
// Recognition checks tesseract language data, and the error gives the missing
// file.
// Warms the cached engine. The daemon doesn't call this today.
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

	return platformlinux.OCRHealth()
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

// ReadLines captures region and has tesseract read it per character. An
// accurate read also reads the locale's other script languages on a second
// engine, since eng garbles them. The fast read uses eng only.
func (a *Adapter) ReadLines(
	ctx context.Context,
	region image.Rectangle,
	level ports.TextLevel,
) ([][]ports.TextPiece, error) {
	if region.Empty() {
		err := platformlinux.LinesReadable()
		if err != nil {
			return nil, err
		}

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

// readFrameLines reads img, a capture of region, at level.
func (a *Adapter) readFrameLines(
	ctx context.Context,
	region image.Rectangle,
	img *image.RGBA,
	level ports.TextLevel,
) ([][]ports.TextPiece, error) {
	timeoutMS := 0
	if deadline, ok := ctx.Deadline(); ok {
		timeoutMS = max(int(time.Until(deadline).Milliseconds()), 1)
	}

	params := platformlinux.OCRParams{TimeoutMS: timeoutMS, Done: ctx.Done()}

	lines, stats, err := readLinePieces(img, img, region, params)
	if err != nil {
		if derrors.IsNotSupported(err) {
			return nil, err
		}

		return nil, derrors.Wrapf(
			err,
			derrors.GetCode(err),
			"reading lines failed after %s (frame %dx%d)",
			stats.Recognition,
			img.Rect.Dx(),
			img.Rect.Dy(),
		)
	}

	second := ""
	if level == ports.TextAccurate {
		second = a.secondLanguage()
	}

	if second != "" {
		params.Language = second
		if timeoutMS > 0 {
			params.TimeoutMS = max(timeoutMS-int(stats.Recognition.Milliseconds()), 1)
		}

		secondLines, secondStats, secondErr := readLinePieces(
			atLeastTwoPixelsPerPoint(img, region), img, region, params,
		)
		if secondErr != nil {
			a.logger.Debug("Second-language read failed, keeping the eng read",
				zap.Duration("recognition", secondStats.Recognition), zap.Error(secondErr))
		} else {
			lines = mergeSecondLines(lines, secondLines)
			stats.Recognition += secondStats.Recognition
		}
	}

	a.logger.Debug("Read lines",
		zap.Bool("accurate", level == ports.TextAccurate),
		zap.Bool("second_language", second != ""),
		zap.Int("line_count", len(lines)),
		zap.Duration("recognition", stats.Recognition))

	return lines, nil
}

// secondLanguageWarned logs the missing language data warning only once.
var secondLanguageWarned sync.Once

// secondLanguage returns the languages for an accurate read's second pass, or
// "". Missing data logs one warning, and the read uses the languages left.
func (a *Adapter) secondLanguage() string {
	language, err := platformlinux.SecondLanguage()
	if err != nil {
		secondLanguageWarned.Do(func() {
			a.logger.Warn("Vim mode cannot read every language the locale names", zap.Error(err))
		})
	}

	return language
}

// wideReadPixelsPerPoint is the resolution for the second language read. At 1
// tesseract prefers eng's reading of small Chinese text. At 2 it reads it.
const wideReadPixelsPerPoint = 2

// atLeastTwoPixelsPerPoint scales img (a capture of region) up to
// wideReadPixelsPerPoint if needed.
func atLeastTwoPixelsPerPoint(img *image.RGBA, region image.Rectangle) *image.RGBA {
	if region.Dx() <= 0 || img.Rect.Dx() >= wideReadPixelsPerPoint*region.Dx() {
		return img
	}

	scaled := image.NewRGBA(image.Rect(
		0, 0, wideReadPixelsPerPoint*region.Dx(), wideReadPixelsPerPoint*region.Dy(),
	))
	draw.CatmullRom.Scale(scaled, scaled.Rect, img, img.Rect, draw.Src, nil)

	return scaled
}

// readLinePieces OCRs read (img at any scale) and lays the characters out over
// img, a capture of region. Cuts use img's pixels, since scaling blurs the gaps
// between small characters.
func readLinePieces(
	read, img *image.RGBA,
	region image.Rectangle,
	params platformlinux.OCRParams,
) ([][]ports.TextPiece, platformlinux.OCRStats, error) {
	found, stats, err := platformlinux.RecognizeLines(read, params)
	if err != nil {
		return nil, stats, err
	}

	symbols := make([]lineSymbol, 0, len(found))
	for _, symbol := range found {
		symbols = append(symbols, lineSymbol{
			text: symbol.Text,
			ink:  toRegion(symbol.Bounds.Add(read.Rect.Min), read.Rect, img.Rect),
			line: symbol.Line,
			word: symbol.Word,
		})
	}

	return piecesFromSymbols(symbols, img, region, false), stats, nil
}

// accurateReadPreparation is nil. tesseract compiles nothing.
func (a *Adapter) accurateReadPreparation() func() error { return nil }
