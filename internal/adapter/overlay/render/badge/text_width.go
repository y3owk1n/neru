package badge

import (
	"math"
	"sync"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

const (
	// asciiRunes is how many runes a width table holds. Labels are mostly keys
	// and digits, so a rune-indexed table holds nearly all of them.
	asciiRunes = 128

	// firstPrintableASCII and lastPrintableASCII bound what WarmTextWidths
	// measures ahead of a draw.
	firstPrintableASCII = ' '
	lastPrintableASCII  = '~'

	// widthReferenceSize is the size every character is measured at. Widths
	// are stored per unit of font size, so a table depends only on family and
	// weight and can be filled before the display scale is known. Large so
	// hinting at small sizes doesn't skew it.
	widthReferenceSize = 64

	// maxWidthTables bounds the cached tables (one per family and weight), so
	// trying many fonts doesn't grow the cache forever.
	maxWidthTables = 32
)

// widthKey identifies one face.
type widthKey struct {
	family string
	bold   bool
}

// widthTable is the measured advance of each ASCII rune in one face, per unit
// of font size.
type widthTable struct {
	mu     sync.RWMutex
	widths [asciiRunes]float64
	known  [asciiRunes]bool
}

var (
	widthTablesMu sync.RWMutex
	widthTables   = map[widthKey]*widthTable{}
)

// TextWidth returns the width of text in a font, measured by
// ports.MeasureText, for sizing a label's box.
//
// Widths are summed per rune from a per-face table that WarmTextWidths fills
// on config apply, so a draw measures nothing. Ignores kerning, which can only
// make a box slightly wider. Runes outside the table are measured on first
// draw and cached by the platform measurer. Falls back to EstimateTextWidth
// when the platform can't measure.
func TextWidth(text, family string, fontSize float64, bold bool) int {
	if text == "" || fontSize <= 0 {
		return EstimateTextWidth(text, fontSize)
	}

	table := widthTableFor(widthKey{family: family, bold: bold})

	// Fast path: all runes known, one read lock. Hint labels take this on
	// every keypress.
	if perSize, known := table.sumKnown(text); known {
		return int(math.Ceil(perSize * fontSize))
	}

	var perSize float64

	for _, character := range text {
		width, measured := table.widthOf(character, family, bold)
		if !measured {
			return EstimateTextWidth(text, fontSize)
		}

		perSize += width
	}

	return int(math.Ceil(perSize * fontSize))
}

// WarmTextWidths measures every printable ASCII character and every character
// of extra in one face, so later TextWidth calls measure nothing. It calls the
// platform once per character, so run it on config apply, never in a draw.
func WarmTextWidths(family string, bold bool, extra string) {
	table := widthTableFor(widthKey{family: family, bold: bold})

	for character := firstPrintableASCII; character <= lastPrintableASCII; character++ {
		if _, measured := table.widthOf(character, family, bold); !measured {
			// The platform cannot measure, so there is nothing to warm.
			return
		}
	}

	for _, character := range extra {
		table.widthOf(character, family, bold)
	}
}

func widthTableFor(key widthKey) *widthTable {
	widthTablesMu.RLock()

	table, found := widthTables[key]

	widthTablesMu.RUnlock()

	if found {
		return table
	}

	widthTablesMu.Lock()
	defer widthTablesMu.Unlock()

	if table, found = widthTables[key]; found {
		return table
	}

	if len(widthTables) >= maxWidthTables {
		clear(widthTables)
	}

	table = &widthTable{}
	widthTables[key] = table

	return table
}

// sumKnown sums a text's widths when the table already holds every character.
func (t *widthTable) sumKnown(text string) (float64, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	var total float64

	for _, character := range text {
		if character >= asciiRunes || !t.known[character] {
			return 0, false
		}

		total += t.widths[character]
	}

	return total, true
}

// widthOf returns one rune's width per unit of font size, measuring it on
// first use. Non-ASCII runes go to the platform measurer every time, which
// caches per string.
func (t *widthTable) widthOf(character rune, family string, bold bool) (float64, bool) {
	inTable := character < asciiRunes

	if inTable {
		t.mu.RLock()
		width, known := t.widths[character], t.known[character]
		t.mu.RUnlock()

		if known {
			return width, true
		}
	}

	metrics, err := ports.MeasureText(string(character), family, widthReferenceSize, bold)
	if err != nil {
		// Not cached, so a briefly unusable text layer gets asked again.
		return 0, false
	}

	perSize := metrics.Width / widthReferenceSize

	if inTable {
		t.mu.Lock()
		t.widths[character], t.known[character] = perSize, true
		t.mu.Unlock()
	}

	return perSize, true
}
