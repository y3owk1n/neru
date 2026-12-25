package vision

import (
	"fmt"
	"image"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// recognizedWord is one run of text an OCR engine reported. Bounds are in the
// captured image's pixels, origin at its top-left. regionsFromWords maps them
// to the screen.
//
// Text is screen content. Never log it or write it anywhere.
type recognizedWord struct {
	Text   string
	Bounds image.Rectangle
	// Confidence is 0..1, like minimum_confidence. Engines reporting
	// percentages normalize first.
	Confidence float64
}

// regionsFromWords maps recognized words to global coordinates and drops
// blank or low confidence ones.
//
// region is the requested capture in global unscaled pixels. imageBounds is
// what came back, which can be larger. Wayland captures in physical pixels and
// a 2x output returns twice the size (see screencapture_common.go). The ratio
// is the output scale.
//
// minConfidence is inclusive. An empty region or image returns nil.
func regionsFromWords(
	words []recognizedWord,
	region image.Rectangle,
	imageBounds image.Rectangle,
	minConfidence float64,
) []DetectedRegion {
	if region.Empty() || imageBounds.Empty() {
		return nil
	}

	scaleX := float64(imageBounds.Dx()) / float64(region.Dx())
	scaleY := float64(imageBounds.Dy()) / float64(region.Dy())

	regions := make([]DetectedRegion, 0, len(words))

	for _, word := range words {
		if strings.TrimSpace(word.Text) == "" {
			continue
		}

		if word.Confidence < minConfidence {
			continue
		}

		bounds := image.Rect(
			region.Min.X+int(float64(word.Bounds.Min.X)/scaleX),
			region.Min.Y+int(float64(word.Bounds.Min.Y)/scaleY),
			region.Min.X+int(float64(word.Bounds.Max.X)/scaleX),
			region.Min.Y+int(float64(word.Bounds.Max.Y)/scaleY),
		).Intersect(region)

		if bounds.Empty() {
			continue
		}

		regions = append(regions, DetectedRegion{
			Bounds: bounds,
			Label:  word.Text,
			Score:  word.Confidence,
			IsText: true,
		})
	}

	return regions
}

// elementsFromRegions turns classified regions into elements. The second
// result counts dropped regions, so callers can log a count and never the
// labels, which are screen text.
func elementsFromRegions(
	regions []DetectedRegion,
	classifier *regionClassifier,
) ([]*element.Element, int) {
	elements := make([]*element.Element, 0, len(regions))
	skipped := 0

	for _, region := range regions {
		if region.Bounds.Empty() {
			skipped++

			continue
		}

		role, clickable := classifier.Classify(region)

		opts := []element.Option{element.WithSource(element.SourceVision)}
		if clickable {
			opts = append(opts, element.WithClickable(true))
		}

		if region.Label != "" {
			opts = append(opts,
				element.WithTitle(region.Label),
				element.WithSearchText(region.Label),
			)
		}

		elem, err := element.NewElement(
			element.ID("vision-"+regionBoundsKey(region.Bounds)),
			region.Bounds,
			element.Role(role),
			opts...,
		)
		if err != nil {
			skipped++

			continue
		}

		elements = append(elements, elem)
	}

	return elements, skipped
}

// regionBoundsKey returns a stable ID key for r, so a control keeps its hint
// across refreshes.
func regionBoundsKey(r image.Rectangle) string {
	return fmt.Sprintf("%d-%d-%d-%d", r.Min.X, r.Min.Y, r.Max.X, r.Max.Y)
}
