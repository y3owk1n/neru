package grid_test

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain/grid"
)

// gridSizes returns common displays, the extreme aspect ratios that cell sizing
// special-cases, and sizes that leave remainders to distribute.
func gridSizes() []image.Rectangle {
	return []image.Rectangle{
		image.Rect(0, 0, 1920, 1080),
		image.Rect(0, 0, 1366, 768),
		image.Rect(0, 0, 3840, 2160),
		image.Rect(0, 0, 1080, 1920),    // portrait
		image.Rect(0, 0, 5120, 1440),    // ultrawide
		image.Rect(0, 0, 1000, 3000),    // extremely tall
		image.Rect(0, 0, 1001, 733),     // prime-ish, forces remainders
		image.Rect(100, 200, 1300, 950), // non-zero origin (secondary display)
	}
}

// gridAlphabets returns the usual alphabet sizes plus "aab", whose repeated
// character must count once.
func gridAlphabets() []string {
	return []string{"ab", "aab", "abcd", "asdfghjkl", "abcdefghijklmnopqrstuvwxyz"}
}

func newTestGrid(bounds image.Rectangle, characters string) *grid.Grid {
	return grid.NewGrid(characters, bounds, zap.NewNop())
}

func gridCaseName(bounds image.Rectangle, characters string) string {
	return fmt.Sprintf("%dx%d@%d,%d/chars=%d",
		bounds.Dx(), bounds.Dy(), bounds.Min.X, bounds.Min.Y, len(characters))
}

func TestGrid_CellsStayWithinBounds(t *testing.T) {
	for _, bounds := range gridSizes() {
		for _, characters := range gridAlphabets() {
			t.Run(gridCaseName(bounds, characters), func(t *testing.T) {
				testGrid := newTestGrid(bounds, characters)

				cells := testGrid.Cells()
				if len(cells) == 0 {
					t.Fatal("grid produced no cells")
				}

				for _, cell := range cells {
					cellBounds := cell.Bounds()

					if !cellBounds.In(bounds) {
						t.Errorf("cell %q has bounds %v, outside the grid bounds %v",
							cell.Coordinate(), cellBounds, bounds)
					}

					if cellBounds.Empty() {
						t.Errorf("cell %q has empty bounds %v", cell.Coordinate(), cellBounds)
					}

					// Clicks go to the center, so it must lie inside its cell.
					if center := cell.Center(); !center.In(cellBounds) {
						t.Errorf("cell %q center %v lies outside its own bounds %v",
							cell.Coordinate(), center, cellBounds)
					}
				}
			})
		}
	}
}

func TestGrid_CellsTileTheBoundsExactly(t *testing.T) {
	for _, bounds := range gridSizes() {
		for _, characters := range gridAlphabets() {
			t.Run(gridCaseName(bounds, characters), func(t *testing.T) {
				testGrid := newTestGrid(bounds, characters)
				if got := testGrid.Bounds(); got != bounds {
					t.Fatalf("Bounds() = %v, want %v", got, bounds)
				}

				cells := testGrid.Cells()
				coveredArea := assertCellsAbut(t, cells)

				// Non-overlapping cells that abut and cover the full area are an exact tiling.
				if wantArea := bounds.Dx() * bounds.Dy(); coveredArea != wantArea {
					t.Errorf(
						"cells cover %d square pixels, want %d (the grid must tile its bounds exactly)",
						coveredArea,
						wantArea,
					)
				}

				// The grid must start at the bounds origin.
				minX, minY := cells[0].Bounds().Min.X, cells[0].Bounds().Min.Y
				for _, cell := range cells {
					minX = min(minX, cell.Bounds().Min.X)
					minY = min(minY, cell.Bounds().Min.Y)
				}

				if minX != bounds.Min.X || minY != bounds.Min.Y {
					t.Errorf("grid starts at (%d,%d), want the bounds origin (%d,%d)",
						minX, minY, bounds.Min.X, bounds.Min.Y)
				}
			})
		}
	}
}

