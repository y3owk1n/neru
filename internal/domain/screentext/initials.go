package screentext

import "slices"

// WordStarts marks each letter or digit in folded (Fold output) that starts a
// word. That is one after a space or symbol, a capital after a lowercase
// letter (the A of saveAs), the last capital of a run before lowercase (the P
// of XMLParser), or a switch between letters and digits (the 2 of File2). Fold
// capitalizes each CJK syllable, so the Z of ShenZhen counts too.
func WordStarts(folded string) []bool {
	starts := make([]bool, len(folded))

	for index := range len(folded) {
		char := folded[index]
		if !isAlphanumeric(char) {
			continue
		}

		if index == 0 {
			starts[index] = true

			continue
		}

		previous := folded[index-1]
		nextIsLower := index+1 < len(folded) && isLower(folded[index+1])

		switch {
		case !isAlphanumeric(previous):
			starts[index] = true
		case isUpper(char):
			starts[index] = isLower(previous) || isDigit(previous) ||
				isUpper(previous) && nextIsLower
		default:
			starts[index] = isDigit(char) != isDigit(previous)
		}
	}

	return starts
}

// Initials matches query against text from the word start at. Each letter
// must come right after the previous one or at the line's next word start, so
// sas finds Save As and sz finds ShenZhen. Returns the sorted byte offsets
// where the last letter can match, or nil. text is Fold output, lowered for
// case insensitive search, and starts is its WordStarts.
func Initials(text string, starts []bool, query string, at int) []int {
	if query == "" || at >= len(text) || !starts[at] || text[at] != query[0] {
		return nil
	}

	landed := []int{at}

	for index := 1; index < len(query) && len(landed) > 0; index++ {
		next := query[index]

		var reached []int

		for _, from := range landed {
			if from+1 < len(text) && text[from+1] == next {
				reached = append(reached, from+1)
			}

			if to := NextWordStart(text, starts, from); to > from+1 && text[to] == next {
				reached = append(reached, to)
			}
		}

		slices.Sort(reached)
		landed = slices.Compact(reached)
	}

	return landed
}

// NextWordStart is the first word start after from on its line, or -1.
func NextWordStart(text string, starts []bool, from int) int {
	for to := from + 1; to < len(text) && text[to] != '\n'; to++ {
		if starts[to] {
			return to
		}
	}

	return -1
}

func isLower(char byte) bool { return char >= 'a' && char <= 'z' }

func isUpper(char byte) bool { return char >= 'A' && char <= 'Z' }

func isDigit(char byte) bool { return char >= '0' && char <= '9' }

func isAlphanumeric(char byte) bool { return isLower(char) || isUpper(char) || isDigit(char) }
