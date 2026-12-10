//go:build darwin

package darwin

import (
	"image"
	"testing"
)

func TestClipFrame(t *testing.T) {
	t.Parallel()

	window := image.Rect(0, 0, 600, 400)
	scrollArea := image.Rect(500, 0, 600, 400)

	tests := []struct {
		name   string
		bounds image.Rectangle
		frame  image.Rectangle
		want   image.Rectangle
	}{
		{"inside", window, image.Rect(150, 150, 250, 200), image.Rect(150, 150, 250, 200)},
		{
			"past the right edge",
			window,
			image.Rect(400, 150, 700, 200),
			image.Rect(400, 150, 600, 200),
		},
		{"past the top edge", window, image.Rect(150, -50, 250, 50), image.Rect(150, 0, 250, 50)},
		{
			"inside a scroll area",
			scrollArea,
			image.Rect(300, 150, 800, 200),
			image.Rect(500, 150, 600, 200),
		},
		{"no area", window, image.Rect(450, 150, 450, 200), image.Rect(450, 150, 450, 200)},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			info := NewElementInfo("AXButton", "", "", testCase.frame)
			clipFrame(&info, testCase.bounds)

			if got := rectFromInfo(&info); got != testCase.want {
				t.Errorf("frame = %v, want %v", got, testCase.want)
			}
		})
	}
}
