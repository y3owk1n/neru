package grid_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/internal/adapter/logger"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/grid"
)

func TestSubgridKeys(t *testing.T) {
	testCases := []struct {
		name string
		keys string
		want string
	}{
		{
			name: "keys are the case they are drawn in",
			keys: "asdfghjkl",
			want: "ASDFGHJKL",
		},
		{
			name: "surrounding whitespace is not a key",
			keys: "  asdf  ",
			want: "ASDF",
		},
		{
			name: "keys past the last cell are dropped",
			keys: "abcdefghijklmnop",
			want: "ABCDEFGHI",
		},
		{
			name: "fewer keys than cells label the cells there are keys for",
			keys: "abc",
			want: "ABC",
		},
		{
			name: "no keys is a subgrid with nothing on it",
			keys: "",
			want: "",
		},
		{
			name: "a key listed twice is one key",
			keys: "aabcdefgh",
			want: "ABCDEFGH",
		},
		{
			name: "a repeat is dropped whichever case it is written in",
			keys: "aAbB",
			want: "AB",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := string(
				grid.SubgridKeys(testCase.keys, grid.MaxKeyIndex),
			); got != testCase.want {
				t.Errorf("SubgridKeys(%q) = %q, want %q", testCase.keys, got, testCase.want)
			}
		})
	}
}

func TestManager_SubgridKeysOnly(t *testing.T) {
	// More keys than cells, to exercise the cap.
	const configured = "asdfghjklzxc"

	drawn := grid.SubgridKeys(configured, grid.MaxKeyIndex)
	if len(drawn) != domain.SubgridRows*domain.SubgridCols {
		t.Fatalf("SubgridKeys(%q) drew %d keys, want %d", configured, len(drawn),
			domain.SubgridRows*domain.SubgridCols)
	}

	for _, key := range drawn {
		manager, _ := newSubgridKeyManager(t, configured)

		if _, selected := manager.HandleInput(string(key)); !selected {
			t.Errorf("subgrid refused %q, which it is drawn with", string(key))
		}
	}

	for _, key := range "ZXC" {
		manager, _ := newSubgridKeyManager(t, configured)

		if _, selected := manager.HandleInput(string(key)); selected {
			t.Errorf("subgrid selected on %q, which no cell is drawn with", string(key))
		}
	}
}

func TestManager_SubgridKeyPoints(t *testing.T) {
	// Nine keys with one repeated, so the set fills the subgrid only if the repeat
	// counts.
	const configured = "aabcdefgh"

	drawn := grid.SubgridKeys(configured, grid.MaxKeyIndex)

	points := make(map[image.Point]rune, len(drawn))

	for _, key := range drawn {
		manager, _ := newSubgridKeyManager(t, configured)

		point, selected := manager.HandleInput(string(key))
		if !selected {
			t.Errorf("subgrid refused %q, which it is drawn with", string(key))

			continue
		}

		if previous, shared := points[point]; shared {
			t.Errorf("keys %q and %q both select %v", string(previous), string(key), point)
		}

		points[point] = key
	}
}

// newSubgridKeyManager returns a manager in an open subgrid, so its next key is
// a subgrid selection, plus the bounds of the cell the subgrid opened on.
func newSubgridKeyManager(t *testing.T, subKeys string) (*grid.Manager, image.Rectangle) {
	t.Helper()

	return newSubgridManager(t, domain.SubgridDimensions(), subKeys)
}

// newSubgridManager is newSubgridKeyManager for any subgrid shape. It returns
// the manager and the rectangle the subgrid divides.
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
