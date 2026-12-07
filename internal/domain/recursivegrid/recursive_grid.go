package recursivegrid

import (
	"image"

	"github.com/y3owk1n/neru/internal/domain"
)

const (
	// DefaultGridCols is the default recursive-grid column count.
	DefaultGridCols = 3
	// DefaultGridRows is the default recursive-grid row count.
	DefaultGridRows = 3
	// CenterDivisor halves a side to find a rectangle's center, as in
	// Min.X + Dx()/CenterDivisor.
	CenterDivisor = 2
)

// Cell is the index of a cell in the grid.
// For 3x3 grids: 0=TL, 1=TM, 2=TR, 3=ML, 4=MM, 5=MR, 6=BL, 7=BM, 8=BR.
// For CxR grids, indices 0 to (C*R-1) run left to right, top to bottom.
// The named constants (TopLeft, TopRight, etc.) only apply to 2x2 grids.
type Cell int

const (
	// TopLeft is the upper-left cell in a 2x2 grid (index 0).
	TopLeft Cell = iota
	// TopRight is the upper-right cell in a 2x2 grid (index 1).
	TopRight
	// BottomLeft is the lower-left cell in a 2x2 grid (index 2).
	BottomLeft
	// BottomRight is the lower-right cell in a 2x2 grid (index 3).
	BottomRight
)

// DefaultKeys is the default key mapping for a 3x3 grid, left to right, top to bottom.
const DefaultKeys = "rtyfghvbn"

// DefaultDimensions is the shape used when a configured one is unusable. A
// func so callers can't change it for everyone. Mirrors
// domain.SubgridDimensions.
func DefaultDimensions() domain.GridDimensions {
	return domain.GridDimensions{Rows: DefaultGridRows, Cols: DefaultGridCols}
}

// DepthLayout defines the grid dimensions for a specific recursion depth.
type DepthLayout struct {
	GridCols int
	GridRows int
}

// RecursiveGrid is the recursive grid state for cell-based navigation.
type RecursiveGrid struct {
	currentBounds image.Rectangle       // Current active area
	initialBounds image.Rectangle       // Original screen bounds
	depth         int                   // Current recursion depth
	maxDepth      int                   // Maximum allowed depth
	minSizeWidth  int                   // Minimum cell width in pixels
	minSizeHeight int                   // Minimum cell height in pixels
	dims          domain.GridDimensions // Default shape at depths with no override
	depthLayouts  map[int]DepthLayout   // Per-depth layout overrides (sparse)
	history       []image.Rectangle     // Stack of previous bounds for backtracking
	// finalCell is the cell picked once the grid can't divide further.
	// SelectCell then leaves currentBounds alone for backtracking, and this
	// field holds the real position.
	finalCell Cell
	// hasFinalCell reports whether finalCell holds a live selection.
	hasFinalCell bool
}

// NewRecursiveGridWithLayers creates a new recursive-grid with a specific shape
// and optional per-depth layout overrides. Pass nil for depthLayouts to use default dimensions at all depths.
//
// dims is one value so callers can't swap columns and rows (#1313).
func NewRecursiveGridWithLayers(
	screenBounds image.Rectangle,
	minSizeWidth, minSizeHeight, maxDepth int,
	dims domain.GridDimensions,
	depthLayouts map[int]DepthLayout,
) *RecursiveGrid {
	if depthLayouts == nil {
		depthLayouts = make(map[int]DepthLayout)
	}

	return &RecursiveGrid{
		currentBounds: screenBounds,
		initialBounds: screenBounds,
		depth:         0,
		maxDepth:      maxDepth,
		minSizeWidth:  minSizeWidth,
		minSizeHeight: minSizeHeight,
		dims:          dims,
		depthLayouts:  depthLayouts,
		history:       make([]image.Rectangle, 0, maxDepth),
	}
}

// LayoutForDepth returns the grid dimensions for the given depth.
// If a per-depth override exists, it is returned. Otherwise the defaults are used.
func (qg *RecursiveGrid) LayoutForDepth(depth int) DepthLayout {
	if layout, ok := qg.depthLayouts[depth]; ok {
		return layout
	}

	return DepthLayout{GridCols: qg.dims.Cols, GridRows: qg.dims.Rows}
}

// GridCols returns the number of grid columns for the current depth.
func (qg *RecursiveGrid) GridCols() int {
	return qg.LayoutForDepth(qg.depth).GridCols
}

// GridRows returns the number of grid rows for the current depth.
func (qg *RecursiveGrid) GridRows() int {
	return qg.LayoutForDepth(qg.depth).GridRows
}

