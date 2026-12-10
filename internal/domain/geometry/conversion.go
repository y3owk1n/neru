package geometry

import (
	"image"
)

// NormalizeToLocalCoordinates converts screen-absolute coordinates to window-local coordinates.
// The overlay window is positioned at the screen origin, but the view uses local coordinates.
func NormalizeToLocalCoordinates(screenBounds image.Rectangle) image.Rectangle {
	return image.Rect(0, 0, screenBounds.Dx(), screenBounds.Dy())
}

// ConvertToAbsoluteCoordinates converts window-local coordinates to screen-absolute coordinates.
func ConvertToAbsoluteCoordinates(
	localPoint image.Point,
	screenBounds image.Rectangle,
) image.Point {
	return image.Point{
		X: localPoint.X + screenBounds.Min.X,
		Y: localPoint.Y + screenBounds.Min.Y,
	}
}

// ConvertToLocalCoordinates converts screen-absolute coordinates to window-local coordinates.
func ConvertToLocalCoordinates(
	screenPoint image.Point,
	screenBounds image.Rectangle,
) image.Point {
	return image.Point{
		X: screenPoint.X - screenBounds.Min.X,
		Y: screenPoint.Y - screenBounds.Min.Y,
	}
}

// ClampToRect returns the point inside rect nearest to point. An axis with no
// width clamps to that axis's Min.
func ClampToRect(point image.Point, rect image.Rectangle) image.Point {
	return image.Point{
		X: min(max(point.X, rect.Min.X), max(rect.Max.X-1, rect.Min.X)),
		Y: min(max(point.Y, rect.Min.Y), max(rect.Max.Y-1, rect.Min.Y)),
	}
}
