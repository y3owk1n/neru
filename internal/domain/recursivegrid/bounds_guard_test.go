package recursivegrid_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/recursivegrid"
)

// outOfRangeCells returns indices always invalid for a depth with cellCount
// cells.
func outOfRangeCells(cellCount int) []recursivegrid.Cell {
	return []recursivegrid.Cell{
		recursivegrid.Cell(-1),
		recursivegrid.Cell(-100),
		recursivegrid.Cell(cellCount),
		recursivegrid.Cell(cellCount + 1),
		recursivegrid.Cell(cellCount * 10),
	}
}

func newGuardGrid() *recursivegrid.RecursiveGrid {
	return recursivegrid.NewRecursiveGridWithLayers(
		image.Rect(0, 0, 800, 600), 10, 10, 5, recursivegrid.DefaultDimensions(), nil,
	)
}

func TestRecursiveGrid_CellBoundsRange(t *testing.T) {
	grid := newGuardGrid()
	cellCount := len(grid.Divide())

	want := grid.CurrentBounds()

	for _, cell := range outOfRangeCells(cellCount) {
		if got := grid.CellBounds(cell); got != want {
			t.Errorf("CellBounds(%d) = %v, want the current bounds %v", cell, got, want)
		}
	}

	for idx, bounds := range grid.Divide() {
		if got := grid.CellBounds(recursivegrid.Cell(idx)); got != bounds {
			t.Errorf("CellBounds(%d) = %v, want %v", idx, got, bounds)
		}
	}
}

func TestRecursiveGrid_SelectCellRange(t *testing.T) {
	for _, cell := range outOfRangeCells(len(newGuardGrid().Divide())) {
		grid := newGuardGrid()
		wantPoint := grid.CurrentCenter()
		wantBounds := grid.CurrentBounds()
		wantDepth := grid.CurrentDepth()

		got, complete := grid.SelectCell(cell)

		if got != wantPoint {
			t.Errorf("SelectCell(%d) point = %v, want the current center %v", cell, got, wantPoint)
		}

		if !complete {
			t.Errorf("SelectCell(%d) complete = false, want true", cell)
		}

		// An invalid selection doesn't descend. Bounds and depth stay put, or a later
		// backtrack unwinds to the wrong ancestor.
		if grid.CurrentBounds() != wantBounds {
			t.Errorf("SelectCell(%d) changed bounds to %v, want %v unchanged",
				cell, grid.CurrentBounds(), wantBounds)
		}

		if grid.CurrentDepth() != wantDepth {
			t.Errorf("SelectCell(%d) changed depth to %d, want %d unchanged",
				cell, grid.CurrentDepth(), wantDepth)
		}
	}
}

func TestRecursiveGrid_SelectCell(t *testing.T) {
	cellCount := len(newGuardGrid().Divide())

	for _, idx := range []int{0, cellCount / 2, cellCount - 1} {
		grid := newGuardGrid()
		cells := grid.Divide()
		wantBounds := cells[idx]

		got, _ := grid.SelectCell(recursivegrid.Cell(idx))

		if grid.CurrentBounds() != wantBounds {
			t.Errorf("SelectCell(%d) narrowed to %v, want the cell's bounds %v",
				idx, grid.CurrentBounds(), wantBounds)
		}

		if grid.CurrentDepth() != 1 {
			t.Errorf("SelectCell(%d) left depth at %d, want 1", idx, grid.CurrentDepth())
		}

		if !got.In(wantBounds) {
			t.Errorf("SelectCell(%d) point %v is outside the selected cell %v",
				idx, got, wantBounds)
		}
	}
}

// On macOS a display left of or above the primary has a negative origin.
func TestRecursiveGrid_RemapNegative(t *testing.T) {
	tests := []struct {
		name     string
		from, to image.Rectangle
		want     image.Rectangle
	}{
		{
			// The region (1067,0)-(1280,120) moves 1920 left.
			"primary to a display left of it",
			image.Rect(0, 0, 1920, 1080),
			image.Rect(-1920, 0, 0, 1080),
			image.Rect(-853, 0, -640, 120),
		},
		{
			"primary to a display above it",
			image.Rect(0, 0, 1920, 1080),
			image.Rect(0, -1080, 1920, 0),
			image.Rect(1067, -1080, 1280, -960),
		},
		{
			"negative origin back to primary",
			image.Rect(-1920, -1080, 0, 0),
			image.Rect(0, 0, 1920, 1080),
			image.Rect(1067, 0, 1280, 120),
		},
		{
			// The region (-444,-733)-(-333,-651) sits 557 into a 1001 wide display.
			// 557*1367/1001 = 760.6, rounded to 761.
			"odd sizes across the origin",
			image.Rect(-1001, -733, 0, 0),
			image.Rect(0, 0, 1367, 769),
			image.Rect(761, 0, 912, 86),
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			grid := recursivegrid.NewRecursiveGridWithLayers(
				testCase.from, 10, 10, 5, recursivegrid.DefaultDimensions(), nil,
			)

			// Descend twice so the remapped region is smaller than the screen.
			grid.SelectCell(recursivegrid.TopRight)
			grid.SelectCell(recursivegrid.BottomLeft)

			depthBefore := grid.CurrentDepth()

			grid.RemapToNewBounds(testCase.to)

			if got := grid.CurrentBounds(); got != testCase.want {
				t.Errorf("after remap CurrentBounds() = %v, want %v", got, testCase.want)
			}

			// Remapping must not change depth.
			if got := grid.CurrentDepth(); got != depthBefore {
				t.Errorf("after remap CurrentDepth() = %d, want %d unchanged", got, depthBefore)
			}

			// The center stays inside its region.
			if center := grid.CurrentCenter(); !center.In(grid.CurrentBounds()) {
				t.Errorf("after remap CurrentCenter() = %v, outside CurrentBounds() %v",
					center, grid.CurrentBounds())
			}
		})
	}
}
