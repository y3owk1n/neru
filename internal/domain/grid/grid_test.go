package grid_test

import (
	"image"
	"math"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/logger"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/grid"
)

const testCharacters = "ABC"

func TestGrid_CellByCoordinate(t *testing.T) {
	logger := logger.Get()
	grid := grid.NewGrid("ABC", image.Rect(0, 0, 300, 300), logger)

	cells := grid.AllCells()
	if len(cells) == 0 {
		t.Fatal("Expected cells to be generated")
	}

	validCoordinate := cells[0].Coordinate()

	tests := []struct {
		name  string
		coord string
		want  bool // exists
	}{
		{"valid " + validCoordinate, validCoordinate, true},
		{"invalid ZZZ", "ZZZ", false},
		{"lowercase coordinate", strings.ToLower(validCoordinate), true},
		{"empty coordinate", "", false},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cell := grid.CellByCoordinate(testCase.coord)
			if (cell != nil) != testCase.want {
				t.Errorf(
					"CellByCoordinate(%q) exists = %v, want %v",
					testCase.coord,
					cell != nil,
					testCase.want,
				)
			}
		})
	}
}

func TestGrid_InvalidBounds(t *testing.T) {
	logger := logger.Get()

	gridInstance := grid.NewGrid("ABC", image.Rect(0, 0, 0, 100), logger)
	if len(gridInstance.Cells()) != 0 {
		t.Error("Expected empty cells for zero width")
	}

	gridInstance = grid.NewGrid("ABC", image.Rect(0, 0, 100, 0), logger)
	if len(gridInstance.Cells()) != 0 {
		t.Error("Expected empty cells for zero height")
	}

	// Zero width and zero height away from the origin.
	gridInstance = grid.NewGrid("ABC", image.Rect(100, 100, 100, 100), logger)
	if len(gridInstance.Cells()) != 0 {
		t.Errorf(
			"Expected empty cells for zero dimensions, got %d cells",
			len(gridInstance.Cells()),
		)
	}
}

func TestGrid_EmptyCharacters(t *testing.T) {
	logger := logger.Get()
	bounds := image.Rect(0, 0, 300, 300)
	fallback := strings.ToUpper(grid.DefaultCharacters)

	// Empty characters fall back to the default alphabet.
	gridInstance := grid.NewGrid("", bounds, logger)
	if gridInstance.Characters() != fallback {
		t.Errorf(
			"Empty characters should default to alphabet, got %q",
			gridInstance.Characters(),
		)
	}

	// So does a single character.
	gridInstance = grid.NewGrid("A", bounds, logger)
	if gridInstance.Characters() != fallback {
		t.Errorf(
			"Single character should default to alphabet, got %q",
			gridInstance.Characters(),
		)
	}
}

func TestGrid_RepeatedCharactersLabelOnce(t *testing.T) {
	log := logger.Get()
	bounds := image.Rect(0, 0, 1000, 800)

	repeated := grid.NewGrid("aab", bounds, log)
	distinct := grid.NewGrid("ab", bounds, log)

	if repeated.Characters() != distinct.Characters() {
		t.Errorf(
			"Characters() = %q, want %q — the repeat is not a character",
			repeated.Characters(), distinct.Characters(),
		)
	}

	if len(repeated.Cells()) != len(distinct.Cells()) {
		t.Errorf(
			"a grid built from %q has %d cells, one built from %q has %d",
			"aab", len(repeated.Cells()), "ab", len(distinct.Cells()),
		)
	}
}

func TestGrid_RepeatsTooFewChars(t *testing.T) {
	gridInstance := grid.NewGrid("aA", image.Rect(0, 0, 300, 300), logger.Get())

	if want := strings.ToUpper(grid.DefaultCharacters); gridInstance.Characters() != want {
		t.Errorf("Characters() = %q, want the fallback %q", gridInstance.Characters(), want)
	}
}

func TestGrid_CustomLabelsWithSymbols(t *testing.T) {
	logger := logger.Get()
	bounds := image.Rect(0, 0, 500, 500)

	characters := "AOEUIDHTNSPYFGKXBM"
	rowLabels := "',.PYFGCRL/AOEUIDHTNS-;QJKXBMWVZ="
	colLabels := "AOEUIDHTNS"

	gridInstance := grid.NewGridWithLabels(characters, rowLabels, colLabels, bounds, logger)

	validChars := gridInstance.ValidCharacters()

	expectedSymbols := "',./-;=QJKXBMWVZPYFGCRL"
	for _, r := range expectedSymbols {
		if !strings.ContainsRune(validChars, r) {
			t.Errorf("ValidCharacters() missing symbol %c, got %q", r, validChars)
		}
	}

	cells := gridInstance.Cells()

	coordMap := make(map[string]bool)
	for _, cell := range cells {
		coord := cell.Coordinate()
		if coordMap[coord] {
			t.Errorf("Duplicate coordinate: %s", coord)
		}

		coordMap[coord] = true

		for _, r := range coord {
			if !strings.ContainsRune(validChars, r) {
				t.Errorf("Coordinate %s contains invalid character %c", coord, r)
			}
		}
	}

	// The column labels above are all in characters, so also check disjoint ones
	// are typeable.
	disjoint := grid.NewGridWithLabels(testCharacters, "123", "XYZ", bounds, logger)
	for _, r := range "123XYZ" {
		if !strings.ContainsRune(disjoint.ValidCharacters(), r) {
			t.Errorf("ValidCharacters() missing label %c, got %q", r, disjoint.ValidCharacters())
		}
	}
}

