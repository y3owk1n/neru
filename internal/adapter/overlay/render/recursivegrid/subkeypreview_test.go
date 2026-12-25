package recursivegrid

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain"
	domainrecursivegrid "github.com/y3owk1n/neru/v2/internal/domain/recursivegrid"
)

// The key case is a zero next layout. The mode leaves it zero at the deepest
// level, where keys select nothing.
func TestStyle_PreviewsNextDepth(t *testing.T) {
	enabled := NewStyle(StyleOptions{SubKeyPreview: true})
	disabled := NewStyle(StyleOptions{SubKeyPreview: false})

	tests := []struct {
		name  string
		style Style
		keys  []rune
		dims  domain.GridDimensions
		want  bool
	}{
		{
			name:  "enabled with keys and a shape",
			style: enabled,
			keys:  []rune("RTYFGHVBN"),
			dims:  domain.GridDimensions{Rows: 3, Cols: 3},
			want:  true,
		},
		{
			name:  "option off",
			style: disabled,
			keys:  []rune("RTYFGHVBN"),
			dims:  domain.GridDimensions{Rows: 3, Cols: 3},
			want:  false,
		},
		{
			name:  "the deepest level, where the next layout is zero",
			style: enabled,
			keys:  nil,
			dims:  domain.GridDimensions{},
			want:  false,
		},
		{
			name:  "keys without a shape",
			style: enabled,
			keys:  []rune("RTYFGHVBN"),
			dims:  domain.GridDimensions{},
			want:  false,
		},
		{
			name:  "a shape without keys",
			style: enabled,
			keys:  nil,
			dims:  domain.GridDimensions{Rows: 3, Cols: 3},
			want:  false,
		},
		{
			name:  "a shape with no columns",
			style: enabled,
			keys:  []rune("RT"),
			dims:  domain.GridDimensions{Rows: 2, Cols: 0},
			want:  false,
		},
		{
			name:  "a shape with no rows",
			style: enabled,
			keys:  []rune("RT"),
			dims:  domain.GridDimensions{Rows: 0, Cols: 2},
			want:  false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := testCase.style.PreviewsNextDepth(len(testCase.keys), testCase.dims)
			if got != testCase.want {
				t.Errorf(
					"PreviewsNextDepth(%d, %+v) = %v, want %v",
					len(testCase.keys), testCase.dims, got, testCase.want,
				)
			}
		})
	}
}

