package recursivegrid_test

import (
	"testing"

	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/recursivegrid"
)

// The manager and the macOS draw share this since their copies drifted (#1345).
func TestUsableDimensions(t *testing.T) {
	testCases := []struct {
		name     string
		dims     domain.GridDimensions
		want     domain.GridDimensions
		wantUsed bool
	}{
		{
			name:     "square grid is usable as given",
			dims:     domain.GridDimensions{Rows: 3, Cols: 3},
			want:     domain.GridDimensions{Rows: 3, Cols: 3},
			wantUsed: true,
		},
		{
			name:     "non-square grid is usable as given",
			dims:     domain.GridDimensions{Rows: 2, Cols: 5},
			want:     domain.GridDimensions{Rows: 2, Cols: 5},
			wantUsed: true,
		},
		{
			// Two cells is the smallest shape that narrows, in either orientation.
			name:     "a single row of two cells is usable",
			dims:     domain.GridDimensions{Rows: 1, Cols: 2},
			want:     domain.GridDimensions{Rows: 1, Cols: 2},
			wantUsed: true,
		},
		{
			name:     "a single column of two cells is usable",
			dims:     domain.GridDimensions{Rows: 2, Cols: 1},
			want:     domain.GridDimensions{Rows: 2, Cols: 1},
			wantUsed: true,
		},
		{
			// 1x1 can't subdivide. Selecting its cell narrows nothing, so the grid never
			// bottoms out.
			name:     "1x1 is degenerate and falls back",
			dims:     domain.GridDimensions{Rows: 1, Cols: 1},
			want:     domain.GridDimensions{Rows: 3, Cols: 3},
			wantUsed: false,
		},
		{
			name:     "zero columns falls back",
			dims:     domain.GridDimensions{Rows: 3, Cols: 0},
			want:     domain.GridDimensions{Rows: 3, Cols: 3},
			wantUsed: false,
		},
		{
			name:     "zero rows falls back",
			dims:     domain.GridDimensions{Rows: 0, Cols: 3},
			want:     domain.GridDimensions{Rows: 3, Cols: 3},
			wantUsed: false,
		},
		{
			name:     "the zero value falls back",
			dims:     domain.GridDimensions{},
			want:     domain.GridDimensions{Rows: 3, Cols: 3},
			wantUsed: false,
		},
		{
			name:     "negative columns falls back",
			dims:     domain.GridDimensions{Rows: 3, Cols: -2},
			want:     domain.GridDimensions{Rows: 3, Cols: 3},
			wantUsed: false,
		},
		{
			name:     "negative rows falls back",
			dims:     domain.GridDimensions{Rows: -2, Cols: 3},
			want:     domain.GridDimensions{Rows: 3, Cols: 3},
			wantUsed: false,
		},
		{
			// Two negatives give a positive cell count, so the count alone can't reject
			// them.
			name:     "both dimensions negative falls back",
			dims:     domain.GridDimensions{Rows: -3, Cols: -3},
			want:     domain.GridDimensions{Rows: 3, Cols: 3},
			wantUsed: false,
		},
		{
			// The whole pair is replaced. Otherwise 7 columns and no rows becomes 7x3,
			// which matches no key mapping.
			name:     "one bad dimension replaces both",
			dims:     domain.GridDimensions{Rows: 0, Cols: 7},
			want:     domain.GridDimensions{Rows: 3, Cols: 3},
			wantUsed: false,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got, asGiven := recursivegrid.UsableDimensions(testCase.dims)
			if got != testCase.want {
				t.Errorf("UsableDimensions(%+v) = %+v, want %+v",
					testCase.dims, got, testCase.want)
			}

			if asGiven != testCase.wantUsed {
				t.Errorf("UsableDimensions(%+v) reported as-given %t, want %t",
					testCase.dims, asGiven, testCase.wantUsed)
			}
		})
	}
}
