//go:build darwin || linux || windows

package vision

import (
	"context"
	"image"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/vision/frame"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/element"
)

// Every platform answers DetectElements alike. The platform captures the
// frame (captureText), yomi reads its text (yomi_read.go), and the pure-Go
// contour detector finds button shapes in the same frame (rectangles.go), the
// two running at once.
//
// Recognized text is screen content. It goes to element title and search text
// only. Never log it.

// readTextPadding widens a hint's box before ReadText captures it. A segment
// box ends at its glyphs, and yomi misses glyphs cut at the edge.
const readTextPadding = 4

// ReadText captures rect and returns the text in it, lines joined by spaces.
// Empty when it holds none.
func (a *Adapter) ReadText(ctx context.Context, rect image.Rectangle) (string, error) {
	region, err := detectionRegion(ctx, rect, "text")
	if err != nil {
		return "", err
	}

	img, _, scale, err := a.captureText(ctx, region.Inset(-readTextPadding))
	if err != nil {
		return "", err
	}

	lines, err := readYomi(ctx, img, scale)
	if err != nil {
		return "", err
	}

	words := yomiWords(lines, false)
	texts := make([]string, len(words))

	for i, word := range words {
		texts[i] = word.Text
	}

	return strings.Join(texts, " "), nil
}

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

	img, region, scale, err := a.captureText(ctx, region)
	if err != nil {
		return nil, err
	}

	return a.detectInFrame(ctx, img, region, scale, cfg, splitWord)
}

// detectInFrame finds the text and button shapes in img, a capture of region
// with its text drawn at scale pixels per point, as DetectElements does after
// capturing.
func (a *Adapter) detectInFrame(
	ctx context.Context,
	img *image.RGBA,
	region image.Rectangle,
	scale float64,
	cfg config.HintsVisionConfig,
	splitWord bool,
) ([]*element.Element, error) {
	// Canceling on return stops the rectangle pass when the text half fails.
	rectCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// The contour detector was tuned on one pixel per point, and a 2x frame
	// takes it about four times as long while it competes with the text read
	// for the same cores, so it gets the frame box-filtered down.
	rectFrame := img
	if factor := wholeScale(frameScale(img, region)); factor > 1 {
		rectFrame = frame.Downsample(img, factor)
	}

	rectangles := a.startRectangles(rectCtx, rectFrame, region, cfg)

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
		lines, readErr := readYomi(readCtx, img, scale)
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