// The cases come from the old autohide rule. A cell can clear the threshold
// while its sub-cells don't (#1297).
func TestStyle_SubKeyPreviewFontSizeIn(t *testing.T) {
	tests := []struct {
		name       string
		enabled    bool
		cell       image.Rectangle
		nextDims   domain.GridDimensions
		fontSize   int
		multiplier float64
		want       bool
	}{
		{
			name:       "the option off hides whatever the size",
			enabled:    false,
			cell:       image.Rect(0, 0, 900, 900),
			nextDims:   domain.GridDimensions{Rows: 3, Cols: 3},
			fontSize:   10,
			multiplier: 2,
			want:       false,
		},
		{
			name:       "zero multiplier always shows",
			enabled:    true,
			cell:       image.Rect(0, 0, 4, 4),
			nextDims:   domain.GridDimensions{Rows: 3, Cols: 3},
			fontSize:   100,
			multiplier: 0,
			want:       true,
		},
		{
			name:       "negative multiplier always shows",
			enabled:    true,
			cell:       image.Rect(0, 0, 4, 4),
			nextDims:   domain.GridDimensions{Rows: 3, Cols: 3},
			fontSize:   100,
			multiplier: -2,
			want:       true,
		},
		{
			name:       "sub-cells clear the threshold on both axes",
			enabled:    true,
			cell:       image.Rect(0, 0, 90, 90),
			nextDims:   domain.GridDimensions{Rows: 3, Cols: 3},
			fontSize:   10,
			multiplier: 2, // threshold 20, sub-cells 30x30
			want:       true,
		},
		{
			name:       "sub-cells exactly on the threshold show",
			enabled:    true,
			cell:       image.Rect(0, 0, 60, 60),
			nextDims:   domain.GridDimensions{Rows: 3, Cols: 3},
			fontSize:   10,
			multiplier: 2, // threshold 20, sub-cells 20x20
			want:       true,
		},
		{
			name:       "a whole cell over the threshold whose sub-cells are under it",
			enabled:    true,
			cell:       image.Rect(0, 0, 40, 40),
			nextDims:   domain.GridDimensions{Rows: 3, Cols: 3},
			fontSize:   10,
			multiplier: 2, // threshold 20, sub-cells 13.33x13.33
			want:       false,
		},
		{
			name:       "narrow sub-cells hide even when tall enough",
			enabled:    true,
			cell:       image.Rect(0, 0, 57, 90),
			nextDims:   domain.GridDimensions{Rows: 3, Cols: 3},
			fontSize:   10,
			multiplier: 2, // threshold 20, sub-cells 19x30
			want:       false,
		},
		{
			name:       "short sub-cells hide even when wide enough",
			enabled:    true,
			cell:       image.Rect(0, 0, 90, 57),
			nextDims:   domain.GridDimensions{Rows: 3, Cols: 3},
			fontSize:   10,
			multiplier: 2, // threshold 20, sub-cells 30x19
			want:       false,
		},
		{
			name:       "rows and columns are not interchangeable",
			enabled:    true,
			cell:       image.Rect(0, 0, 60, 40),
			nextDims:   domain.GridDimensions{Rows: 2, Cols: 3},
			fontSize:   10,
			multiplier: 2, // threshold 20, sub-cells 20x20
			want:       true,
		},
		{
			name:       "an undivided axis is measured whole",
			enabled:    true,
			cell:       image.Rect(0, 0, 20, 60),
			nextDims:   domain.GridDimensions{Rows: 3, Cols: 1},
			fontSize:   10,
			multiplier: 2, // threshold 20, sub-cells 20x20
			want:       true,
		},
		{
			name:       "offset cell is measured by its size, not its position",
			enabled:    true,
			cell:       image.Rect(500, 700, 590, 790),
			nextDims:   domain.GridDimensions{Rows: 3, Cols: 3},
			fontSize:   10,
			multiplier: 2, // threshold 20, sub-cells 30x30
			want:       true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			style := NewStyle(StyleOptions{
				SubKeyPreview:                   testCase.enabled,
				SubKeyPreviewFontSize:           testCase.fontSize,
				MinFontSize:                     testCase.fontSize,
				SubKeyPreviewAutohideMultiplier: testCase.multiplier,
			})

			_, got := style.SubKeyPreviewFontSizeIn(1, testCase.nextDims, testCase.cell)
			if got != testCase.want {
				t.Errorf(
					"SubKeyPreviewFontSizeIn(%v, %+v) show = %v, want %v",
					testCase.cell, testCase.nextDims, got, testCase.want,
				)
			}
		})
	}
}

func TestStyle_SubKeyPreviewCellsPlacement(t *testing.T) {
	style := NewStyle(StyleOptions{SubKeyPreview: true})
	cell := image.Rect(100, 200, 190, 260)
	nextDims := domain.GridDimensions{Rows: 2, Cols: 3}
	nextKeys := []rune("RTYFGH")

	want := domainrecursivegrid.ComputeGridCells(cell, nextDims)

	preview := style.SubKeyPreviewCells(cell, nextKeys, nextDims)
	if len(preview) != len(want) {
		t.Fatalf("SubKeyPreviewCells() returned %d sub-cells, want %d", len(preview), len(want))
	}

	for idx, subCell := range preview {
		if subCell.Bounds != want[idx] {
			t.Errorf(
				"sub-cell %d bounds = %v, want %v",
				idx, subCell.Bounds, want[idx],
			)
		}

		if subCell.Label != string(nextKeys[idx]) {
			t.Errorf("sub-cell %d label = %q, want %q", idx, subCell.Label, string(nextKeys[idx]))
		}
	}
}

