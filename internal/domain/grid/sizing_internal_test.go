package grid

import (
	"math"
	"testing"

	"github.com/y3owk1n/neru/internal/domain"
)

func TestPlanGridDimensions_DefaultLimit(t *testing.T) {
	const characters = "abcdefghijklmnopqrstuvwxyz1234567890!@#$%^&*()-_=+"

	alpha := newGridAlphabet(characters, "", "")
	plan := planGridDimensions(1920, 1080, 1, alpha, DefaultMaxLabelLength)

	if plan.labelLength != LabelLength2 {
		t.Fatalf("label length = %d, want the automatic two-key fixture", plan.labelLength)
	}

	if plan.region.Rows != 1 || plan.region.Cols != len(alpha.colChars) {
		t.Errorf(
			"region = %dx%d, want the legacy %dx1 region",
			plan.region.Cols,
			plan.region.Rows,
			len(alpha.colChars),
		)
	}

	if plan.regionCount != len(alpha.chars) {
		t.Errorf("region count = %d, want %d", plan.regionCount, len(alpha.chars))
	}
}

func TestPlanTwoKeyGrid_NearSquare(t *testing.T) {
	tests := []struct {
		name                   string
		width, height          int
		targetCols, targetRows int
	}{
		{name: "widescreen", width: 1920, height: 1080, targetCols: 64, targetRows: 36},
		{name: "four by three", width: 1280, height: 960, targetCols: 42, targetRows: 32},
		{name: "ultrawide", width: 5120, height: 1440, targetCols: 102, targetRows: 28},
		{name: "portrait", width: 1080, height: 1920, targetCols: 36, targetRows: 64},
	}

	const keys = 25

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			plan := planTwoKeyGrid(
				testCase.width,
				testCase.height,
				testCase.targetCols,
				testCase.targetRows,
				keys,
				keys,
			)
			dimensions := plan.dimensions
			region := plan.region

			cellAspect := (float64(testCase.width) / float64(dimensions.Cols)) /
				(float64(testCase.height) / float64(dimensions.Rows))
			if diff := math.Abs(cellAspect - 1); diff > 0.1 {
				t.Errorf("cell aspect ratio = %.3f, want within 10%% of square", cellAspect)
			}

			if dimensions.Cols > testCase.targetCols || dimensions.Rows > testCase.targetRows {
				t.Errorf(
					"plan = %dx%d, outside target %dx%d",
					dimensions.Cols,
					dimensions.Rows,
					testCase.targetCols,
					testCase.targetRows,
				)
			}

			if localCells := region.CellCount(); localCells > keys {
				t.Errorf("local region uses %d keys, only %d available", localCells, keys)
			}

			if dimensions.Cols%region.Cols != 0 || dimensions.Rows%region.Rows != 0 {
				t.Fatalf(
					"plan %dx%d is not tiled by its %dx%d regions",
					dimensions.Cols,
					dimensions.Rows,
					region.Cols,
					region.Rows,
				)
			}

			regions := dimensions.Cols / region.Cols * (dimensions.Rows / region.Rows)
			if regions > keys {
				t.Errorf("plan uses %d prefix regions, only %d keys available", regions, keys)
			}
		})
	}
}

// Windows and X11 pass physical pixels, hence the scale factor.
func TestPlanGridDimensions_ScaledScreen(t *testing.T) {
	alpha := newGridAlphabet(DefaultCharacters, "", "")

	testCases := []struct {
		name          string
		width, height int
		scale         float64
		logicalW      int
		logicalH      int
	}{
		{name: "4K at 150%", width: 3840, height: 2160, scale: 1.5, logicalW: 2560, logicalH: 1440},
		{name: "4K at 200%", width: 3840, height: 2160, scale: 2, logicalW: 1920, logicalH: 1080},
		{
			name:     "1080p at 100%",
			width:    1920,
			height:   1080,
			scale:    1,
			logicalW: 1920,
			logicalH: 1080,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			scaled := planGridDimensions(
				testCase.width, testCase.height, testCase.scale, alpha, DefaultMaxLabelLength,
			)
			logical := planGridDimensions(
				testCase.logicalW, testCase.logicalH, 1, alpha, DefaultMaxLabelLength,
			)

			if scaled.dimensions != logical.dimensions {
				t.Errorf("scaled screen planned %dx%d cells, its logical twin %dx%d",
					scaled.dimensions.Cols, scaled.dimensions.Rows,
					logical.dimensions.Cols, logical.dimensions.Rows)
			}
		})
	}
}

// 13x11 and 16x13 tie on 500x418, and the first lowest score wins.
func TestPlanGridDimensions_ScoreTie(t *testing.T) {
	testCases := []struct {
		name          string
		width, height int
		scale         float64
		want          domain.GridDimensions
	}{
		{
			name:  "500x418",
			width: 500, height: 418, scale: 1,
			want: domain.GridDimensions{Cols: 16, Rows: 13},
		},
		{
			name:  "946x780 at 200%",
			width: 946, height: 780, scale: 2,
			want: domain.GridDimensions{Cols: 15, Rows: 12},
		},
	}

	alpha := newGridAlphabet(DefaultCharacters, "", "")

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			for run := range 200 {
				plan := planGridDimensions(
					testCase.width, testCase.height, testCase.scale, alpha, DefaultMaxLabelLength,
				)
				if plan.dimensions != testCase.want {
					t.Fatalf("run %d planned %dx%d, want %dx%d", run,
						plan.dimensions.Cols, plan.dimensions.Rows,
						testCase.want.Cols, testCase.want.Rows)
				}
			}
		})
	}
}
