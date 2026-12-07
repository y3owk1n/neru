package badge

import (
	"image"
	"math"
	"strconv"
	"strings"
)

const (
	hexOpaqueWhite = 0xFFFFFFFF
	hexRepeatCount = 2
	hexLenShort    = 3
	hexLenNoAlpha  = 6
	hexLenFull     = 8

	autoPaddingHorizontalMultiplier = 0.6
	autoPaddingVerticalMultiplier   = 0.35
	autoPaddingMinHorizontal        = 6
	autoPaddingMinVertical          = 4
	textWidthMultiplier             = 0.7
	textHeightMultiplier            = 1.4
	paddingSideCount                = 2

	fallbackFontSize = 14

	halfDivisor = 2
)

// ParseHexARGB converts a "#RGB", "#RRGGBB" or "#AARRGGBB" color to packed
// ARGB, returning opaque white for anything it cannot read.
func ParseHexARGB(value string) uint32 {
	value = strings.TrimPrefix(strings.TrimSpace(value), "#")

	switch len(value) {
	case hexLenShort:
		value = "FF" + strings.Repeat(string(value[0]), hexRepeatCount) +
			strings.Repeat(string(value[1]), hexRepeatCount) +
			strings.Repeat(string(value[2]), hexRepeatCount)
	case hexLenNoAlpha:
		value = "FF" + value
	case hexLenFull:
	default:
		return hexOpaqueWhite
	}

	parsed, err := strconv.ParseUint(value, 16, 32)
	if err != nil {
		return hexOpaqueWhite
	}

	return uint32(parsed)
}

// AutoPadding resolves a configured padding value against the font size.
// Non-negative values are used as-is. Negative values select an automatic
// padding proportional to the font size with a floor.
func AutoPadding(fontSize float64, padding int, horizontal bool) int {
	if padding >= 0 {
		return padding
	}

	if horizontal {
		return max(int(fontSize*autoPaddingHorizontalMultiplier), autoPaddingMinHorizontal)
	}

	return max(int(fontSize*autoPaddingVerticalMultiplier), autoPaddingMinVertical)
}

// EstimateTextWidth estimates the rendered width of text at the given font
// size, using the same rune-count heuristic on every platform.
func EstimateTextWidth(text string, fontSize float64) int {
	return int(math.Ceil(float64(len([]rune(text))) * fontSize * textWidthMultiplier))
}

// EstimateTextHeight estimates the rendered line height at the given font size.
func EstimateTextHeight(fontSize float64) int {
	return int(math.Ceil(fontSize * textHeightMultiplier))
}

// TextFont is the font a badge's text is drawn in.
type TextFont struct {
	Family string
	Size   float64
	Bold   bool
}

// Size returns the outer badge width and height for text drawn in font, with
// auto padding on both axes. Width is measured (TextWidth). Height uses the
// line-height estimate.
func Size(text string, font TextFont, paddingX, paddingY int) (int, int) {
	resolvedX := AutoPadding(font.Size, paddingX, true)
	resolvedY := AutoPadding(font.Size, paddingY, false)

	width := TextWidth(text, font.Family, font.Size, font.Bold) + resolvedX*paddingSideCount
	height := EstimateTextHeight(font.Size) + resolvedY*paddingSideCount

	return width, height
}

// Bounds returns the badge rectangle anchored at (posX+offsetX, posY+offsetY)
// and sized by Size. A non-positive font size falls back to a readable
// default.
func Bounds(
	posX, posY, offsetX, offsetY int,
	text string,
	font TextFont,
	paddingX, paddingY int,
) image.Rectangle {
	if font.Size <= 0 {
		font.Size = fallbackFontSize
	}

	width, height := Size(text, font, paddingX, paddingY)

	return image.Rect(
		posX+offsetX,
		posY+offsetY,
		posX+offsetX+width,
		posY+offsetY+height,
	)
}

// CenteredIn returns a width x height rectangle centered inside container.
// Integer math truncates toward the origin on odd sizes, so a plate is on
// the same pixel on every backend. A badge larger than container overhangs it
// unclamped. The autohide threshold handles plates that outgrow their cell.
func CenteredIn(container image.Rectangle, width, height int) image.Rectangle {
	centerX := container.Min.X + container.Dx()/halfDivisor
	centerY := container.Min.Y + container.Dy()/halfDivisor

	return CenteredOn(image.Pt(centerX, centerY), width, height)
}

// CenteredOn returns a width x height rectangle centered on a point.
func CenteredOn(center image.Point, width, height int) image.Rectangle {
	originX := center.X - width/halfDivisor
	originY := center.Y - height/halfDivisor

	return image.Rect(originX, originY, originX+width, originY+height)
}

// BorderRadius resolves a configured border radius for bounds. Negative
// selects an automatic radius, capped at autoCap (e.g. 6 px for hint badges),
// or a full pill when autoCap is 0. Zero means sharp corners. Positive values
// clamp to half the smaller side.
func BorderRadius(configured int, bounds image.Rectangle, autoCap float64) float64 {
	maxRadius := float64(min(bounds.Dx(), bounds.Dy())) / halfDivisor

	if configured < 0 {
		if autoCap > 0 {
			return min(maxRadius, autoCap)
		}

		return maxRadius
	}

	if configured == 0 {
		return 0
	}

	return min(float64(configured), maxRadius)
}