// The cell's label goes in the center sub-cell.
func TestStyle_SubKeyPreviewCellsOddCenter(t *testing.T) {
	style := NewStyle(StyleOptions{SubKeyPreview: true})
	cell := image.Rect(0, 0, 90, 90)
	nextDims := domain.GridDimensions{Rows: 3, Cols: 3}
	nextKeys := []rune("RTYFGHVBN")

	preview := style.SubKeyPreviewCells(cell, nextKeys, nextDims)
	if len(preview) != len(nextKeys)-1 {
		t.Fatalf(
			"SubKeyPreviewCells() returned %d sub-cells, want %d",
			len(preview),
			len(nextKeys)-1,
		)
	}

	center := domainrecursivegrid.ComputeGridCells(cell, nextDims)[4]

	for _, subCell := range preview {
		if subCell.Bounds == center {
			t.Errorf("the center sub-cell %v was labeled %q, want it left blank",
				center, subCell.Label)
		}

		if subCell.Label == "G" {
			t.Errorf("the center key %q was drawn, want it left out", subCell.Label)
		}
	}
}

func TestStyle_SubKeyPreviewCellsEven(t *testing.T) {
	style := NewStyle(StyleOptions{SubKeyPreview: true})

	tests := []struct {
		name string
		dims domain.GridDimensions
		keys string
	}{
		{name: "even by even", dims: domain.GridDimensions{Rows: 2, Cols: 2}, keys: "RTFG"},
		{name: "odd by even", dims: domain.GridDimensions{Rows: 3, Cols: 2}, keys: "RTFGVB"},
		{name: "even by odd", dims: domain.GridDimensions{Rows: 2, Cols: 3}, keys: "RTYFGH"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			preview := style.SubKeyPreviewCells(
				image.Rect(0, 0, 120, 120), []rune(testCase.keys), testCase.dims,
			)
			if len(preview) != len(testCase.keys) {
				t.Fatalf(
					"SubKeyPreviewCells() returned %d sub-cells, want %d",
					len(preview), len(testCase.keys),
				)
			}
		})
	}
}

func TestStyle_SubKeyPreviewCellsLabelChar(t *testing.T) {
	style := NewStyle(StyleOptions{SubKeyPreview: true, SubKeyPreviewLabelChar: "."})

	preview := style.SubKeyPreviewCells(
		image.Rect(0, 0, 90, 90),
		[]rune("RTYFGHVBN"),
		domain.GridDimensions{Rows: 3, Cols: 3},
	)

	for idx, subCell := range preview {
		if subCell.Label != "." {
			t.Errorf("sub-cell %d label = %q, want %q", idx, subCell.Label, ".")
		}
	}
}

// A backend that skips the PreviewsNextDepth gate must draw nothing and not
// divide by zero.
func TestStyle_SubKeyPreviewCellsNoNextDepth(t *testing.T) {
	tests := []struct {
		name  string
		style Style
		keys  []rune
		dims  domain.GridDimensions
	}{
		{
			name:  "the option off",
			style: NewStyle(StyleOptions{SubKeyPreview: false}),
			keys:  []rune("RTYFGHVBN"),
			dims:  domain.GridDimensions{Rows: 3, Cols: 3},
		},
		{
			name:  "the deepest level, where the next layout is zero",
			style: NewStyle(StyleOptions{SubKeyPreview: true}),
			keys:  nil,
			dims:  domain.GridDimensions{},
		},
		{
			name:  "a shape with no columns",
			style: NewStyle(StyleOptions{SubKeyPreview: true}),
			keys:  []rune("RT"),
			dims:  domain.GridDimensions{Rows: 2, Cols: 0},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			preview := testCase.style.SubKeyPreviewCells(
				image.Rect(0, 0, 90, 90), testCase.keys, testCase.dims,
			)
			if len(preview) != 0 {
				t.Errorf("SubKeyPreviewCells() returned %d sub-cells, want none", len(preview))
			}
		})
	}
}

func TestStyle_SubKeyPreviewCellsFewerKeys(t *testing.T) {
	style := NewStyle(StyleOptions{SubKeyPreview: true})

	preview := style.SubKeyPreviewCells(
		image.Rect(0, 0, 120, 120),
		[]rune("RT"),
		domain.GridDimensions{Rows: 2, Cols: 2},
	)

	if len(preview) != 2 {
		t.Fatalf("SubKeyPreviewCells() returned %d sub-cells, want 2", len(preview))
	}
}
