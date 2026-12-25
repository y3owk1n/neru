package vision

import (
	"cmp"
	"context"
	"image"
	"slices"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/vision/contour"
	"github.com/y3owk1n/neru/v2/internal/config"
)

// rectangleParams are the contour detector's default thresholds. hints.vision
// only adds the rectangle_* filters. hints.contour tunes the contour strategy
// alone.
var rectangleParams = contour.Params{
	EdgeLowThreshold:  config.DefaultContourEdgeLowThreshold,
	EdgeHighThreshold: config.DefaultContourEdgeHighThreshold,
	MinTargetWidth:    config.DefaultContourMinTargetWidth,
	MinTargetHeight:   config.DefaultContourMinTargetHeight,
	MaxTargetWidth:    config.DefaultContourMaxTargetWidth,
	MaxTargetHeight:   config.DefaultContourMaxTargetHeight,
	FlatLineHeight:    config.DefaultContourFlatLineHeight,
	ContainerHeight:   config.DefaultContourContainerHeight,
	SameCenterSlack:   config.DefaultContourSameCenterSlack,
	SquareIconSize:    config.DefaultContourSquareIconSize,
	SquareIconSlack:   config.DefaultContourSquareIconSlack,
}

// rectangleRegions finds button shapes in frame with the contour detector and
// returns those the rectangle_* filters keep, in global coordinates.
//
// rectangle_min_size is a fraction of the region's shorter side. Aspect is
// width over height. The detector scores nothing, so every box scores 1 and
// rectangle_max_candidates keeps the largest.
func rectangleRegions(
	ctx context.Context,
	frame *image.RGBA,
	region image.Rectangle,
	cfg config.HintsVisionConfig,
) ([]DetectedRegion, error) {
	scale := float64(frame.Rect.Dy()) / float64(region.Dy())

	rects, err := contour.Detect(ctx, frame, scale, rectangleParams)
	if err != nil {
		return nil, err
	}

	minSide := cfg.RectangleMinSize * float64(min(region.Dx(), region.Dy()))
	regions := make([]DetectedRegion, 0, len(rects))

	for _, rect := range rects {
		bounds := rect.Add(region.Min).Intersect(region)
		if bounds.Empty() {
			continue
		}

		width, height := float64(bounds.Dx()), float64(bounds.Dy())
		aspect := width / height

		if min(width, height) < minSide ||
			aspect < cfg.RectangleMinAspect || aspect > cfg.RectangleMaxAspect {
			continue
		}

		regions = append(regions, DetectedRegion{Bounds: bounds, Score: 1})
	}

	slices.SortStableFunc(regions, func(a, b DetectedRegion) int {
		return cmp.Compare(area(b.Bounds), area(a.Bounds))
	})

	if len(regions) > cfg.RectangleMaxCandidates {
		regions = regions[:cfg.RectangleMaxCandidates]
	}

	return regions, nil
}

// withoutTextOverlap removes rectangles that overlap a text region by IoU, lie
// mostly inside one, or have a label filling at least labelShare of them (a
// button outline around its text). The text region keeps its label for hint
// search.
func withoutTextOverlap(
	rects []DetectedRegion,
	text []DetectedRegion,
	iouThreshold float64,
) []DetectedRegion {
	if iouThreshold <= 0 {
		iouThreshold = config.DefaultVisionMergeIOUThreshold
	}

	kept := rects[:0]

	for _, rect := range rects {
		covered := slices.ContainsFunc(text, func(word DetectedRegion) bool {
			inside := area(rect.Bounds.Intersect(word.Bounds))

			return intersectionOverUnion(rect.Bounds, word.Bounds) >= iouThreshold ||
				float64(inside) >= mostlyInside*float64(area(rect.Bounds)) ||
				(inside == area(word.Bounds) && float64(inside) >= labelShare*float64(area(rect.Bounds)))
		})
		if !covered {
			kept = append(kept, rect)
		}
	}

	return kept
}

// mostlyInside is the share of a rectangle a text region must cover for the
// rectangle to count as part of the text, and labelShare the share of a
// rectangle a text region inside it must fill to be its label.
const (
	mostlyInside = 0.5
	labelShare   = 0.25
)

// startRectangles runs rectangleRegions in the background, bounded by
// request_timeout_ms, while text recognition runs. Does nothing unless
// hints.vision.detect_rectangles is on. The returned func waits for the result.
// A caller with text results can ignore the error.
func (a *Adapter) startRectangles(
	ctx context.Context,
	frame *image.RGBA,
	region image.Rectangle,
	cfg config.HintsVisionConfig,
) func() ([]DetectedRegion, error) {
	if !cfg.DetectRectangles {
		return func() ([]DetectedRegion, error) { return nil, nil }
	}

	type result struct {
		regions []DetectedRegion
		err     error
	}

	done := make(chan result, 1)

	go func() {
		ctx, cancel := context.WithTimeout(
			ctx,
			time.Duration(cfg.RequestTimeoutMS)*time.Millisecond,
		)
		defer cancel()

		started := time.Now()

		regions, err := rectangleRegions(ctx, frame, region, cfg)
		if err != nil {
			a.logger.Debug("Rectangle detection failed",
				zap.Duration("duration", time.Since(started)), zap.Error(err))
		} else {
			a.logger.Debug("Rectangle detection complete",
				zap.Duration("duration", time.Since(started)),
				zap.Int("rectangles", len(regions)))
		}

		done <- result{regions, err}
	}()

	return func() ([]DetectedRegion, error) {
		found := <-done

		return found.regions, found.err
	}
}

func area(rect image.Rectangle) int {
	return rect.Dx() * rect.Dy()
}
