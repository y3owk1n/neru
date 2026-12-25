package element_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

func TestClipToFrame(t *testing.T) {
	t.Parallel()

	frame := image.Rect(100, 100, 500, 400)

	tests := []struct {
		name   string
		bounds image.Rectangle
		frame  image.Rectangle
		want   image.Rectangle
		wantOK bool
	}{
		{"inside", image.Rect(150, 150, 250, 200), frame, image.Rect(150, 150, 250, 200), true},
		{
			"past the right edge",
			image.Rect(450, 150, 600, 200),
			frame,
			image.Rect(450, 150, 500, 200),
			true,
		},
		{"outside", image.Rect(600, 150, 700, 200), frame, image.Rectangle{}, false},
		{"touching the edge", image.Rect(500, 150, 600, 200), frame, image.Rectangle{}, false},
		{
			"unknown frame",
			image.Rect(600, 150, 700, 200),
			image.Rectangle{},
			image.Rect(600, 150, 700, 200),
			true,
		},
		{
			"no area, unknown frame",
			image.Rect(600, 150, 600, 200),
			image.Rectangle{},
			image.Rect(600, 150, 600, 200),
			false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, ok := element.ClipToFrame(test.bounds, test.frame)
			if got != test.want || ok != test.wantOK {
				t.Errorf("ClipToFrame(%v, %v) = %v, %v, want %v, %v",
					test.bounds, test.frame, got, ok, test.want, test.wantOK)
			}
		})
	}
}
