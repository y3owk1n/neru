package badge_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
	"github.com/y3owk1n/neru/internal/ports"
)

const shapeSquare = "square"

// The click indicator rounds as on macOS (overlay_darwin.m).
func TestMouseActionRadius(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		shape string
		size  float64
		want  float64
	}{
		{name: "circle is half the size", shape: "circle", size: 40, want: 20},
		{name: "square rounds by its size", shape: shapeSquare, size: 50, want: 9},
		{name: "small square keeps a 2 point corner", shape: shapeSquare, size: 5, want: 2},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := badge.MouseActionRadius(testCase.shape, testCase.size); got != testCase.want {
				t.Errorf("MouseActionRadius(%q, %v) = %v, want %v",
					testCase.shape, testCase.size, got, testCase.want)
			}
		})
	}
}

// The animated scale applies to the corners and border too, as the Core
// Animation transform does on macOS.
func TestMouseActionFrameAt(t *testing.T) {
	t.Parallel()

	style := ports.MouseActionIndicatorStyle{
		Size:            36,
		BorderWidth:     2,
		BackgroundColor: "#FF112233",
		BorderColor:     "#80445566",
		Shape:           "circle",
		StartScale:      0.5,
		EndScale:        1.5,
		StartOpacity:    0.5,
		EndOpacity:      1,
		Easing:          "linear",
	}
	center := image.Pt(100, 100)

	tests := []struct {
		name         string
		shape        string
		size         int
		startScale   float64
		displayScale float64
		raw          float64
		want         badge.MouseActionFrame
	}{
		{
			name: "start", displayScale: 1, raw: 0,
			want: badge.MouseActionFrame{
				Bounds: image.Rect(91, 91, 109, 109), Radius: 9, Border: 1,
				Fill: 0x80112233, Stroke: 0x40445566,
			},
		},
		{
			name: "end at 2x", displayScale: 2, raw: 1,
			want: badge.MouseActionFrame{
				Bounds: image.Rect(46, 46, 154, 154), Radius: 54, Border: 6,
				Fill: 0xFF112233, Stroke: 0x80445566,
			},
		},
		{
			name: "small square scales its corner floor", shape: shapeSquare, size: 8,
			displayScale: 1, raw: 0,
			want: badge.MouseActionFrame{
				Bounds: image.Rect(98, 98, 102, 102), Radius: 1, Border: 1,
				Fill: 0x80112233, Stroke: 0x40445566,
			},
		},
		{
			name: "zero scale collapses", startScale: -1, displayScale: 1, raw: 0,
			want: badge.MouseActionFrame{
				Bounds: image.Rect(100, 100, 100, 100),
				Fill:   0x80112233, Stroke: 0x40445566,
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			caseStyle := style
			if testCase.shape != "" {
				caseStyle.Shape = testCase.shape
			}

			if testCase.size != 0 {
				caseStyle.Size = testCase.size
			}

			if testCase.startScale != 0 {
				caseStyle.StartScale = testCase.startScale
			}

			got := badge.MouseActionFrameAt(caseStyle, center, testCase.displayScale, testCase.raw)
			if got != testCase.want {
				t.Errorf("MouseActionFrameAt = %+v, want %+v", got, testCase.want)
			}
		})
	}
}

func TestFade(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		color   uint32
		opacity float64
		want    uint32
	}{
		{"full opacity keeps color", 0xFF804020, 1, 0xFF804020},
		{"zero opacity clears alpha only", 0xFF804020, 0, 0x00804020},
		{"half opacity rounds alpha up", 0xFF804020, 0.5, 0x80804020},
		{"clamped negative", 0xAB112233, -0.2, 0x00112233},
		{"clamped above one", 0xAB112233, 1.5, 0xAB112233},
		{"rounds alpha", 0xFFAABBCC, 0.25, 0x40AABBCC},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := badge.Fade(testCase.color, testCase.opacity); got != testCase.want {
				t.Errorf("Fade(0x%08X, %v) = 0x%08X, want 0x%08X",
					testCase.color, testCase.opacity, got, testCase.want)
			}
		})
	}
}