// ComputeGridCells splits bounds into dims cells with no gaps. Spare pixels go
// one each to the first cells, so cells in a level differ by at most 1 pixel.
// Divide() and the platform overlay renderers use this for cell positions.
//
// dims is one value so the counts can't be transposed (#1294). Don't merge
// with grid.SubgridCells, which rounds each break. Merging would move where a
// key sends the cursor.
func ComputeGridCells(bounds image.Rectangle, dims domain.GridDimensions) []image.Rectangle {
	rows, cols := dims.Rows, dims.Cols

	baseW := bounds.Dx() / cols
	baseH := bounds.Dy() / rows
	remW := bounds.Dx() % cols
	remH := bounds.Dy() % rows

	cells := make([]image.Rectangle, dims.CellCount())

	currentY := bounds.Min.Y
	for row := range rows {
		currentX := bounds.Min.X

		cellH := baseH
		if row < remH {
			cellH++
		}

		for col := range cols {
			cellW := baseW
			if col < remW {
				cellW++
			}

			idx := row*cols + col
			cells[idx] = image.Rect(currentX, currentY, currentX+cellW, currentY+cellH)
			currentX += cellW
		}

		currentY += cellH
	}

	return cells
}

// Divide splits the current bounds into cells based on grid dimensions for the current depth.
// Cells run left to right, top to bottom. See ComputeGridCells.
func (qg *RecursiveGrid) Divide() []image.Rectangle {
	layout := qg.LayoutForDepth(qg.depth)

	// The only place columns and rows are paired. The non-square Divide tests
	// catch a transposition.
	return ComputeGridCells(
		qg.currentBounds,
		domain.GridDimensions{Rows: layout.GridRows, Cols: layout.GridCols},
	)
}

// rectCenter returns the center of rect, rounded to the nearest pixel and
// clamped inside rect. Without the clamp a 1px side rounds onto the exclusive
// Max edge, which is the next cell. The default minimum cell size of 1 hits
// this.
func rectCenter(rect image.Rectangle) image.Point {
	center := image.Point{
		X: rect.Min.X + divRound(rect.Dx(), CenterDivisor),
		Y: rect.Min.Y + divRound(rect.Dy(), CenterDivisor),
	}

	if rect.Empty() {
		return center
	}

	return clampToRect(center, rect)
}

// clampToRect pulls point inside rect. rect must not be empty.
func clampToRect(point image.Point, rect image.Rectangle) image.Point {
	return image.Point{
		X: min(max(point.X, rect.Min.X), rect.Max.X-1),
		Y: min(max(point.Y, rect.Min.Y), rect.Max.Y-1),
	}
}

// SelectCell narrows the active area to the selected cell.
// Returns the center point of the selected cell and whether the selection is complete.
// When the grid cannot be divided further (min size or max depth), the selection completes
// and currentBounds is left unchanged so that backtrack restores the correct ancestor bounds.
func (qg *RecursiveGrid) SelectCell(cell Cell) (image.Point, bool) {
	cells := qg.Divide()
	idx := int(cell)

	// An invalid cell returns the center of the current bounds.
	if idx >= len(cells) || idx < 0 {
		return qg.CurrentCenter(), true
	}

	selected := cells[idx]

	center := rectCenter(selected)

	if !qg.CanDivide() {
		qg.finalCell = cell
		qg.hasFinalCell = true

		return center, true
	}

	// Save current bounds for backtracking
	qg.history = append(qg.history, qg.currentBounds)
	qg.currentBounds = selected
	qg.depth++

	return center, false
}

// CanDivide checks if the current bounds can be divided further.
// Returns false when the cell would be smaller than minSize or maxDepth is reached.
func (qg *RecursiveGrid) CanDivide() bool {
	if qg.depth >= qg.maxDepth {
		return false
	}

	layout := qg.LayoutForDepth(qg.depth)
	cellWidth := qg.currentBounds.Dx() / layout.GridCols
	cellHeight := qg.currentBounds.Dy() / layout.GridRows

	return cellWidth >= qg.minSizeWidth && cellHeight >= qg.minSizeHeight
}

// CurrentCenter returns the center point of the current bounds, rounded to nearest pixel.
func (qg *RecursiveGrid) CurrentCenter() image.Point {
	return rectCenter(qg.currentBounds)
}

// EffectiveBounds returns the final cell once the grid bottoms out, otherwise
// the current bounds. Movement within a depth steps by this.
func (qg *RecursiveGrid) EffectiveBounds() image.Rectangle {
	if qg.hasFinalCell {
		return qg.CellBounds(qg.finalCell)
	}

	return qg.currentBounds
}

// SelectionCenter returns the center of EffectiveBounds.
func (qg *RecursiveGrid) SelectionCenter() image.Point {
	return rectCenter(qg.EffectiveBounds())
}

// HasFinalCell reports whether a final, indivisible cell has been selected.
func (qg *RecursiveGrid) HasFinalCell() bool {
	return qg.hasFinalCell
}

// CurrentBounds returns the current active bounds.
func (qg *RecursiveGrid) CurrentBounds() image.Rectangle {
	return qg.currentBounds
}

// InitialBounds returns the original screen bounds.
func (qg *RecursiveGrid) InitialBounds() image.Rectangle {
	return qg.initialBounds
}

// CurrentDepth returns the current recursion depth.
func (qg *RecursiveGrid) CurrentDepth() int {
	return qg.depth
}

