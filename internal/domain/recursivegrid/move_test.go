package recursivegrid_test

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/recursivegrid"
)

// newMoveGrid builds a 900x900 grid divided 3x3 at every depth, so depth 1
// cells are 300px and depth 2 cells are 100px.
func newMoveGrid() *recursivegrid.RecursiveGrid {
	return recursivegrid.NewRecursiveGridWithLayers(
		image.Rect(0, 0, 900, 900),
		1, 1, 10, domain.GridDimensions{Rows: 3, Cols: 3},
		nil,
	)
}

// descend selects cells in order, failing if the grid bottoms out early.
func descend(t *testing.T, grid *recursivegrid.RecursiveGrid, cells ...recursivegrid.Cell) {
	t.Helper()

	for _, cell := range cells {
		_, complete := grid.SelectCell(cell)
		require.False(t, complete, "grid bottomed out before the test could set up")
	}
}

func TestRecursiveGrid_MoveAncestors(t *testing.T) {
	grid := newMoveGrid()
	// Depth 1 top left, then its top right, (200,0)-(300,100). The cell to the
	// right sits under another depth 1 parent.
	descend(t, grid, 0, 2)
	require.Equal(t, image.Rect(200, 0, 300, 100), grid.CurrentBounds())

	center, moved := grid.MoveDirection(domain.DirectionRight, 1)
	require.True(t, moved, "crossing a parent boundary should succeed")
	assert.Equal(t, image.Rect(300, 0, 400, 100), grid.CurrentBounds())
	assert.Equal(t, image.Point{X: 350, Y: 50}, center)
	assert.Equal(t, 2, grid.CurrentDepth())

	// The ancestor chain follows into the new parent, or backtracking would show
	// a region that no longer holds the current bounds.
	require.True(t, grid.Backtrack(), "history should still be intact after a move")
	assert.Equal(t, image.Rect(300, 0, 600, 300), grid.CurrentBounds())
	assert.Equal(t, 1, grid.CurrentDepth())

	require.True(t, grid.Backtrack())
	assert.Equal(t, image.Rect(0, 0, 900, 900), grid.CurrentBounds())
	assert.Equal(t, 0, grid.CurrentDepth())
}

func TestRecursiveGrid_MoveAtDepthZero(t *testing.T) {
	grid := newMoveGrid()

	// At depth 0 the selection is the whole screen, so one screen width is
	// always outside.
	for _, dir := range []domain.Direction{
		domain.DirectionLeft,
		domain.DirectionRight,
		domain.DirectionUp,
		domain.DirectionDown,
	} {
		_, moved := grid.MoveDirection(dir, 1)

		assert.Falsef(t, moved, "move %s at depth 0 should be a no-op", dir)
		assert.Equal(t, image.Rect(0, 0, 900, 900), grid.CurrentBounds())
	}
}

func TestRecursiveGrid_MoveCount(t *testing.T) {
	tests := []struct {
		name      string
		direction domain.Direction
		count     int
		want      image.Rectangle
		wantMoved bool
	}{
		{
			name:      "two cells right",
			direction: domain.DirectionRight,
			count:     2,
			want:      image.Rect(200, 0, 300, 100),
			wantMoved: true,
		},
		{
			name:      "four cells down crosses a parent",
			direction: domain.DirectionDown,
			count:     4,
			want:      image.Rect(0, 400, 100, 500),
			wantMoved: true,
		},
		{
			name:      "count below one is treated as one",
			direction: domain.DirectionRight,
			count:     0,
			want:      image.Rect(100, 0, 200, 100),
			wantMoved: true,
		},
		{
			name:      "a move that cannot take its first step reports no movement",
			direction: domain.DirectionUp,
			count:     3,
			want:      image.Rect(0, 0, 100, 100),
			wantMoved: false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			grid := newMoveGrid()
			descend(t, grid, 0, 0)

			_, moved := grid.MoveDirection(testCase.direction, testCase.count)

			assert.Equal(t, testCase.wantMoved, moved)
			assert.Equal(t, testCase.want, grid.CurrentBounds())
			assert.Equal(t, 2, grid.CurrentDepth())
		})
	}
}

