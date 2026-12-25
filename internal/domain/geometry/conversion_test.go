package geometry_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/geometry"
)

const testNegativeOffsetScreen = "negative offset screen"

func TestNormalizeToLocalCoordinates(t *testing.T) {
	tests := []struct {
		name         string
		screenBounds image.Rectangle
		expected     image.Rectangle
	}{
		{
			name:         "standard screen",
			screenBounds: image.Rect(0, 0, 1920, 1080),
			expected:     image.Rect(0, 0, 1920, 1080),
		},
		{
			name:         "offset screen",
			screenBounds: image.Rect(1920, 0, 3840, 1080),
			expected:     image.Rect(0, 0, 1920, 1080),
		},
		{
			name:         "small screen",
			screenBounds: image.Rect(100, 50, 300, 200),
			expected:     image.Rect(0, 0, 200, 150),
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result := geometry.NormalizeToLocalCoordinates(testCase.screenBounds)
			if result != testCase.expected {
				t.Errorf("NormalizeToLocalCoordinates(%v) = %v, expected %v",
					testCase.screenBounds, result, testCase.expected)
			}
		})
	}
}

func TestConvertToAbsoluteCoordinates(t *testing.T) {
	tests := []struct {
		name         string
		localPoint   image.Point
		screenBounds image.Rectangle
		expected     image.Point
	}{
		{
			name:         "origin screen",
			localPoint:   image.Point{X: 100, Y: 200},
			screenBounds: image.Rect(0, 0, 1920, 1080),
			expected:     image.Point{X: 100, Y: 200},
		},
		{
			name:         "multi-monitor extended screen",
			localPoint:   image.Point{X: 100, Y: 200},
			screenBounds: image.Rect(1920, 0, 3840, 1080), // Second monitor
			expected:     image.Point{X: 2020, Y: 200},
		},
		{
			name:         testNegativeOffsetScreen,
			localPoint:   image.Point{X: 50, Y: 75},
			screenBounds: image.Rect(-1920, -1080, 0, 0),
			expected:     image.Point{X: -1870, Y: -1005},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result := geometry.ConvertToAbsoluteCoordinates(
				testCase.localPoint,
				testCase.screenBounds,
			)
			if result != testCase.expected {
				t.Errorf("ConvertToAbsoluteCoordinates(%v, %v) = %v, expected %v",
					testCase.localPoint, testCase.screenBounds, result, testCase.expected)
			}
		})
	}
}

func TestClampToRect(t *testing.T) {
	rect := image.Rect(10, 20, 110, 220)

	tests := []struct {
		name  string
		point image.Point
		rect  image.Rectangle
		want  image.Point
	}{
		{name: "inside", point: image.Pt(50, 60), rect: rect, want: image.Pt(50, 60)},
		{name: "before min", point: image.Pt(-5, 0), rect: rect, want: image.Pt(10, 20)},
		{
			name:  "at max is outside",
			point: image.Pt(110, 220),
			rect:  rect,
			want:  image.Pt(109, 219),
		},
		{name: "past max", point: image.Pt(500, 900), rect: rect, want: image.Pt(109, 219)},
		{
			name:  "empty rect",
			point: image.Pt(500, -5),
			rect:  image.Rect(10, 20, 10, 20),
			want:  image.Pt(10, 20),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := geometry.ClampToRect(test.point, test.rect)
			if got != test.want {
				t.Errorf("ClampToRect(%v, %v) = %v, want %v", test.point, test.rect, got, test.want)
			}
		})
	}
}

func TestConvertToLocalCoordinates(t *testing.T) {
	tests := []struct {
		name         string
		screenPoint  image.Point
		screenBounds image.Rectangle
		expected     image.Point
	}{
		{
			name:         "origin screen",
			screenPoint:  image.Point{X: 100, Y: 200},
			screenBounds: image.Rect(0, 0, 1920, 1080),
			expected:     image.Point{X: 100, Y: 200},
		},
		{
			name:         "multi-monitor extended screen",
			screenPoint:  image.Point{X: 2020, Y: 200},
			screenBounds: image.Rect(1920, 0, 3840, 1080), // Second monitor
			expected:     image.Point{X: 100, Y: 200},
		},
		{
			name:         testNegativeOffsetScreen,
			screenPoint:  image.Point{X: -1870, Y: -1005},
			screenBounds: image.Rect(-1920, -1080, 0, 0),
			expected:     image.Point{X: 50, Y: 75},
		},
		{
			name:         "center of second monitor",
			screenPoint:  image.Point{X: 2880, Y: 540},
			screenBounds: image.Rect(1920, 0, 3840, 1080),
			expected:     image.Point{X: 960, Y: 540},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result := geometry.ConvertToLocalCoordinates(
				testCase.screenPoint,
				testCase.screenBounds,
			)
			if result != testCase.expected {
				t.Errorf("ConvertToLocalCoordinates(%v, %v) = %v, expected %v",
					testCase.screenPoint, testCase.screenBounds, result, testCase.expected)
			}
		})
	}
}
