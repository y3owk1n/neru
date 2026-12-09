package badge_test

import (
	"testing"

	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
)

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
		{name: "square rounds by its size", shape: "square", size: 50, want: 9},
		{name: "small square keeps a 2 px corner", shape: "square", size: 5, want: 2},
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