func TestRecursiveGrid_MovePartialCount(t *testing.T) {
	grid := newMoveGrid()
	descend(t, grid, 0, 0)

	// Nine 100px cells per row, so only eight of twenty steps fit.
	_, moved := grid.MoveDirection(domain.DirectionRight, 20)

	assert.True(t, moved, "a partially applied move still counts as movement")
	assert.Equal(t, image.Rect(800, 0, 900, 100), grid.CurrentBounds(),
		"movement should stop on the last cell inside the screen")
}

func TestRecursiveGrid_MovePerDepthLayouts(t *testing.T) {
	// Depth 1 splits 2x2, so a depth 2 cell is 150px. Movement must read the
	// layout of each depth it walks.
	grid := recursivegrid.NewRecursiveGridWithLayers(
		image.Rect(0, 0, 900, 900),
		1, 1, 10, domain.GridDimensions{Rows: 3, Cols: 3},
		map[int]recursivegrid.DepthLayout{1: {GridCols: 2, GridRows: 2}},
	)

	descend(t, grid, 0, 0)
	require.Equal(t, image.Rect(0, 0, 150, 150), grid.CurrentBounds())

	_, moved := grid.MoveDirection(domain.DirectionRight, 1)

	assert.True(t, moved)
	assert.Equal(t, image.Rect(150, 0, 300, 150), grid.CurrentBounds())
	assert.Equal(t, 2, grid.CurrentDepth())
}

func TestRecursiveGrid_MoveFinalCell(t *testing.T) {
	// minSize 200 lets depth 0 divide (300px cells) but not depth 1 (100px), so
	// the depth 1 selection is a final cell that never becomes the bounds.
	grid := recursivegrid.NewRecursiveGridWithLayers(
		image.Rect(0, 0, 900, 900),
		200, 200, 10, domain.GridDimensions{Rows: 3, Cols: 3},
		nil,
	)

	_, complete := grid.SelectCell(0)
	require.False(t, complete)

	// Cell 4 is the middle of depth 1, (100,100)-(200,200).
	center, complete := grid.SelectCell(4)
	require.True(t, complete, "the grid should have bottomed out at depth 1")
	require.Equal(t, image.Point{X: 150, Y: 150}, center)
	require.True(t, grid.HasFinalCell())
	require.Equal(t, image.Rect(100, 100, 200, 200), grid.EffectiveBounds())

	// Step by the final cell. The bounds are much larger.
	center, moved := grid.MoveDirection(domain.DirectionRight, 1)

	assert.True(t, moved)
	assert.Equal(t, image.Point{X: 250, Y: 150}, center)
	assert.Equal(t, image.Rect(200, 100, 300, 200), grid.EffectiveBounds())
	assert.Equal(t, 1, grid.CurrentDepth())
}

func TestRecursiveGrid_MoveCrossParent(t *testing.T) {
	grid := recursivegrid.NewRecursiveGridWithLayers(
		image.Rect(0, 0, 900, 900),
		200, 200, 10, domain.GridDimensions{Rows: 3, Cols: 3},
		nil,
	)

	_, complete := grid.SelectCell(0)
	require.False(t, complete)

	// Cell 5 is middle right of depth 1, (200,100)-(300,200), flush with its
	// parent's right edge.
	_, complete = grid.SelectCell(5)
	require.True(t, complete)

	center, moved := grid.MoveDirection(domain.DirectionRight, 1)

	assert.True(t, moved)
	assert.Equal(t, image.Rect(300, 0, 600, 300), grid.CurrentBounds(),
		"the parent should have moved with the final cell")
	assert.Equal(t, image.Rect(300, 100, 400, 200), grid.EffectiveBounds())
	assert.Equal(t, image.Point{X: 350, Y: 150}, center)
}