// assertCellsAbut checks that cells sharing a row abut horizontally and cells
// sharing a column abut vertically, and returns the total area they cover.
func assertCellsAbut(t *testing.T, cells []*grid.Cell) int {
	t.Helper()

	if len(cells) == 0 {
		t.Fatal("grid produced no cells")
	}

	rows := make(map[int][]image.Rectangle)
	columns := make(map[int][]image.Rectangle)

	coveredArea := 0

	for _, cell := range cells {
		cellBounds := cell.Bounds()
		rows[cellBounds.Min.Y] = append(rows[cellBounds.Min.Y], cellBounds)
		columns[cellBounds.Min.X] = append(columns[cellBounds.Min.X], cellBounds)
		coveredArea += cellBounds.Dx() * cellBounds.Dy()
	}

	assertStripsAbut(t, rows, true)
	assertStripsAbut(t, columns, false)

	return coveredArea
}

// assertStripsAbut checks that the rectangles in each strip, sorted along the
// varying axis, touch edge-to-edge with no gap and no overlap.
func assertStripsAbut(t *testing.T, strips map[int][]image.Rectangle, horizontal bool) {
	t.Helper()

	for key, strip := range strips {
		sorted := make([]image.Rectangle, len(strip))
		copy(sorted, strip)

		// Insertion sort, strips are short.
		for i := 1; i < len(sorted); i++ {
			for j := i; j > 0 && startOf(sorted[j], horizontal) < startOf(sorted[j-1], horizontal); j-- {
				sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
			}
		}

		for idx := 1; idx < len(sorted); idx++ {
			prevEnd := endOf(sorted[idx-1], horizontal)
			currStart := startOf(sorted[idx], horizontal)

			if prevEnd != currStart {
				axis := "row"
				if !horizontal {
					axis = "column"
				}

				t.Errorf(
					"%s at %d: cell %v ends at %d but the next starts at %d (gap or overlap of %d px)",
					axis,
					key,
					sorted[idx-1],
					prevEnd,
					currStart,
					currStart-prevEnd,
				)

				break
			}
		}
	}
}

func startOf(rect image.Rectangle, horizontal bool) int {
	if horizontal {
		return rect.Min.X
	}

	return rect.Min.Y
}

func endOf(rect image.Rectangle, horizontal bool) int {
	if horizontal {
		return rect.Max.X
	}

	return rect.Max.Y
}

func TestGrid_UniqueCoordinates(t *testing.T) {
	for _, bounds := range gridSizes() {
		for _, characters := range gridAlphabets() {
			t.Run(gridCaseName(bounds, characters), func(t *testing.T) {
				testGrid := newTestGrid(bounds, characters)

				cells := testGrid.Cells()
				seen := make(map[string]image.Rectangle, len(cells))

				valid := testGrid.ValidCharacters()

				for _, cell := range cells {
					coordinate := cell.Coordinate()

					if coordinate == "" {
						t.Errorf("cell at %v has an empty coordinate", cell.Bounds())

						continue
					}

					if previous, duplicate := seen[coordinate]; duplicate {
						t.Errorf("coordinate %q is used by both %v and %v",
							coordinate, previous, cell.Bounds())
					}

					seen[coordinate] = cell.Bounds()

					// Each character must be in ValidCharacters (what the input validator
					// accepts).
					for _, char := range coordinate {
						if !strings.ContainsRune(valid, char) {
							t.Errorf(
								"coordinate %q contains %q, which is not in ValidCharacters(%q)",
								coordinate, string(char), valid,
							)
						}
					}

					// The coordinate must resolve back to this exact cell.
					resolved := testGrid.CellByCoordinate(coordinate)
					if resolved == nil {
						t.Errorf("CellByCoordinate(%q) returned nil", coordinate)

						continue
					}

					if resolved != cell {
						t.Errorf("CellByCoordinate(%q) resolved to the cell at %v, want %v",
							coordinate, resolved.Bounds(), cell.Bounds())
					}
				}

				if len(testGrid.Index()) != len(cells) {
					t.Errorf("index holds %d entries for %d cells",
						len(testGrid.Index()), len(cells))
				}
			})
		}
	}
}

