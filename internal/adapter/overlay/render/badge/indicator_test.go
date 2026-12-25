package badge_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
)

// macOS centers an indicator on the cursor plus its offset and keeps its window,
// the box plus the border and 2 points each side, on the cursor's screen
// (positionOverlayToFitHint).
func TestIndicatorRect(t *testing.T) {
	t.Parallel()

	screen := image.Rect(0, 0, 200, 100)

	tests := map[string]struct {
		anchor      image.Point
		borderWidth float64
		scale       float64
		screen      image.Rectangle
		want        image.Rectangle
	}{
		"centered on the anchor": {
			anchor: image.Pt(100, 50),
			scale:  1,
			screen: screen,
			want:   image.Rect(80, 40, 120, 60),
		},
		"pulled in from the right, 2 points from the edge": {
			anchor: image.Pt(195, 50),
			scale:  1,
			screen: screen,
			want:   image.Rect(158, 40, 198, 60),
		},
		"pulled in from the top left, past the border": {
			anchor:      image.Pt(2, 3),
			borderWidth: 1,
			scale:       1,
			screen:      screen,
			want:        image.Rect(3, 3, 43, 23),
		},
		"margin in points on HiDPI": {
			anchor:      image.Pt(195, 50),
			borderWidth: 1,
			scale:       2,
			screen:      screen,
			want:        image.Rect(154, 40, 194, 60),
		},
		"a screen too narrow to clamp": {
			anchor: image.Pt(5, 50),
			scale:  1,
			screen: image.Rect(0, 0, 42, 100),
			want:   image.Rect(-15, 40, 25, 60),
		},
		"no screen known": {anchor: image.Pt(2, 3), scale: 1, want: image.Rect(-18, -7, 22, 13)},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := badge.IndicatorRect(
				test.anchor,
				40,
				20,
				test.borderWidth,
				test.scale,
				test.screen,
			)
			if got != test.want {
				t.Errorf("IndicatorRect() = %v, want %v", got, test.want)
			}
		})
	}
}
