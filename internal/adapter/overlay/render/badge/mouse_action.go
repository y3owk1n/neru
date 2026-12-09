package badge

const (
	mouseActionSquareRadiusScale = 0.18
	mouseActionMinSquareRadius   = 2.0
)

// MouseActionRadius returns the click indicator's corner radius at size. A
// square rounds like macOS, MAX(size * 0.18, 2). Any other shape is a circle.
func MouseActionRadius(shape string, size float64) float64 {
	if shape == "square" {
		return max(size*mouseActionSquareRadiusScale, mouseActionMinSquareRadius)
	}

	return size / halfDivisor
}
