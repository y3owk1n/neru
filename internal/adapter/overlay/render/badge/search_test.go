package badge_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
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

// macOS lays the search box out in searchInputBoxRect: the text left at the
// padding, the configured width a minimum so a long query stays inside.
func TestSearchBounds(t *testing.T) {
	t.Parallel()

	// "/ ab  1" is 7 runes, so at font size 14 the shared estimates give
	// ceil(7*14*0.7) = 69 px of text on a ceil(14*1.2) = 17 px line.
	const label = "/ ab  1"

	tests := map[string]struct {
		minWidth           int
		paddingX, paddingY int
		scale              float64
		wantBox, wantText  image.Rectangle
	}{
		"the configured width is a floor": {
			minWidth: 300, paddingX: 4, paddingY: 2, scale: 1,
			wantBox:  image.Rect(10, 20, 310, 41),
			wantText: image.Rect(10, 20, 87, 41),
		},
		"a label wider than the box widens it": {
			paddingX: 4, paddingY: 2, scale: 1,
			wantBox:  image.Rect(10, 20, 87, 41),
			wantText: image.Rect(10, 20, 87, 41),
		},
		"auto padding is macOS's max(8, 0.9 size) by max(5, 0.5 size)": {
			paddingX: -1, paddingY: -1, scale: 1,
			wantBox:  image.Rect(10, 20, 105, 51),
			wantText: image.Rect(10, 20, 105, 51),
		},
		"configured padding is points": {
			paddingX: 4, paddingY: 2, scale: 2,
			wantBox:  image.Rect(10, 20, 95, 45),
			wantText: image.Rect(10, 20, 95, 45),
		},
	}

	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			box, text := badge.SearchBounds(
				image.Pt(10, 20), testCase.minWidth, label,
				badge.TextFont{Size: 14}, testCase.paddingX, testCase.paddingY, testCase.scale,
			)
			if box != testCase.wantBox || text != testCase.wantText {
				t.Errorf(
					"SearchBounds() = %v, %v, want %v, %v",
					box,
					text,
					testCase.wantBox,
					testCase.wantText,
				)
			}
		})
	}
}
