package badge_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
)

// Matches the macOS overlay (`drawSearchInputInRect`, overlay_darwin.m).
func TestSearchLabel(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		query       string
		resultCount int
		want        string
	}{
		"empty query prompts": {
			query:       "",
			resultCount: 0,
			want:        "/ Search hints",
		},
		"query carries its match count": {
			query:       "sav",
			resultCount: 3,
			want:        "/ sav  3",
		},
		"a query matching nothing still says so": {
			query:       "zzz",
			resultCount: 0,
			want:        "/ zzz  0",
		},
		"the count is not the prompt": {
			query:       "",
			resultCount: 12,
			want:        "/ Search hints",
		},
		"a multi-byte query is carried whole": {
			query:       "naïve",
			resultCount: 1,
			want:        "/ naïve  1",
		},
	}

	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := badge.SearchLabel(testCase.query, testCase.resultCount)
			if got != testCase.want {
				t.Errorf("SearchLabel(%q, %d) = %q, want %q",
					testCase.query, testCase.resultCount, got, testCase.want)
			}
		})
	}
}

// The configured width is a minimum, so a long query stays inside the border.
func TestSearchBounds(t *testing.T) {
	t.Parallel()

	// "/ ab  1" is 7 runes, so at font size 14 the shared estimates give
	// ceil(7*14*0.7) = 69 px of text on a ceil(14*1.4) = 20 px line.
	const label = "/ ab  1"

	tests := map[string]struct {
		position image.Point
		minWidth int
		fontSize float64
		paddingX int
		paddingY int
		want     image.Rectangle
	}{
		"the configured width is a floor": {
			position: image.Pt(10, 20),
			minWidth: 300,
			fontSize: 14,
			paddingX: 4,
			paddingY: 2,
			want:     image.Rect(10, 20, 310, 44),
		},
		"a label wider than the box widens it": {
			position: image.Pt(10, 20),
			minWidth: 0,
			fontSize: 14,
			paddingX: 4,
			paddingY: 2,
			want:     image.Rect(10, 20, 87, 44),
		},
		"auto padding is resolved against the font": {
			position: image.Pt(0, 0),
			minWidth: 0,
			fontSize: 14,
			paddingX: -1,
			paddingY: -1,
			// AutoPadding gives max(int(14*0.6), 6) = 8 horizontally and
			// max(int(14*0.35), 4) = 4 vertically.
			want: image.Rect(0, 0, 85, 28),
		},
	}

	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := badge.SearchBounds(
				testCase.position, testCase.minWidth, label,
				badge.TextFont{Size: testCase.fontSize}, testCase.paddingX, testCase.paddingY,
			)
			if got != testCase.want {
				t.Errorf("SearchBounds() = %v, want %v", got, testCase.want)
			}
		})
	}
}
