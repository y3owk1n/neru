package vision

import (
	"context"
	"fmt"
	"image"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// detectionFrame is one capture for a pixel detector. origin is the frame's
// top-left on the desktop and scale is frame pixels per logical pixel. The
// frame may be wider than region (macOS can fall back to the whole display),
// never narrower.
type detectionFrame struct {
	img    *image.RGBA
	origin image.Point
	region image.Rectangle
	scale  float64
}

// detectionRegion checks ctx and refuses an empty region, which a capture
// would read as the whole screen.
func detectionRegion(
	ctx context.Context,
	screenBounds image.Rectangle,
	detector string,
) (image.Rectangle, error) {
	select {
	case <-ctx.Done():
		return image.Rectangle{}, derrors.Wrap(
			ctx.Err(),
			derrors.CodeContextCanceled,
			"operation canceled",
		)
	default:
	}

	region := screenBounds.Canon()
	if region.Empty() {
		return image.Rectangle{}, derrors.Newf(
			derrors.CodeActionFailed,
			"%s detection needs a region to read, but %v is empty",
			detector,
			screenBounds,
		)
	}

	return region, nil
}

// targetElements turns frame-relative logical rects into clickable buttons in
// global coordinates, clipped to frame.region.
func targetElements(
	frame detectionFrame,
	rects []image.Rectangle,
	source element.Source,
) []*element.Element {
	elements := make([]*element.Element, 0, len(rects))

	for _, rect := range rects {
		bounds := rect.Add(frame.origin).Intersect(frame.region)
		if bounds.Empty() {
			continue
		}

		elementID := element.ID(fmt.Sprintf(
			"%s-%d-%d-%d-%d",
			source,
			bounds.Min.X,
			bounds.Min.Y,
			bounds.Dx(),
			bounds.Dy(),
		))

		elem, err := element.NewElement(
			elementID,
			bounds,
			element.RoleButton,
			element.WithClickable(true),
			element.WithSource(source),
		)
		if err != nil {
			continue
		}

		elements = append(elements, elem)
	}

	return elements
}
