package badge

import (
	"image"
	"strconv"
)

// searchPrompt is shown before anything is typed. Matches macOS
// (`drawSearchInputInRect`, overlay_darwin.m).
const searchPrompt = "/ Search hints"

// SearchLabel returns the hint search badge text: a prompt while query is
// empty, else the query and the match count. Only Linux uses it. macOS builds
// the same string in Objective-C (`drawSearchInputInRect`). Windows builds its
// own, so it shows `/ sav  3 /` where the others show `/ sav  3`.
func SearchLabel(query string, resultCount int) string {
	if query == "" {
		return searchPrompt
	}

	return "/ " + query + "  " + strconv.Itoa(resultCount)
}

// SearchBounds returns the hint search badge rect: the label sized by Size,
// anchored at position, at least minWidth wide. minWidth is
// `hints.search_input_ui.width`. A longer query widens the badge, as on macOS
// (`drawSearchInputWithAttrString`).
func SearchBounds(
	position image.Point,
	minWidth int,
	label string,
	font TextFont,
	paddingX, paddingY int,
) image.Rectangle {
	bounds := Bounds(position.X, position.Y, 0, 0, label, font, paddingX, paddingY)

	if bounds.Dx() < minWidth {
		bounds.Max.X = bounds.Min.X + minWidth
	}

	return bounds
}
