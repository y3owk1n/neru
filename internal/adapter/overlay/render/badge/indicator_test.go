package badge_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
)

// macOS centers an indicator on the cursor plus its offset and keeps it on
// the cursor's screen (positionOverlayToFitHint).
func TestIndicatorRect(t *testing.T) {
	t.Parallel()

	screen := image.Rect(0, 0, 200, 100)

	tests := map[string]struct {
		anchor image.Point
		screen image.Rectangle
		want   image.Rectangle
	}{
		"centered on the anchor": {
			anchor: image.Pt(100, 50),
			screen: screen,
			want:   image.Rect(80, 40, 120, 60),
		},
		"pulled in from the right": {
			anchor: image.Pt(195, 50),
			screen: screen,
			want:   image.Rect(160, 40, 200, 60),
		},
		"pulled in from the top left": {
			anchor: image.Pt(2, 3),
			screen: screen,
			want:   image.Rect(0, 0, 40, 20),
		},
		"a screen too narrow to clamp": {
			anchor: image.Pt(5, 50),
			screen: image.Rect(0, 0, 30, 100),
			want:   image.Rect(-15, 40, 25, 60),
		},
		"no screen known": {anchor: image.Pt(2, 3), want: image.Rect(-18, -7, 22, 13)},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := badge.IndicatorRect(test.anchor, 40, 20, test.screen); got != test.want {
				t.Errorf("IndicatorRect() = %v, want %v", got, test.want)
			}
		})
	}
}
