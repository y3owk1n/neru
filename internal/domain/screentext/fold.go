package screentext

import (
	"strings"
	"unicode/utf8"

	anyascii "github.com/anyascii/go"
	"github.com/clipperhouse/uax29/v2/graphemes"
)

// Fold romanizes text to ASCII so a US layout can search any script, as in
// 深圳 to ShenZhen, Борис to Boris, René to Rene. A character may fold to
// several letters or none. spans gives, per output byte, the start and end in
// text of the grapheme cluster it came from.
func Fold(text string) (string, [][2]int) {
	var out strings.Builder

	spans := make([][2]int, 0, len(text))

	for char := graphemes.FromString(text); char.Next(); {
		before := out.Len()

		for _, r := range char.Value() {
			if r < utf8.RuneSelf {
				out.WriteRune(r)
			} else {
				out.WriteString(anyascii.TransliterateRune(r))
			}
		}

		span := [2]int{char.Start(), char.End()}
		for range out.Len() - before {
			spans = append(spans, span)
		}
	}

	return out.String(), spans
}

// Exact reports whether query has a non-ASCII character, which makes a
// search match the screen text as typed instead of its Fold spelling. So á
// finds only á while a finds a and á.
func Exact(query string) bool {
	for _, r := range query {
		if r >= utf8.RuneSelf {
			return true
		}
	}

	return false
}
