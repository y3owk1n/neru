package recursivegrid

import (
	"image"
	"slices"

	"github.com/y3owk1n/neru/v2/internal/domain"
)

// gridState holds everything MoveDirection mutates, so a failed step can be
// rolled back.
type gridState struct {
	currentBounds image.Rectangle
	history       []image.Rectangle
	depth         int
	finalCell     Cell
	hasFinalCell  bool
}

// snapshot copies the mutable navigation state. history is cloned because
// Reset truncates the backing array in place.
func (qg *RecursiveGrid) snapshot() gridState {
	return gridState{
		currentBounds: qg.currentBounds,
		history:       slices.Clone(qg.history),
		depth:         qg.depth,
		finalCell:     qg.finalCell,
		hasFinalCell:  qg.hasFinalCell,
	}
}

// restore puts back a snapshot taken by snapshot.
func (qg *RecursiveGrid) restore(state gridState) {
	qg.currentBounds = state.currentBounds
	qg.history = state.history
	qg.depth = state.depth
	qg.finalCell = state.finalCell
	qg.hasFinalCell = state.hasFinalCell
}

// MoveDirection slides the selection count cells in dir at the current depth.
// It can cross into a neighboring parent cell, and the ancestor chain is
// rebuilt so backtracking still works. Movement stops at the screen edge, no
// wrapping. Counts below one count as one.
//
// Returns the resulting selection center and whether anything moved.
func (qg *RecursiveGrid) MoveDirection(dir domain.Direction, count int) (image.Point, bool) {
	count = max(count, 1)

	moved := false

	for range count {
		if !qg.moveOnce(dir) {
			break
		}

		moved = true
	}

	return qg.SelectionCenter(), moved
}

// moveOnce slides the selection one cell and reports whether it moved. On
// failure the grid is left untouched.
func (qg *RecursiveGrid) moveOnce(dir domain.Direction) bool {
	rect := qg.EffectiveBounds()
	if rect.Empty() {
		return false
	}

	deltaX, deltaY := dir.Delta()
	next := rect.Add(image.Point{X: deltaX * rect.Dx(), Y: deltaY * rect.Dy()})

	// rectCenter keeps the probe inside next. With one pixel cells an
	// unclamped center falls in the cell beyond and the walk drifts diagonally.
	target := rectCenter(next)

	// Stop at the screen edge. At depth 0 with no final cell the selection is
	// the whole screen, so this is always a no-op.
	if !target.In(qg.initialBounds) {
		return false
	}

	previous := qg.snapshot()

	// Walk down from the root to the target. ZoomToPoint uses each depth's
	// layout, so per-depth overrides and remainder cells come out right and
	// history matches the new position.
	qg.Reset()
	qg.ZoomToPoint(target, previous.depth)

	// Cells in a level can differ by a pixel, so the new path may bottom out
	// one level early. Refuse the move if the depth changed.
	if qg.depth != previous.depth {
		qg.restore(previous)

		return false
	}

	if previous.hasFinalCell {
		cell := qg.CellForPoint(target)
		if cell < 0 {
			qg.restore(previous)

			return false
		}

		qg.finalCell = cell
		qg.hasFinalCell = true
	}

	return true
}
