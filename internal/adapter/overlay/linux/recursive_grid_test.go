//go:build linux && cgo

package linux

import (
	"image"
	"testing"

	recursivegridcomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/domain"
)

// A transparent highlight fills nothing, as on macOS and Windows.
func TestSharedOverlay_DrawFrameHighlight(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		highlight string
		wantFill  uint32
	}{
		{name: "transparent fills nothing", highlight: "#00000000", wantFill: 0},
		{name: "a color fills the cell", highlight: "#40FF0000", wantFill: 0x40FF0000},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			style := recursivegridcomponent.NewStyle(recursivegridcomponent.StyleOptions{
				FontSize:       20,
				HighlightColor: testCase.highlight,
			})
			cell := image.Rect(0, 0, 200, 200)

			surface := &recordingSurface{scale: 1}
			overlay := &sharedOverlay{srf: surface}
			overlay.drawFrame(
				[]image.Rectangle{cell},
				[]rune{'A'},
				nil,
				domain.GridDimensions{},
				style,
				style.FitDraw(1, []image.Rectangle{cell}, domain.GridDimensions{}),
				recursivegridcomponent.VirtualPointerState{},
			)

			if len(surface.rects) == 0 || surface.rects[0].bounds != cell {
				t.Fatalf("first rect drawn = %v, want the cell %v", surface.rects, cell)
			}

			if got := surface.rects[0].fill; got != testCase.wantFill {
				t.Errorf("cell fill = %#x, want %#x", got, testCase.wantFill)
			}
		})
	}
}
