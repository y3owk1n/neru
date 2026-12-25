//go:build linux && cgo

package linux

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
)

// macOS and Windows stroke the panel only when border_width is above 0.
func TestSharedOverlay_DrawMonitorSelectBorderWidth(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		borderWidth int
		scale       float64
		want        float64
	}{
		{name: "zero draws no border", borderWidth: 0, scale: 1, want: 0},
		{name: "negative draws no border", borderWidth: -1, scale: 1, want: 0},
		{name: "width scales with the surface", borderWidth: 2, scale: 2, want: 4},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			surface := &recordingSurface{scale: testCase.scale}
			overlay := &sharedOverlay{srf: surface}
			overlay.drawMonitorSelect(
				[]manager.MonitorSelectTarget{{Bounds: image.Rect(0, 0, 400, 300), Label: "A"}},
				manager.MonitorSelectStyle{FontSize: 20, BorderWidth: testCase.borderWidth},
			)

			if len(surface.rects) != 1 {
				t.Fatalf("drew %d rects, want the panel only", len(surface.rects))
			}

			if got := surface.rects[0].lineWidth; got != testCase.want {
				t.Errorf("border width = %v, want %v", got, testCase.want)
			}
		})
	}
}