// MaxDepth returns the maximum allowed recursion depth.
func (qg *RecursiveGrid) MaxDepth() int {
	return qg.maxDepth
}

// SetMinSize sets the minimum cell size in the bounds' pixels. Reset it after
// remapping to a screen with another display scale.
func (qg *RecursiveGrid) SetMinSize(width, height int) {
	qg.minSizeWidth = width
	qg.minSizeHeight = height
}

// MinSizeWidth returns the minimum cell width.
func (qg *RecursiveGrid) MinSizeWidth() int {
	return qg.minSizeWidth
}

// MinSizeHeight returns the minimum cell height.
func (qg *RecursiveGrid) MinSizeHeight() int {
	return qg.minSizeHeight
}

// Backtrack returns to the previous bounds (undo last selection).
// Returns true if backtracking was successful, false if there's no history.
func (qg *RecursiveGrid) Backtrack() bool {
	if len(qg.history) == 0 {
		return false
	}

	// Pop last bounds from history
	lastIndex := len(qg.history) - 1
	qg.currentBounds = qg.history[lastIndex]
	qg.history = qg.history[:lastIndex]
	qg.depth--
	qg.clearFinalCell()

	return true
}

// HasHistory returns true if there's backtrack history available.
func (qg *RecursiveGrid) HasHistory() bool {
	return len(qg.history) > 0
}

// Reset restores the grid to its initial state.
func (qg *RecursiveGrid) Reset() {
	qg.currentBounds = qg.initialBounds
	qg.depth = 0
	qg.history = qg.history[:0]
	qg.clearFinalCell()
}

// RemapToNewBounds scales history and currentBounds from the old initial
// bounds to newBounds, keeping depth and progress. Used on screen changes.
func (qg *RecursiveGrid) RemapToNewBounds(newBounds image.Rectangle) {
	oldInitial := qg.initialBounds
	for i, h := range qg.history {
		qg.history[i] = remapRect(h, oldInitial, newBounds)
	}

	qg.currentBounds = remapRect(qg.currentBounds, oldInitial, newBounds)
	qg.initialBounds = newBounds
}

// remapRect proportionally maps r from the coordinate space of oldRef into newRef.
// Rounded division limits drift across repeated screen changes.
func remapRect(rect, oldRef, newRef image.Rectangle) image.Rectangle {
	oldW := oldRef.Dx()
	oldH := oldRef.Dy()

	if oldW == 0 || oldH == 0 {
		return newRef
	}

	// Express rect's edges as fractions of oldRef, then scale to newRef.
	// divRound keeps the error per remap under 0.5px.
	minX := newRef.Min.X + divRound((rect.Min.X-oldRef.Min.X)*newRef.Dx(), oldW)
	minY := newRef.Min.Y + divRound((rect.Min.Y-oldRef.Min.Y)*newRef.Dy(), oldH)
	maxX := newRef.Min.X + divRound((rect.Max.X-oldRef.Min.X)*newRef.Dx(), oldW)
	maxY := newRef.Min.Y + divRound((rect.Max.Y-oldRef.Min.Y)*newRef.Dy(), oldH)

	return image.Rect(minX, minY, maxX, maxY)
}

// divRound divides numerator by denominator, rounding to the nearest integer.
func divRound(numerator, denominator int) int {
	if denominator == 0 {
		return 0
	}

	if (numerator < 0) != (denominator < 0) {
		return (numerator - denominator/2) / denominator
	}

	return (numerator + denominator/2) / denominator
}

// CellBounds returns the bounds for a cell without selecting it.
func (qg *RecursiveGrid) CellBounds(q Cell) image.Rectangle {
	cells := qg.Divide()
	idx := int(q)

	if idx < 0 || idx >= len(cells) {
		return qg.currentBounds
	}

	return cells[idx]
}

// CellForPoint returns the cell index containing the given point.
// Returns -1 if the point is outside the current bounds.
func (qg *RecursiveGrid) CellForPoint(point image.Point) Cell {
	if !point.In(qg.currentBounds) {
		return -1
	}

	cells := qg.Divide()
	for i, cell := range cells {
		if point.In(cell) {
			return Cell(i)
		}
	}

	return -1
}

// ZoomToPoint automatically selects cells at each depth level that contain
// the given point, up to the target depth. If the grid cannot be divided
// further (min size or max depth), zooming stops early. Returns the final
// center point and whether the selection is complete.
func (qg *RecursiveGrid) ZoomToPoint(point image.Point, targetDepth int) (image.Point, bool) {
	for qg.depth < targetDepth {
		if !qg.CanDivide() {
			return qg.CurrentCenter(), true
		}

		cell := qg.CellForPoint(point)
		if cell < 0 {
			return qg.CurrentCenter(), true
		}

		center, isComplete := qg.SelectCell(cell)
		if isComplete {
			return center, true
		}
	}

	return qg.CurrentCenter(), false
}

// clearFinalCell drops any final cell selection.
func (qg *RecursiveGrid) clearFinalCell() {
	qg.finalCell = 0
	qg.hasFinalCell = false
}
