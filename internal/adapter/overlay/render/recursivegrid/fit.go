package recursivegrid

import (
	"image"

	"github.com/y3owk1n/neru/v2/internal/domain"
)

// FittedSizes holds the label and sub-key preview font sizes for one draw,
// and whether each is shown. Every cell in a draw shares them.
type FittedSizes struct {
	LabelSize   float64
	ShowLabel   bool
	PreviewSize float64
	ShowPreview bool
}

// FitDraw fits the labels and the preview to the cells of a settled draw.
// cells are in device pixels and scale is device pixels per font unit.
func (s Style) FitDraw(
	scale float64,
	cells []image.Rectangle,
	nextDims domain.GridDimensions,
) FittedSizes {
	var fitted FittedSizes

	fitted.LabelSize, fitted.ShowLabel = s.LabelFontSizeIn(scale, cells...)
	fitted.PreviewSize, fitted.ShowPreview = s.SubKeyPreviewFontSizeIn(scale, nextDims, cells...)

	return fitted
}

// FitTransition returns sizes that fit both the start and end cells, so every
// frame uses one font and nothing overflows. Text that either end can't hold
// stays hidden until the transition ends.
func (s Style) FitTransition(
	scale float64,
	fromCells, toCells []image.Rectangle,
	nextDims domain.GridDimensions,
) FittedSizes {
	// Fit each end and keep the smaller, to skip joining the slices.
	held := s.FitDraw(scale, fromCells, nextDims)
	settled := s.FitDraw(scale, toCells, nextDims)

	return FittedSizes{
		LabelSize:   min(held.LabelSize, settled.LabelSize),
		ShowLabel:   held.ShowLabel && settled.ShowLabel,
		PreviewSize: min(held.PreviewSize, settled.PreviewSize),
		ShowPreview: held.ShowPreview && settled.ShowPreview,
	}
}