// Issue #1536. The grids differ only in the label limit, which catches a
// stale cache key.
func TestGrid_MaxLabelLength(t *testing.T) {
	bounds := image.Rect(0, 0, 1920, 1080)
	log := logger.Get()

	automatic := grid.NewGrid(grid.DefaultCharacters, bounds, log)
	if got := len(automatic.Cells()[0].Coordinate()); got <= grid.LabelLength2 {
		t.Fatalf("automatic label length = %d, want more than 2 for this fixture", got)
	}

	limited := grid.NewGridWithOptions(grid.Options{
		Characters:     grid.DefaultCharacters,
		MaxLabelLength: grid.LabelLength2,
	}, bounds, log)

	for _, cell := range limited.Cells() {
		if got := len(cell.Coordinate()); got != grid.LabelLength2 {
			t.Fatalf("coordinate %q has length %d, want 2", cell.Coordinate(), got)
		}

		aspect := float64(cell.Bounds().Dx()) / float64(cell.Bounds().Dy())
		if aspect < 0.9 || aspect > 1.1 {
			t.Fatalf("cell %q aspect ratio = %.2f, want near-square", cell.Coordinate(), aspect)
		}
	}

	if covered := assertCellsAbut(t, limited.Cells()); covered != bounds.Dx()*bounds.Dy() {
		t.Fatalf(
			"two-key cells cover %d pixels, want the full %d",
			covered,
			bounds.Dx()*bounds.Dy(),
		)
	}

	bottomRight := image.Point{X: bounds.Max.X - 1, Y: bounds.Max.Y - 1}
	if cell := limited.CellForPoint(bottomRight); cell == nil {
		t.Fatalf("two-key grid does not cover bottom-right point %v", bottomRight)
	}

	assertGridPrefixesFormRectangles(t, limited.Cells())

	var selected *grid.Cell

	manager := grid.NewManager(
		limited,
		domain.GridDimensions{Rows: 3, Cols: 3},
		"asdfghjkl",
		nil,
		func(cell *grid.Cell) { selected = cell },
		log,
	)

	for _, key := range limited.Cells()[0].Coordinate() {
		if _, complete := manager.HandleInput(string(key)); complete {
			t.Fatal("coarse selection completed before local refinement")
		}
	}

	if selected == nil {
		t.Fatal("two-key coordinate did not open the local refinement subgrid")
	}

	if _, complete := manager.HandleInput("a"); !complete {
		t.Fatal("subgrid key did not complete the refined selection")
	}
}

// assertGridPrefixesFormRectangles checks the cells sharing a first key form
// one solid region.
func assertGridPrefixesFormRectangles(t *testing.T, cells []*grid.Cell) {
	t.Helper()

	type region struct {
		bounds image.Rectangle
		area   int
	}

	regions := make(map[byte]region)
	for _, cell := range cells {
		prefix := cell.Coordinate()[0]

		current, exists := regions[prefix]
		if !exists {
			current.bounds = cell.Bounds()
		} else {
			current.bounds = current.bounds.Union(cell.Bounds())
		}

		current.area += cell.Bounds().Dx() * cell.Bounds().Dy()
		regions[prefix] = current
	}

	for prefix, region := range regions {
		if want := region.bounds.Dx() * region.bounds.Dy(); region.area != want {
			t.Errorf(
				"prefix %q covers %d pixels inside a %d-pixel bounding box; want one rectangle",
				prefix,
				region.area,
				want,
			)
		}
	}
}

func TestNewGridWithOptions_BadDisplayScale(t *testing.T) {
	bounds := image.Rect(0, 0, 1920, 1080)
	want := grid.NewGridWithOptions(grid.Options{Characters: testCharacters}, bounds, nil).Cells()

	for _, scale := range []float64{math.Inf(1), math.NaN()} {
		got := grid.NewGridWithOptions(
			grid.Options{Characters: testCharacters, DisplayScale: scale},
			bounds,
			nil,
		).Cells()

		if len(got) != len(want) {
			t.Errorf("scale %v: got %d cells, want %d like scale 1", scale, len(got), len(want))
		}
	}
}
