package grid_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/logger"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/grid"
)

func TestSubgridCells(t *testing.T) {
	testCases := []struct {
		name   string
		bounds image.Rectangle
		dims   domain.GridDimensions
		want   []image.Rectangle
	}{
		{
			name:   "a cell that divides evenly divides into equal thirds",
			bounds: image.Rect(0, 0, 300, 150),
			dims:   domain.SubgridDimensions(),
			want: []image.Rectangle{
				image.Rect(0, 0, 100, 50),
				image.Rect(100, 0, 200, 50),
				image.Rect(200, 0, 300, 50),
				image.Rect(0, 50, 100, 100),
				image.Rect(100, 50, 200, 100),
				image.Rect(200, 50, 300, 100),
				image.Rect(0, 100, 100, 150),
				image.Rect(100, 100, 200, 150),
				image.Rect(200, 100, 300, 150),
			},
		},
		{
			// 10 wide over 3 columns rounds each break. 10/3 = 3.33 gives 3 and 20/3 =
			// 6.67 gives 7. The extra pixel goes to the middle column.
			name:   "a cell that does not divide evenly rounds each break",
			bounds: image.Rect(0, 0, 10, 8),
			dims:   domain.SubgridDimensions(),
			want: []image.Rectangle{
				image.Rect(0, 0, 3, 3),
				image.Rect(3, 0, 7, 3),
				image.Rect(7, 0, 10, 3),
				image.Rect(0, 3, 3, 5),
				image.Rect(3, 3, 7, 5),
				image.Rect(7, 3, 10, 5),
				image.Rect(0, 5, 3, 8),
				image.Rect(3, 5, 7, 8),
				image.Rect(7, 5, 10, 8),
			},
		},
		{
			// The same 10x8 cell, moved to where a grid cell sits.
			name:   "a cell away from the origin divides where it is",
			bounds: image.Rect(100, 50, 110, 58),
			dims:   domain.SubgridDimensions(),
			want: []image.Rectangle{
				image.Rect(100, 50, 103, 53),
				image.Rect(103, 50, 107, 53),
				image.Rect(107, 50, 110, 53),
				image.Rect(100, 53, 103, 55),
				image.Rect(103, 53, 107, 55),
				image.Rect(107, 53, 110, 55),
				image.Rect(100, 55, 103, 58),
				image.Rect(103, 55, 107, 58),
				image.Rect(107, 55, 110, 58),
			},
		},
		{
			// Not the shipped subgrid. The manager keeps its own counts and passes
			// them in.
			name:   "a subgrid that is not square divides by its own counts",
			bounds: image.Rect(0, 0, 9, 5),
			dims:   domain.GridDimensions{Rows: 2, Cols: 4},
			want: []image.Rectangle{
				image.Rect(0, 0, 2, 3),
				image.Rect(2, 0, 5, 3),
				image.Rect(5, 0, 7, 3),
				image.Rect(7, 0, 9, 3),
				image.Rect(0, 3, 2, 5),
				image.Rect(2, 3, 5, 5),
				image.Rect(5, 3, 7, 5),
				image.Rect(7, 3, 9, 5),
			},
		},
		{
			name:   "a cell narrower than its columns still gives one cell per key",
			bounds: image.Rect(0, 0, 2, 2),
			dims:   domain.SubgridDimensions(),
			want: []image.Rectangle{
				image.Rect(0, 0, 1, 1),
				image.Rect(1, 0, 1, 1),
				image.Rect(1, 0, 2, 1),
				image.Rect(0, 1, 1, 1),
				image.Rect(1, 1, 1, 1),
				image.Rect(1, 1, 2, 1),
				image.Rect(0, 1, 1, 2),
				image.Rect(1, 1, 1, 2),
				image.Rect(1, 1, 2, 2),
			},
		},
		{
			name:   "a subgrid with no rows has no cells",
			bounds: image.Rect(0, 0, 300, 150),
			dims:   domain.GridDimensions{Rows: 0, Cols: domain.SubgridCols},
			want:   nil,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got := grid.SubgridCells(testCase.bounds, testCase.dims)
			if len(got) != len(testCase.want) {
				t.Fatalf("SubgridCells(%v, %+v) returned %d cells, want %d",
					testCase.bounds, testCase.dims, len(got), len(testCase.want))
			}

			for index, want := range testCase.want {
				if got[index] != want {
					t.Errorf("cell %d = %v, want %v", index, got[index], want)
				}
			}
		})
	}
}