func TestRecursiveGrid_MoveUnreachableDepth(t *testing.T) {
	// 106px split three ways gives 36, 35 and 35. With a minimum of 12 only the
	// 36px parent divides again (36/3 == 12), so no depth 2 selection exists under
	// the 35px neighbors.
	grid := recursivegrid.NewRecursiveGridWithLayers(
		image.Rect(0, 0, 106, 100),
		12, 1, 10, domain.GridDimensions{Rows: 1, Cols: 3},
		nil,
	)

	descend(t, grid, 0, 2)
	require.Equal(t, image.Rect(24, 0, 36, 100), grid.CurrentBounds())

	beforeBounds := grid.CurrentBounds()
	beforeDepth := grid.CurrentDepth()

	_, moved := grid.MoveDirection(domain.DirectionRight, 1)

	assert.False(t, moved, "the move should be refused rather than land at a shallower depth")
	assert.Equal(t, beforeBounds, grid.CurrentBounds(), "state must be rolled back intact")
	assert.Equal(t, beforeDepth, grid.CurrentDepth())

	// History survived the rolled back walk.
	require.True(t, grid.Backtrack())
	assert.Equal(t, image.Rect(0, 0, 36, 100), grid.CurrentBounds())
}

func TestManager_MoveDirectionNotify(t *testing.T) {
	updates := 0
	manager := recursivegrid.NewManagerWithLayers(
		image.Rect(0, 0, 900, 900),
		"rtyfghvbn",
		1, 1, 10, domain.GridDimensions{Rows: 3, Cols: 3},
		nil, nil,
		recursivegrid.SelectionCallbacks{
			OnUpdate:   func(image.Point) { updates++ },
			OnComplete: func(image.Point) {},
		},
		zap.NewNop(),
	)

	// Drill to the top left 100x100 cell. Each selection fires an update.
	manager.HandleInput("r")
	manager.HandleInput("r")

	updatesAfterSetup := updates

	center, moved := manager.MoveDirection(domain.DirectionRight, 1)

	require.True(t, moved)
	assert.Equal(t, image.Point{X: 150, Y: 50}, center)
	assert.Equal(t, updatesAfterSetup+1, updates, "a move should refresh the overlay")

	// Nothing moves against the edge, so nothing redraws.
	_, moved = manager.MoveDirection(domain.DirectionUp, 1)

	assert.False(t, moved)
	assert.Equal(t, updatesAfterSetup+1, updates, "a refused move should not redraw")
}

func TestRecursiveGrid_BacktrackFinalCell(t *testing.T) {
	grid := recursivegrid.NewRecursiveGridWithLayers(
		image.Rect(0, 0, 900, 900),
		200, 200, 10, domain.GridDimensions{Rows: 3, Cols: 3},
		nil,
	)

	_, complete := grid.SelectCell(0)
	require.False(t, complete)

	_, complete = grid.SelectCell(4)
	require.True(t, complete)
	require.True(t, grid.HasFinalCell())

	require.True(t, grid.Backtrack())

	assert.False(t, grid.HasFinalCell(), "backtracking past a final cell should drop it")
	assert.Equal(t, image.Rect(0, 0, 900, 900), grid.EffectiveBounds())
}

func TestRecursiveGrid_ResetFinalCell(t *testing.T) {
	grid := recursivegrid.NewRecursiveGridWithLayers(
		image.Rect(0, 0, 900, 900),
		200, 200, 10, domain.GridDimensions{Rows: 3, Cols: 3},
		nil,
	)

	_, complete := grid.SelectCell(0)
	require.False(t, complete)

	_, complete = grid.SelectCell(4)
	require.True(t, complete)

	grid.Reset()

	assert.False(t, grid.HasFinalCell())
	assert.Equal(t, image.Rect(0, 0, 900, 900), grid.EffectiveBounds())
	assert.Equal(t, 0, grid.CurrentDepth())
}

func TestRecursiveGrid_MoveSinglePixel(t *testing.T) {
	// 9px split 3x3 twice gives 1px cells. An unclamped center falls outside a
	// 1px cell, and probing from there would skip a cell.
	grid := recursivegrid.NewRecursiveGridWithLayers(
		image.Rect(0, 0, 9, 9),
		1, 1, 10, domain.GridDimensions{Rows: 3, Cols: 3},
		nil,
	)

	descend(t, grid, 0, 0)
	require.Equal(t, image.Rect(0, 0, 1, 1), grid.CurrentBounds())

	want := []image.Rectangle{
		image.Rect(1, 0, 2, 1),
		image.Rect(2, 0, 3, 1),
		// Crosses into the next parent at x=3.
		image.Rect(3, 0, 4, 1),
		image.Rect(4, 0, 5, 1),
	}

	for step, wantBounds := range want {
		_, moved := grid.MoveDirection(domain.DirectionRight, 1)

		require.Truef(t, moved, "step %d should have moved", step)
		assert.Equalf(t, wantBounds, grid.CurrentBounds(),
			"step %d moved by exactly one cell with no vertical drift", step)
		assert.Equal(t, 2, grid.CurrentDepth())
	}
}

