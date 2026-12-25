package recursivegrid

import (
	"image"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/recursivegrid"
)

// SubKeyPreviewCell is one labeled sub-cell of a cell's next depth preview.
type SubKeyPreviewCell struct {
	// Bounds is the sub-cell, in the same space as the parent cell.
	Bounds image.Rectangle

	// Label is the key that selects the sub-cell, or the configured
	// sub_key_preview_label_char when one is set.
	Label string
}

// PreviewsNextDepth reports whether a draw previews the next depth: preview is
// on, and the next depth has keys and a shape. Ask once per draw. At the
// deepest level the next layout is zero, so cells are drawn bare (#1297). A
// zero shape would also divide by zero in SubKeyPreviewCells.
func (s Style) PreviewsNextDepth(nextKeyCount int, nextDims domain.GridDimensions) bool {
	return s.subKeyPreview && nextKeyCount > 0 &&
		nextDims.Cols > 0 && nextDims.Rows > 0
}

// SubKeyPreviewFontSizeIn returns the preview font size and whether the
// preview shows. Same rule as LabelFontSizeIn, with
// sub_key_preview_font_size, sub_key_preview_autohide_multiplier and
// min_font_size. It fits a sub-cell, sized as SubKeyPreviewCells divides each
// cell (#1297). The smallest cell decides.
func (s Style) SubKeyPreviewFontSizeIn(
	scale float64,
	nextDims domain.GridDimensions,
	cells ...image.Rectangle,
) (float64, bool) {
	if !s.subKeyPreview || nextDims.Cols <= 0 || nextDims.Rows <= 0 {
		return 0, false
	}

	fit := badge.FontFit{
		Requested:  s.SubKeyPreviewFontSizeF(),
		Floor:      float64(s.minFontSize),
		Multiplier: s.subKeyPreviewAutohideMultiplier,
		Metrics:    s.subKeyPreviewMetrics,
	}

	// Same as FontFit.SizeAcross, without building a slice on every keypress.
	size, show := 0.0, false

	for _, cell := range cells {
		subCell := image.Rect(0, 0, cell.Dx()/nextDims.Cols, cell.Dy()/nextDims.Rows)

		fitted, fits := fit.SizeIn(subCell, scale)
		if !fits {
			return 0, false
		}

		if !show || fitted < size {
			size = fitted
		}

		show = true
	}

	return size, show
}

// SubKeyPreviewCells lays out the next depth's keys inside one cell, in
// reading order, using recursivegrid.ComputeGridCells. It returns only sub-cells
// with a key. The center of an odd by odd division is skipped, since the cell's
// own label sits there. Returns nil when PreviewsNextDepth is false.
//
// With fewer keys than sub-cells this labels what it can, while macOS
// (drawSubKeyPreviewInCellRect:) draws nothing. No config gets there, since
// recursivegrid.Manager drops mappings of the wrong length.
func (s Style) SubKeyPreviewCells(
	cell image.Rectangle,
	nextKeys []rune,
	nextDims domain.GridDimensions,
) []SubKeyPreviewCell {
	if !s.PreviewsNextDepth(len(nextKeys), nextDims) {
		return nil
	}

	subCells := recursivegrid.ComputeGridCells(cell, nextDims)
	blank := blankSubKeyPreviewIndex(nextDims)

	preview := make([]SubKeyPreviewCell, 0, len(subCells))

	for idx, subCell := range subCells {
		if idx == blank || idx >= len(nextKeys) {
			continue
		}

		label := s.subKeyPreviewLabelChar
		if label == "" {
			label = string(nextKeys[idx])
		}

		preview = append(preview, SubKeyPreviewCell{Bounds: subCell, Label: label})
	}

	return preview
}

// blankSubKeyPreviewIndex returns the center sub-cell when both next level
// dimensions are odd, or -1. macOS repeats this in
// drawSubKeyPreviewInCellRect: with no test (ADR 0007).
//
//nolint:mnd // the 2s are "odd?" and "the middle of", not tunable values.
func blankSubKeyPreviewIndex(dims domain.GridDimensions) int {
	if dims.Cols%2 != 1 || dims.Rows%2 != 1 {
		return -1
	}

	return (dims.Rows/2)*dims.Cols + dims.Cols/2
}
