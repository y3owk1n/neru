package grid

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain"
)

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
