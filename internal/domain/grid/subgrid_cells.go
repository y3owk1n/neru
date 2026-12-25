package grid

import (
	"image"

	"github.com/y3owk1n/neru/v2/internal/domain"
)

// roundingFactor rounds a positive quotient to the nearest pixel before
// truncation.
const roundingFactor = 0.5

// SubgridCells divides one cell into its subgrid rectangles, left to right
// then top to bottom. Index i is the cell for the SubgridKeys key at index i.
// The manager and the overlays both use it, so a cell is clicked where it's
// drawn.
//
// Breaks are rounded to the pixel, and uneven columns differ by at most one
// pixel. The last break is the cell's far edge, so no strip is left over.
// dims is one value so rows and cols can't be swapped (#1294). See
// recursivegrid.ComputeGridCells for how the two divisions differ.
//
// Zero rows or cols gives no cells.
func SubgridCells(bounds image.Rectangle, dims domain.GridDimensions) []image.Rectangle {
	rows, cols := dims.Rows, dims.Cols
	if rows < 1 || cols < 1 {
		return nil
	}

	xBreaks := make([]int, cols+1)
	yBreaks := make([]int, rows+1)

	for index := range xBreaks {
		xBreaks[index] = bounds.Min.X + roundedBreak(index, bounds.Dx(), cols)
	}

	for index := range yBreaks {
		yBreaks[index] = bounds.Min.Y + roundedBreak(index, bounds.Dy(), rows)
	}

	xBreaks[cols] = bounds.Max.X
	yBreaks[rows] = bounds.Max.Y

	cells := make([]image.Rectangle, 0, dims.CellCount())

	for row := range rows {
		for col := range cols {
			cells = append(cells, image.Rect(
				xBreaks[col], yBreaks[row],
				xBreaks[col+1], yBreaks[row+1],
			))
		}
	}

	return cells
}

// roundedBreak is the offset of the index'th of divisions evenly spaced breaks
// across length, rounded to the nearest pixel.
func roundedBreak(index, length, divisions int) int {
	return int(float64(index)*float64(length)/float64(divisions) + roundingFactor)
}
