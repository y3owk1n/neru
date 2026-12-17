//go:build windows

package vision

import (
	"context"
	"image"
	"math"
	"sync"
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

// Windows captures with GDI BitBlt (platform/windows/screencapture.go) and
// reads text with Windows.Media.Ocr (platform/windows/ocr.go). The contour
// detector finds rectangles in parallel (rectangles.go). The engine gives no
// per word confidence, so every word scores 1 and the confidence floors are
// inert here.
//
// Recognized text is screen content. It goes to element title and search text
// only. Never log it.

// DetectElements captures screenBounds (global unscaled pixels, usually the
// focused window) and returns the text and button shapes in it as elements.
// An empty rect is refused.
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
		a.logger.Debug("Vision detection skipped: text and rectangle detection are disabled")

		return nil, nil
	}

	// Check the engine before capturing, so a machine with no OCR language
	// pack doesn't capture for nothing. Cached after the first call.
	if cfg.DetectText {
		engineErr := platformwindows.OCRHealth(ctx)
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
		words []platformwindows.OCRWord
		stats platformwindows.OCRStats
		text  []DetectedRegion
	)

	if cfg.DetectText {
		words, stats, err = platformwindows.RecognizeText(ctx, img, platformwindows.OCRParams{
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

// toRecognizedWords converts the bridge's words to recognizedWord.
func toRecognizedWords(words []platformwindows.OCRWord) []recognizedWord {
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

// AccurateReadDiffers is true when the account lists a Chinese, Japanese or
// Korean language the profile engine can't read. Windows.Media.Ocr has one
// accuracy level, so the only thing an accurate read adds is that language's
// engine. ReadLines uses the same check.
func (a *Adapter) AccurateReadDiffers() bool {
	return a.wideRead()
}

// wideOCRWarned logs the missing OCR pack warning only once.
var wideOCRWarned sync.Once

// wideRead reports whether an accurate read also uses the engine for the
// account's Chinese, Japanese or Korean language. A missing OCR pack logs one
// warning, and the read goes on without it.
func (a *Adapter) wideRead() bool {
	ready, err := platformwindows.WideOCRReady()
	if err != nil {
		wideOCRWarned.Do(func() {
			a.logger.Warn("Vim mode cannot read every language the account lists", zap.Error(err))
		})
	}

	return ready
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
// OCR language packs install separately and a machine can have none. The
// error then says how to fix it. Also warms the engine, which is cached for
// the process.
func (a *Adapter) Health(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return derrors.Wrap(ctx.Err(), derrors.CodeContextCanceled, "operation canceled")
	default:
	}

	return platformwindows.OCRHealth(ctx)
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

// linesFromWords turns OCR words from img (a capture of region) into ReadLines
// pieces, one per character.
func linesFromWords(
	words []platformwindows.OCRWord,
	img *image.RGBA,
	region image.Rectangle,
) [][]ports.TextPiece {
	symbols := make([]lineSymbol, 0, len(words))

	word, line := 0, -1

	for _, found := range words {
		if found.Line != line {
			word, line = 0, found.Line
		}

		symbols = append(symbols,
			wordSymbols(img, found.Text, found.Bounds.Add(img.Rect.Min), found.Line, word)...)
		word++
	}

	return piecesFromSymbols(symbols, img, region, true)
}

// ReadText reports CodeNotSupported. The detection pass already reads
// accurately, so copy_text uses the hint's text.
func (a *Adapter) ReadText(_ context.Context, _ image.Rectangle) (string, error) {
	return "", derrors.New(derrors.CodeNotSupported, "accurate re-reading is not needed on Windows")
}

// ReadLines captures region, reads it word by word in the profile languages,
// and splits words into characters by ink (wordSymbols). An accurate read adds
// the account's Chinese, Japanese or Korean engine, since the profile engine
// drops or garbles those. The fast read uses the profile engine only.
func (a *Adapter) ReadLines(
	ctx context.Context,
	region image.Rectangle,
	level ports.TextLevel,
) ([][]ports.TextPiece, error) {
	if region.Empty() {
		err := platformwindows.OCRHealth(ctx)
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

	params := platformwindows.OCRParams{
		WordLevel: true,
		TimeoutMS: timeoutMS,
		Accurate:  level == ports.TextAccurate,
	}

	// The wide engine has its own thread, so both reads run in parallel.
	// Cancel stops it if the profile read fails.
	readCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type wideResult struct {
		words []platformwindows.OCRWord
		stats platformwindows.OCRStats
		err   error
	}

	var wideDone chan wideResult

	if level == ports.TextAccurate && a.wideRead() {
		wideDone = make(chan wideResult, 1)
		wideParams := params
		wideParams.Wide = true

		go func() {
			words, stats, err := platformwindows.RecognizeText(readCtx, img, wideParams)
			wideDone <- wideResult{words: words, stats: stats, err: err}
		}()
	}

	words, stats, err := platformwindows.RecognizeText(readCtx, img, params)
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

	lines := linesFromWords(words, img, region)

	var wideRecognition time.Duration

	if wideDone != nil {
		wide := <-wideDone
		wideRecognition = wide.stats.Recognition

		if wide.err != nil {
			a.logger.Debug("Wide-language read failed, keeping the profile read",
				zap.Duration("recognition", wideRecognition), zap.Error(wide.err))
		} else {
			lines = mergeSecondLines(lines, linesFromWords(wide.words, img, region))
		}
	}

	a.logger.Debug("Read lines",
		zap.Bool("accurate", level == ports.TextAccurate),
		zap.Bool("wide_language", wideDone != nil),
		zap.Int("line_count", len(lines)),
		zap.Duration("recognition", stats.Recognition),
		zap.Duration("wide_recognition", wideRecognition))

	return lines, nil
}

// accurateReadPreparation is nil. Windows.Media.Ocr compiles nothing.
func (a *Adapter) accurateReadPreparation() func() error { return nil }