func TestRecursiveGrid_MoveScreenChange(t *testing.T) {
	// A monitor or resolution change remaps the grid. The final cell must survive
	// and still move one cell on the new geometry.
	grid := recursivegrid.NewRecursiveGridWithLayers(
		image.Rect(0, 0, 900, 900),
		200, 200, 10, domain.GridDimensions{Rows: 3, Cols: 3},
		nil,
	)

	_, complete := grid.SelectCell(0)
	require.False(t, complete)

	_, complete = grid.SelectCell(4)
	require.True(t, complete)
	require.Equal(t, image.Rect(100, 100, 200, 200), grid.EffectiveBounds())

	grid.RemapToNewBounds(image.Rect(0, 0, 1800, 1800))

	require.True(t, grid.HasFinalCell(), "a screen change should not drop the selection")
	assert.Equal(t, image.Rect(200, 200, 400, 400), grid.EffectiveBounds(),
		"the final cell should scale with the new bounds")

	_, moved := grid.MoveDirection(domain.DirectionRight, 1)

	assert.True(t, moved)
	assert.Equal(t, image.Rect(400, 200, 600, 400), grid.EffectiveBounds(),
		"movement should step by the remapped cell size")
}

func TestRecursiveGrid_CenterOnePixel(t *testing.T) {
	t.Run("after a directional move", func(t *testing.T) {
		grid := recursivegrid.NewRecursiveGridWithLayers(
			image.Rect(0, 0, 9, 9),
			1, 1, 10, domain.GridDimensions{Rows: 3, Cols: 3},
			nil,
		)

		descend(t, grid, 0, 0)
		require.Equal(t, image.Rect(0, 0, 1, 1), grid.CurrentBounds())

		_, moved := grid.MoveDirection(domain.DirectionRight, 3)
		require.True(t, moved)

		bounds := grid.EffectiveBounds()
		center := grid.SelectionCenter()

		assert.Truef(t, center.In(bounds),
			"selection center %v is outside the selected cell %v", center, bounds)
	})

	t.Run("after selecting a final cell", func(t *testing.T) {
		// Minimum size 2 stops subdivision while cells are still 1px.
		grid := recursivegrid.NewRecursiveGridWithLayers(
			image.Rect(0, 0, 9, 9),
			2, 2, 10, domain.GridDimensions{Rows: 3, Cols: 3},
			nil,
		)

		_, complete := grid.SelectCell(0)
		require.False(t, complete)

		center, complete := grid.SelectCell(4)
		require.True(t, complete)

		bounds := grid.CellBounds(4)
		require.Equal(t, image.Rect(1, 1, 2, 2), bounds)

		assert.Truef(t, center.In(bounds),
			"selected point %v is outside the final cell %v", center, bounds)
		assert.Equal(t, center, grid.SelectionCenter(),
			"SelectionCenter should agree with the point SelectCell returned")
	})

	t.Run("every cell of a one-pixel grid", func(t *testing.T) {
		newOnePixelGrid := func() *recursivegrid.RecursiveGrid {
			return recursivegrid.NewRecursiveGridWithLayers(
				image.Rect(0, 0, 3, 3),
				1, 1, 10, domain.GridDimensions{Rows: 3, Cols: 3},
				nil,
			)
		}

		for cell := range recursivegrid.Cell(9) {
			grid := newOnePixelGrid()
			bounds := grid.CellBounds(cell)
			center, _ := grid.SelectCell(cell)

			assert.Truef(t, center.In(bounds),
				"cell %d center %v is outside its bounds %v", cell, center, bounds)
		}
	})
}
