package segment

import (
	"context"
	"image"
	"math"

	pixels "github.com/y3owk1n/neru/v2/internal/adapter/vision/frame"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// inkStep is the smallest per-channel step between neighbors that counts as
// an edge. Low enough to catch a 1px border a few shades off its background.
const inkStep = 8

// Detect returns likely hint target boxes in img, in logical pixels from the
// frame's top left. targets is one of domain.SegmentTargets. scale is frame
// pixels per logical pixel. The frame is downsampled by its whole part and
// size rules scale by the rest. An empty frame is an error. A frame with no
// targets returns nothing and no error. ctx is checked between stages.
func Detect(
	ctx context.Context,
	img *image.RGBA,
	scale float64,
	targets string,
) ([]image.Rectangle, error) {
	if img == nil || img.Rect.Dx() <= 0 || img.Rect.Dy() <= 0 {
		return nil, derrors.New(
			derrors.CodeInvalidInput,
			"segment detection needs a non-empty frame",
		)
	}

	if scale <= 0 {
		scale = 1
	}

	frame := img

	// Whole factors only, so a 150% frame stays at full resolution.
	factor := int(scale)
	if factor > 1 {
		frame = pixels.Downsample(img, factor)
		scale /= float64(factor)
	}

	width, height := frame.Rect.Dx(), frame.Rect.Dy()
	lim := newLimits(scale, targets)

	steps := stepValues(frame, width, height)
	mask := stepMask(steps)

	err := checkDeadline(ctx)
	if err != nil {
		return nil, err
	}

	comps, ink := components(mask, width, height)

	// If texture raised a tile's threshold, relabel with the quieter mask but
	// keep the plain one inside pictures so avatars stay whole. Photos are
	// relabeled for what is drawn on them.
	photos, anyPhoto := densePhotos(comps, lim)
	quiet, raised := noiseMask(steps, width, height)

	if raised {
		keepWithin(quiet, mask, width, densePictures(comps, lim))
		mask = quiet
	}

	if anyPhoto {
		remaskPhotos(steps, mask, width, ink, photos)
	}

	if raised || anyPhoto {
		comps, ink = components(mask, width, height)
	}

	err = checkDeadline(ctx)
	if err != nil {
		return nil, err
	}

	measure(frame, comps, ink)

	rects := classify(comps, lim)

	// Return nothing once the deadline has passed.
	err = checkDeadline(ctx)
	if err != nil {
		return nil, err
	}

	for i, rect := range rects {
		rects[i] = toLogical(rect, scale)
	}

	return rects, nil
}

func checkDeadline(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return derrors.Wrap(ctx.Err(), derrors.CodeContextCanceled, "segment detection canceled")
	default:
		return nil
	}
}

// toLogical divides rect by scale, rounding outward so it never cuts ink.
func toLogical(rect image.Rectangle, scale float64) image.Rectangle {
	if scale == 1 {
		return rect
	}

	return image.Rect(
		int(math.Floor(float64(rect.Min.X)/scale)),
		int(math.Floor(float64(rect.Min.Y)/scale)),
		int(math.Ceil(float64(rect.Max.X)/scale)),
		int(math.Ceil(float64(rect.Max.Y)/scale)),
	)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}

	return v
}
