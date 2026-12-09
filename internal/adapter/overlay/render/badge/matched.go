package badge

import (
	"image"
	"unicode/utf8"
)

// MatchedSplit is the x where label's first matched runes end, with label
// centered in bounds. macOS colors only the typed prefix (hintStringForLabel:,
// setLabel: in overlay_darwin.m). A backend that can't color part of a string
// draws the whole label once per color, clipped either side of this x, so the
// glyphs keep one layout. font.Size is in pixels.
func MatchedSplit(label string, matched int, bounds image.Rectangle, font TextFont) int {
	split := 0
	for range matched {
		_, size := utf8.DecodeRuneInString(label[split:])
		if size == 0 {
			break
		}

		split += size
	}

	width := TextWidth(label, font.Family, font.Size, font.Bold)
	left := bounds.Min.X + (bounds.Dx()-width)/halfDivisor

	return left + TextWidth(label[:split], font.Family, font.Size, font.Bold)
}
