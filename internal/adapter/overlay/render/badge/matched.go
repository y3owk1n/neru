package badge

import (
	"image"
	"unicode/utf8"
)

// LabelPart is one run of a label and the rect it's centered in.
type LabelPart struct {
	Text    string
	Bounds  image.Rectangle
	Matched bool
}

// MatchedParts splits label after its first matched runes, since macOS
// colors only the typed prefix (hintStringForLabel:, setLabel: in
// overlay_darwin.m). Each part gets its own rect, so the two still read as one
// label centered in bounds. font.Size is in pixels.
func MatchedParts(label string, matched int, bounds image.Rectangle, font TextFont) []LabelPart {
	if matched <= 0 {
		return []LabelPart{{Text: label, Bounds: bounds}}
	}

	if matched >= utf8.RuneCountInString(label) {
		return []LabelPart{{Text: label, Bounds: bounds, Matched: true}}
	}

	split := 0
	for range matched {
		_, size := utf8.DecodeRuneInString(label[split:])
		split += size
	}

	prefix, rest := label[:split], label[split:]
	prefixWidth := TextWidth(prefix, font.Family, font.Size, font.Bold)
	restWidth := TextWidth(rest, font.Family, font.Size, font.Bold)

	left := bounds.Min.X + (bounds.Dx()-prefixWidth-restWidth)/halfDivisor
	mid := left + prefixWidth

	return []LabelPart{
		{Text: prefix, Bounds: image.Rect(left, bounds.Min.Y, mid, bounds.Max.Y), Matched: true},
		{Text: rest, Bounds: image.Rect(mid, bounds.Min.Y, mid+restWidth, bounds.Max.Y)},
	}
}
