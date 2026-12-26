package hints

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	"github.com/y3owk1n/neru/v2/internal/config"
)

// TestStyleMode_Layout expects x_offset and y_offset to move the label and its
// arrow by that many points, and to leave the element's boundary alone.
func TestStyleMode_Layout(t *testing.T) {
	const scale = 2

	tests := []struct {
		name    string
		xOffset int
		yOffset int
		want    image.Point
	}{
		{"right and down", 3, 4, image.Pt(6, 8)},
		{"left and up", -3, -4, image.Pt(-6, -8)},
	}

	center := image.Pt(200, 100)
	hint := NewHint("AS", center, image.Pt(80, 20), "")

	layoutAt := func(xOffset, yOffset int) Layout {
		cfg := config.DefaultConfig().Hints
		cfg.BoundaryHighlight.Enabled = true
		cfg.UI.XOffset, cfg.UI.YOffset = xOffset, yOffset

		style := BuildStyle(cfg, &mockThemeProvider{})

		return style.Layout(hint, center, badge.HintBelow, scale)
	}

	base := layoutAt(0, 0)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := layoutAt(test.xOffset, test.yOffset)

			if want := base.Badge.Add(test.want); got.Badge != want {
				t.Errorf("badge at %v, want %v", got.Badge, want)
			}

			if want := base.Arrow.Tip.Add(test.want); !got.HasArrow || got.Arrow.Tip != want {
				t.Errorf("arrow tip at %v, want %v", got.Arrow.Tip, want)
			}

			if got.Boundary != base.Boundary {
				t.Errorf("boundary moved to %v from %v", got.Boundary, base.Boundary)
			}
		})
	}
}
