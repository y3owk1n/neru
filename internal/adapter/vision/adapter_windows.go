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

// Windows answers this port with two native pieces: screen capture through GDI
// (BitBlt off the desktop DC, platform/windows/screencapture.go) and text
// recognition through Windows.Media.Ocr (platform/windows/ocr.go), the WinRT
// engine every Windows 10 and 11 desktop ships.
//
// macOS runs Vision's text and rectangle requests. Here Windows.Media.Ocr
// answers the text half and the pure-Go contour detector the rectangle half,
// both over the one captured frame and at the same time (rectangles.go). The
// engine reports no per-word confidence, so the three confidence floors are
// declared inert here and every word carries a score of one.
//
// Privacy runs through every line below. Recognized text is screen content. It
// reaches an element's title and search text, where the hint pipeline needs it,
// and nowhere else. Nothing here logs it, counts characters of it into a
// message, or writes it anywhere. The debug lines carry durations and counts.

// DetectElements captures screenBounds and returns the text and button shapes
// found in it as hintable elements.
//
// screenBounds is where the caller wants hints, normally the focused window,
// in global top-left-origin unscaled pixels, and it is honored rather than
// widened, because it is what places the results, so an empty rectangle is refused
// rather than read as "the whole screen".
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

	// The engine is checked before the screen is read, because a machine with no OCR
	// language pack would otherwise have its focused window captured on every
	// activation only to be told there is nothing to read it with. After the
	// first call this is a cached handle.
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
			// A refusal already names what to install, and that text reaches the
			// user as written, so it passes through unchanged.
			if derrors.IsNotSupported(err) {
				return nil, err
			}

			// The cost and budget tell an early give-up from a timeout. The error
			// never carries the recognized text.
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

// toRecognizedWords adapts the platform bridge's word type to the shared one
// the region mapping is written against.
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
// Korean language the profile engine does not read in, the one thing an
// accurate read adds here, since Windows.Media.Ocr has one level. It asks
// what ReadLines asks, so the two never disagree.
func (a *Adapter) AccurateReadDiffers() bool {
	return a.wideRead()
}

// wideOCRWarned keeps a missing OCR pack to one warning.
var wideOCRWarned sync.Once

// wideRead reports whether an accurate read also reads with the engine for
// the account's Chinese, Japanese or Korean language. An account listing one
// that no OCR pack reads warns once and reads without it.
func (a *Adapter) wideRead() bool {
	ready, err := platformwindows.WideOCRReady()
	if err != nil {
		wideOCRWarned.Do(func() {
			a.logger.Warn("Vim mode cannot read every language the account lists", zap.Error(err))
		})
	}

	return ready
}

// CaptureExcludesOwnWindows is true from Windows 10 version 2004, where each
// capture leaves Neru's own windows out through their display affinity. On an
// older build the BitBlt reads the overlay along with everything else on
// screen.
func (a *Adapter) CaptureExcludesOwnWindows() bool {
	return platformwindows.CaptureExcludesOwnWindows()
}

// CaptureScreen returns the pixels currently on the active screen, the
// monitor under the cursor.
func (a *Adapter) CaptureScreen(ctx context.Context) (*image.RGBA, error) {
	return a.captureRegion(ctx, image.Rectangle{})
}

// DetectContours captures screenBounds and runs the contour detector over it.
//
// screenBounds is where the caller wants hints, normally the focused window,
// in global top-left-origin unscaled pixels. It places the results as well as
// bounding the capture, so an empty rectangle is refused rather than read as
// "the whole screen".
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

// DetectSegments captures screenBounds and runs the segment detector over it,
// with the same region contract as DetectContours.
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

// captureDetectionFrame captures just screenBounds. The process is
// per-monitor-v2 DPI aware, so the frame is the region's own size in physical
// pixels, which is also what Neru's coordinates are on Windows, and the scale
// is one. The detectors' size rules are in points, so the callers hand them
// the monitor's DPI scale and scale their boxes back up (scaleRects).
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

// Health reports whether the vision strategy can run on this machine.
//
// Capture needs no probe, because every interactive Windows desktop can read its own
// pixels, and a session without one fails at the capture rather than here.
// The recognition half catches the failure a user can fix. The OCR language
// pack is installed per language, separately from Windows itself, so a
// machine that runs Neru can still have none. The error names the remedy.
// Asking also warms the engine, and the handle is kept for the process.
func (a *Adapter) Health(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return derrors.Wrap(ctx.Err(), derrors.CodeContextCanceled, "operation canceled")
	default:
	}

	return platformwindows.OCRHealth(ctx)
}

// captureProbe captures region for the captures that watch a region settle.
// A Windows capture already leaves Neru's windows out, so it is captureRegion.
func (a *Adapter) captureProbe(ctx context.Context, region image.Rectangle) (*image.RGBA, error) {
	return a.captureRegion(ctx, region)
}

// overlayDrawnOn is nil, since the probes leave Neru's windows out.
func (a *Adapter) overlayDrawnOn() []image.Rectangle { return nil }

// captureRegion captures region, global top-left origin, Y down, unscaled
// pixels, off the desktop. An empty rectangle means the whole active screen,
// which is what CaptureScreen asks for.
//
// Nothing derived from the returned image is logged. The debug line below
// carries a duration and the frame's dimensions, which describe the capture
// rather than its contents.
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

// regionCenter is the point a region's monitor is looked up by.
//
//nolint:mnd // the midpoint
func regionCenter(region image.Rectangle) image.Point {
	return image.Pt((region.Min.X+region.Max.X)/2, (region.Min.Y+region.Max.Y)/2)
}

// scaleRects multiplies detector rectangles by factor, rounding outward. A
// detector reports points. Where the frame's own pixels are what the caller
// places results in (Windows, which works in physical pixels), its boxes are
// scaled back up by the DPI scale it was given.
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

// linesFromWords lays the words Windows.Media.Ocr read off img, which shows
// region, out as ReadLines pieces, a character at a time.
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

	return piecesFromSymbols(symbols, img, region)
}

// ReadText reports CodeNotSupported. Windows.Media.Ocr already reads text
// accurately in the detection pass, so copy_text keeps the text the hint has.
func (a *Adapter) ReadText(_ context.Context, _ image.Rectangle) (string, error) {
	return "", derrors.New(derrors.CodeNotSupported, "accurate re-reading is not needed on Windows")
}

// ReadLines captures region and has Windows.Media.Ocr read it a word at a
// time, in the user's profile languages, and splits each word into its
// characters by their ink (wordSymbols). An accurate read also reads it with
// the account's Chinese, Japanese or Korean engine, as macOS reads in the
// preferred one, since the profile engine drops a Chinese word or reads it as
// Latin noise. The fast read, which a keystroke waits on, stays the profile
// engine alone.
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

	// The wide engine lives on a thread of its own, so its read runs beside
	// the profile one. Canceling on return stops it when the profile read fails.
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

// accurateReadPreparation is nil. Windows.Media.Ocr compiles nothing on first use, so
// there is nothing to prepare.
func (a *Adapter) accurateReadPreparation() func() error { return nil }
