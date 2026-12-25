//go:build windows

package windows

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
)

// This backend has only the arrow outset for its slanted edges. Placement
// offsets and geometry are shared with Linux and tested in render/badge.
//
// No manager-level draw test here. DrawHintsWithStyle's placement branch sits
// behind ensureWinOverlayLocked, which creates a real layered window.

func TestOutsetHintArrow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		offset badge.HintOffset
		// toward is the sign of the arrow's direction, spelled out so the
		// test doesn't reuse the production inference.
		toward int
	}{
		{
			name:   "badge above its target, arrow points down",
			offset: badge.HintAbove,
			toward: 1,
		},
		{
			name:   "badge below its target, arrow points up",
			offset: badge.HintBelow,
			toward: -1,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, arrow, hasArrow := badge.PlaceHint(
				image.Pt(200, 150), 40, 20, 4, testCase.offset, 1,
			)
			if !hasArrow {
				t.Fatal("expected an arrow to outset")
			}

			outset := outsetHintArrow(arrow, 1)

			if outset.BaseLeft.X >= arrow.BaseLeft.X ||
				outset.BaseRight.X <= arrow.BaseRight.X {
				t.Errorf("base did not widen: %+v from %+v", outset, arrow)
			}

			// The tip moves further from the badge and the base moves back
			// into it, both along the direction the arrow points.
			if (outset.Tip.Y-arrow.Tip.Y)*testCase.toward <= 0 {
				t.Errorf("tip %v did not move away from the badge (was %v)", outset.Tip, arrow.Tip)
			}

			if (outset.BaseLeft.Y-arrow.BaseLeft.Y)*testCase.toward >= 0 {
				t.Errorf(
					"base %v did not move back into the badge (was %v)",
					outset.BaseLeft,
					arrow.BaseLeft,
				)
			}
		})
	}
}
