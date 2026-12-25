package recursivegrid

import "github.com/y3owk1n/neru/v2/internal/domain"

// Limits a recursive-grid shape must clear. Only UsableDimensions applies them.
const (
	// MinGridDimension is the minimum allowed value for grid columns or rows.
	MinGridDimension = 1
	// MinUsableCellCount is the fewest cells a recursive grid can narrow with.
	// One cell selects the whole region, so it never bottoms out.
	MinUsableCellCount = 2
)

// UsableDimensions returns the shape to use and whether it's the one given.
// Fewer than MinGridDimension columns or rows, or fewer than
// MinUsableCellCount cells, can't narrow anything, so the whole pair is
// replaced with DefaultDimensions() and the second return is false.
//
// The only implementation of the fallback (ADR 0007, #1345). Callers that get
// false should also switch to DefaultKeys. config.ValidateRecursiveGrid
// rejects such shapes at load, and
// TestRecursiveGridFrame_DegenerateShape
// (internal/app/modes) fails if a backend sees one.
func UsableDimensions(dims domain.GridDimensions) (domain.GridDimensions, bool) {
	if dims.Cols < MinGridDimension || dims.Rows < MinGridDimension ||
		dims.CellCount() < MinUsableCellCount {
		return DefaultDimensions(), false
	}

	return dims, true
}