func TestGrid_CoordinateLengthIsUniform(t *testing.T) {
	for _, bounds := range gridSizes() {
		for _, characters := range gridAlphabets() {
			t.Run(gridCaseName(bounds, characters), func(t *testing.T) {
				testGrid := newTestGrid(bounds, characters)

				cells := testGrid.Cells()
				if len(cells) == 0 {
					t.Fatal("grid produced no cells")
				}

				want := len(cells[0].Coordinate())

				if want < grid.LabelLength2 || want > grid.LabelLength4 {
					t.Errorf("coordinate length %d is outside the supported range %d..%d",
						want, grid.LabelLength2, grid.LabelLength4)
				}

				for _, cell := range cells {
					if got := len(cell.Coordinate()); got != want {
						t.Errorf("cell %q has a %d-character coordinate, want %d for every cell",
							cell.Coordinate(), got, want)
					}
				}

				// The label must address every cell. numChars characters at length L name at
				// most numChars^L cells.
				capacity := 1
				for range want {
					capacity *= len(characters)
				}

				if len(cells) > capacity {
					t.Errorf(
						"grid has %d cells but a %d-character label over %d characters addresses only %d",
						len(cells),
						want,
						len(characters),
						capacity,
					)
				}
			})
		}
	}
}

func TestGrid_NilLoggerIsAccepted(t *testing.T) {
	testGrid := grid.NewGrid("abc", image.Rect(0, 0, 400, 300), nil)
	if testGrid == nil {
		t.Fatal("NewGrid with a nil logger returned nil")
	}

	if len(testGrid.Cells()) == 0 {
		t.Error("NewGrid with a nil logger produced no cells")
	}

	withLabels := grid.NewGridWithLabels("abc", "ab", "bc", image.Rect(0, 0, 400, 300), nil)
	if withLabels == nil {
		t.Fatal("NewGridWithLabels with a nil logger returned nil")
	}

	if len(withLabels.Cells()) == 0 {
		t.Error("NewGridWithLabels with a nil logger produced no cells")
	}
}

func TestGrid_HasCoordinatePrefix(t *testing.T) {
	testGrid := newTestGrid(image.Rect(0, 0, 1920, 1080), "asdfghjkl")

	cells := testGrid.Cells()
	if len(cells) == 0 {
		t.Fatal("grid produced no cells")
	}

	// Every real prefix must be reported.
	realPrefixes := make(map[string]bool)

	for _, cell := range cells {
		coordinate := cell.Coordinate()
		for idx := 1; idx <= len(coordinate); idx++ {
			realPrefixes[coordinate[:idx]] = true
		}
	}

	// A second identical grid comes from the cache, which rebuilds the prefix
	// index, so it must agree.
	cached := newTestGrid(image.Rect(0, 0, 1920, 1080), "asdfghjkl")

	for name, built := range map[string]*grid.Grid{"built": testGrid, "cached": cached} {
		for prefix := range realPrefixes {
			if !built.HasCoordinatePrefix(prefix) {
				t.Errorf("%s: HasCoordinatePrefix(%q) = false, but a coordinate starts with it",
					name, prefix)
			}
		}

		// Z isn't in the alphabet, so these prefixes must be rejected.
		for _, absent := range []string{"Z", "ZZ", "ZZZ"} {
			if built.HasCoordinatePrefix(absent) {
				t.Errorf("%s: HasCoordinatePrefix(%q) = true, but no coordinate starts with it",
					name, absent)
			}
		}
	}
}
