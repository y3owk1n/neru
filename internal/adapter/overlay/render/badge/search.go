package badge

import (
	"image"
	"strconv"
)

// searchPrompt is shown before anything is typed. Matches macOS
// (`drawSearchInputInRect`, overlay_darwin.m).
const searchPrompt = "/ Search hints"

// SearchLabel returns the hint search badge text: a prompt while query is
// empty, else the query and the match count. Linux and Windows use it. macOS
// builds the same string in Objective-C (`drawSearchInputInRect`).
func SearchLabel(query string, resultCount int) string {
	if query == "" {
		return searchPrompt
	}

	return "/ " + query + "  " + strconv.Itoa(resultCount)
}

// SearchBounds returns the hint search box and the rect its text is centered
// in, laid out as macOS does (searchInputBoxRect:). The text sits left at the
// padding and the box is at least minWidth wide. The text rect spans the
// padding too, so a glyph wider than the estimate isn't clipped. font.Size is
// already scaled. minWidth is `hints.search_input_ui.width`, in pixels.
func SearchBounds(
	position image.Point,
	minWidth int,
	label string,
	font TextFont,
	paddingX, paddingY int,
	scale float64,
) (image.Rectangle, image.Rectangle) {
	if font.Size <= 0 {
		font.Size = fallbackFontSize
	}

	padX, padY := SearchPadding(font.Size, paddingX, paddingY, scale)
	textWidth := TextWidth(label, font.Family, font.Size, font.Bold)
	width := max(minWidth, textWidth+padX*paddingSideCount)
	height := LineHeight(font.Size) + padY*paddingSideCount

	box := image.Rect(position.X, position.Y, position.X+width, position.Y+height)
	text := image.Rect(box.Min.X, box.Min.Y, box.Min.X+textWidth+padX*paddingSideCount, box.Max.Y)

	return box, text
}