func TestSubgridCells_CoversCell(t *testing.T) {
	const origin = 37

	for size := 1; size <= 64; size++ {
		bounds := image.Rect(origin, origin, origin+size, origin+size)
		cells := grid.SubgridCells(bounds, domain.SubgridDimensions())

		if len(cells) != domain.SubgridRows*domain.SubgridCols {
			t.Fatalf("a %dx%d cell divided into %d cells, want %d",
				size, size, len(cells), domain.SubgridRows*domain.SubgridCols)
		}

		if first := cells[0]; first.Min != bounds.Min {
			t.Errorf("a %dx%d cell starts its subgrid at %v, want %v",
				size, size, first.Min, bounds.Min)
		}

		if last := cells[len(cells)-1]; last.Max != bounds.Max {
			t.Errorf("a %dx%d cell ends its subgrid at %v, want %v",
				size, size, last.Max, bounds.Max)
		}

		for index := 1; index < len(cells); index++ {
			previous, current := cells[index-1], cells[index]

			if index%domain.SubgridCols != 0 && previous.Max.X != current.Min.X {
				t.Errorf("a %dx%d cell leaves a seam between columns at %d and %d",
					size, size, previous.Max.X, current.Min.X)
			}

			if index%domain.SubgridCols == 0 && previous.Max.Y != current.Min.Y {
				t.Errorf("a %dx%d cell leaves a seam between rows at %d and %d",
					size, size, previous.Max.Y, current.Min.Y)
			}
		}
	}
}

// Only the non-square case catches swapped row and column counts.
func TestManager_SubgridInsideCell(t *testing.T) {
	const shippedKeys = "asdfghjkl"

	testCases := []struct {
		name       string
		dims       domain.GridDimensions
		configured string
	}{
		{name: "shipped", dims: domain.SubgridDimensions(), configured: shippedKeys},
		{
			name:       "four columns over two rows",
			dims:       domain.GridDimensions{Rows: 2, Cols: 4},
			configured: "asdfghjk",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			drawn := grid.SubgridKeys(testCase.configured, testCase.dims.CellCount())
			if len(drawn) != testCase.dims.CellCount() {
				t.Fatalf("SubgridKeys(%q) drew %d keys, want %d",
					testCase.configured, len(drawn), testCase.dims.CellCount())
			}

			for index, key := range drawn {
				manager, opened := newSubgridManager(t, testCase.dims, testCase.configured)

				cells := grid.SubgridCells(opened, testCase.dims)

				point, selected := manager.HandleInput(string(key))
				if !selected {
					t.Fatalf("subgrid refused %q, which it is drawn with", string(key))
				}

				if !point.In(cells[index]) {
					t.Errorf("key %q draws %v but moves the cursor to %v",
						string(key), cells[index], point)
				}
			}
		})
	}
}

// newSubgridManager returns a manager in an open subgrid of shape dims, plus
// the rectangle the subgrid divides.
func newSubgridManager(
	t *testing.T,
	dims domain.GridDimensions,
	subKeys string,
) (*grid.Manager, image.Rectangle) {
	t.Helper()

	log := logger.Get()
	testGrid := grid.NewGrid("abcdefghijklmnopqrstuvwxyz", image.Rect(0, 0, 1000, 800), log)

	var opened image.Rectangle

	manager := grid.NewManager(
		testGrid,
		dims,
		subKeys,
		func(bool) {},
		func(cell *grid.Cell) { opened = cell.Bounds() },
		log,
	)

	cell := testGrid.CellForPoint(image.Point{X: 500, Y: 400})
	if cell == nil {
		t.Fatal("the test grid has no cell at its center")
	}

	for _, char := range cell.Coordinate() {
		manager.HandleInput(string(char))
	}

	if opened.Empty() {
		t.Fatal("the manager did not open a subgrid on any cell")
	}

	return manager, opened
}
