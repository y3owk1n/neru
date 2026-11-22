package vision

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/clipperhouse/displaywidth"
	"github.com/clipperhouse/uax29/v2/graphemes"

	"github.com/y3owk1n/neru/internal/ports"
)

// bytesPerRGBA is the bytes of one pixel in an image.RGBA.
const bytesPerRGBA = 4

// Divisors for a half, a third, a quarter and a sixth of a length.
const (
	halfDivisor    = 2
	thirdDivisor   = 3
	quarterDivisor = 4
	sixthDivisor   = 6
)

// lineSymbol is one recognized character, its ink box in image pixels, and
// its line and word index.
type lineSymbol struct {
	text       string
	ink        image.Rectangle
	line, word int
}

// piecesFromSymbols turns recognized characters into ReadLines pieces in
// region's global coordinates, as the macOS bridge does. A word's cells meet
// halfway between their ink and snap to blank columns, since tesseract boxes
// are rough. A word whose ink runs backwards becomes one piece. Chinese,
// Japanese and Korean runs are placed by placeWideRuns, from the recognizer's
// character boxes when fromBoxes says they are exact.
func piecesFromSymbols(
	symbols []lineSymbol,
	img *image.RGBA,
	region image.Rectangle,
	fromBoxes bool,
) [][]ports.TextPiece {
	var lines [][]ports.TextPiece

	placed := placeWideRuns(symbols, img, snapWindow(img.Rect, region), fromBoxes)
	spans := lineSpans(symbols)
	borders := newBorderScan(img)

	for start := 0; start < len(symbols); {
		end := start + 1
		for end < len(symbols) && symbols[end].line == symbols[start].line &&
			symbols[end].word == symbols[start].word {
			end++
		}

		word := symbols[start:end]
		box := word[0].ink

		for _, symbol := range word[1:] {
			box = box.Union(symbol.ink)
		}

		line := word[0].line
		for len(lines) <= line {
			lines = append(lines, nil)
		}

		above, below := borders.bordersOf(box, spans[line])
		above, below = toRegionLength(
			above,
			img.Rect,
			region,
		), toRegionLength(
			below,
			img.Rect,
			region,
		)

		if allPlaced(placed, start, end) {
			for index, symbol := range word {
				place := placed[start+index]
				lines[line] = append(lines[line], ports.TextPiece{
					Text:        fullwidthPunctuation(symbol.text),
					Bounds:      toRegion(place.cell, img.Rect, region),
					Word:        place.word,
					Background:  backgroundOf(img, place.cell),
					BorderAbove: above,
					BorderBelow: below,
				})
			}

			start = end

			continue
		}

		background := backgroundOf(img, box)

		if !leftToRight(word) {
			var text strings.Builder
			for _, symbol := range word {
				text.WriteString(symbol.text)
			}

			lines[line] = append(lines[line], ports.TextPiece{
				Text:        text.String(),
				Bounds:      toRegion(box, img.Rect, region),
				Word:        word[0].word,
				Background:  background,
				BorderAbove: above,
				BorderBelow: below,
			})
			start = end

			continue
		}

		cells := snapToBlankColumns(symbolCells(word), img, box, snapWindow(img.Rect, region))

		for index, symbol := range word {
			cell := image.Rect(cells[index][0], box.Min.Y, cells[index][1], box.Max.Y)
			lines[line] = append(lines[line], ports.TextPiece{
				Text:        symbol.text,
				Bounds:      toRegion(cell, img.Rect, region),
				Word:        symbol.word,
				Background:  background,
				BorderAbove: above,
				BorderBelow: below,
			})
		}

		start = end
	}

	return lines
}

// placeWideRuns places runs of single character words or double width
// characters that contain at least one double width character, keyed by
// symbol index. A run counts as one word, since Chinese and Japanese have no
// spaces. A space ends a run, keeping Korean words apart. wideRunCells cuts
// the cells from exact boxes (Windows OCR), evenPitchCells from the ink
// otherwise (tesseract).
func placeWideRuns(
	symbols []lineSymbol,
	img *image.RGBA,
	window int,
	fromBoxes bool,
) map[int]wideCell {
	single := func(index int) bool {
		symbol := symbols[index]
		sameWord := func(other int) bool {
			return other >= 0 && other < len(symbols) && symbols[other].line == symbol.line &&
				symbols[other].word == symbol.word
		}

		return !sameWord(index-1) && !sameWord(index+1)
	}

	member := func(index int) bool { return single(index) || textHasWide(symbols[index].text) }

	placed := map[int]wideCell{}

	for start := 0; start < len(symbols); {
		if !member(start) {
			start++

			continue
		}

		// A space between multi character words (Korean) ends the run. Boxes
		// drift, so look for the space in the pixels.
		joins := func(index int) bool {
			if symbols[index].word == symbols[index-1].word || single(index) || single(index-1) {
				return true
			}

			return !spaceBetween(img, symbols[index-1].ink, symbols[index].ink)
		}

		end := start + 1
		for end < len(symbols) && symbols[end].line == symbols[start].line && member(end) &&
			joins(end) {
			end++
		}

		run := symbols[start:end]
		if slices.ContainsFunc(
			run,
			func(symbol lineSymbol) bool { return textHasWide(symbol.text) },
		) {
			var cells []image.Rectangle
			if fromBoxes {
				cells = wideRunCells(symbols, start, end, img, window)
			} else {
				cells = evenPitchCells(run, img)
			}

			for index, cell := range cells {
				placed[start+index] = wideCell{cell: cell, word: run[0].word}
			}
		}

		start = end
	}

	return placed
}

// wideCell is a cell placeWideRuns assigned and its word.
type wideCell struct {
	cell image.Rectangle
	word int
}

// spaceBetween reports a blank stretch wider than a third of the characters'
// height across both boxes, which can drift.
func spaceBetween(img *image.RGBA, previous, current image.Rectangle) bool {
	box := previous.Union(current).Intersect(img.Rect)
	if box.Empty() {
		return false
	}

	background := lumaOf(img, box)
	space := max(previous.Dy(), current.Dy()) / thirdDivisor
	blank := 0

	for column := box.Min.X; column < box.Max.X; column++ {
		if inkedColumn(img, column, box, background) {
			blank = 0

			continue
		}

		blank++
		if blank > space {
			return true
		}
	}

	return false
}

// allPlaced reports whether every symbol from start to end has a placed cell.
func allPlaced(placed map[int]wideCell, start, end int) bool {
	for index := start; index < end; index++ {
		if _, ok := placed[index]; !ok {
			return false
		}
	}

	return true
}

// wideRunCells cuts symbols[start:end] into cells that meet halfway between
// the characters' boxes and snap to blank columns, as other words do. The
// ends follow the run's ink up to its neighbors on the line, since the
// recognizer's end boxes can stop before it.
func wideRunCells(
	symbols []lineSymbol,
	start, end int,
	img *image.RGBA,
	window int,
) []image.Rectangle {
	run := symbols[start:end]

	box := run[0].ink
	for _, symbol := range run[1:] {
		box = box.Union(symbol.ink)
	}

	visible := box.Intersect(img.Rect)
	if visible.Empty() {
		return nil
	}

	floor, ceiling := box.Min.X-box.Dy(), box.Max.X+box.Dy()
	if start > 0 && symbols[start-1].line == run[0].line {
		floor = max(floor, symbols[start-1].ink.Max.X)
	}

	if end < len(symbols) && symbols[end].line == run[0].line {
		ceiling = min(ceiling, symbols[end].ink.Min.X)
	}

	edges := snapToBlankColumns(symbolCells(run), img, box, window)
	left, right := inkEnds(img, visible, floor, ceiling)
	last := len(edges) - 1
	edges[0][0] = min(left, edges[0][1]-1)
	edges[last][1] = max(right, edges[last][0]+1)

	cells := make([]image.Rectangle, len(run))
	for index, edge := range edges {
		cells[index] = image.Rect(edge[0], box.Min.Y, edge[1], box.Max.Y)
	}

	return cells
}

// inkEnds is where the ink touching box's ends stops, within floor and
// ceiling. Ink starting up to a sixth of the box height past an end counts as
// touching.
func inkEnds(img *image.RGBA, box image.Rectangle, floor, ceiling int) (int, int) {
	background := lumaOf(img, box)
	inked := func(column int) bool { return inkedColumn(img, column, box, background) }
	reach := max(box.Dy()/sixthDivisor, 1)

	left := box.Min.X
	for column := box.Min.X - 1; column >= max(box.Min.X-reach, floor); column-- {
		if inked(column) {
			left = column
		}
	}

	for left < box.Min.X && left > floor && inked(left-1) {
		left--
	}

	right := box.Max.X
	for column := box.Max.X; column < min(box.Max.X+reach, ceiling); column++ {
		if inked(column) {
			right = column + 1
		}
	}

	for right > box.Max.X && right < ceiling && inked(right) {
		right++
	}

	return left, right
}

// evenPitchCells cuts the ink under run into one cell per character with
// evenPitchCuts. The pitch keeps a gap inside a character (the halves of 测)
// from making a sliver cell.
func evenPitchCells(run []lineSymbol, img *image.RGBA) []image.Rectangle {
	box := run[0].ink
	for _, symbol := range run[1:] {
		box = box.Union(symbol.ink)
	}

	box = box.Intersect(img.Rect)
	if box.Empty() {
		return nil
	}

	background := lumaOf(img, box)

	inked := func(column int) bool { return inkedColumn(img, column, box, background) }

	// Extend to the ink at each end, at most one character height past the
	// box, so an inked background can't stretch it to the frame edges.
	left, right := box.Min.X, box.Max.X
	for left > box.Min.X-box.Dy() && inked(left-1) {
		left--
	}

	for left < right && !inked(left) {
		left++
	}

	for right < box.Max.X+box.Dy() && inked(right) {
		right++
	}

	for right > left && !inked(right-1) {
		right--
	}

	edges := evenPitchCuts(left, right, inked, len(run))

	cells := make([]image.Rectangle, len(run))
	for index := range run {
		cells[index] = image.Rect(
			edges[index],
			box.Min.Y,
			max(edges[index+1], edges[index]+1),
			box.Max.Y,
		)
	}

	return cells
}

// evenPitchCuts cuts left..right into count cells closest to an even pitch by
// squared error. A cut through ink costs as much as half a pitch off, so cuts
// favor gaps. Returns count+1 edges, evenly spaced when nothing fits.
func evenPitchCuts(left, right int, inked func(int) bool, count int) []int {
	width := right - left
	pitch := float64(width) / float64(count)
	inkCost := pitch * pitch / quarterDivisor

	even := func() []int {
		edges := make([]int, count+1)
		for index := range edges {
			edges[index] = left + width*index/count
		}

		return edges
	}

	// A cell is a third of a pitch to two pitches wide.
	narrowest := max(int(pitch/thirdDivisor), 1)
	widest := int(pitch*halfDivisor) + 1

	// best[cells][offset] is the least cost of cutting left..left+offset into
	// that many cells. from[cells][offset] is where the last one starts.
	best := make([][]float64, count+1)
	from := make([][]int, count+1)

	for cells := range best {
		best[cells] = make([]float64, width+1)
		from[cells] = make([]int, width+1)

		for offset := range best[cells] {
			best[cells][offset] = math.Inf(1)
		}
	}

	best[0][0] = 0

	for cells := 1; cells <= count; cells++ {
		for offset := 1; offset <= width; offset++ {
			cut := 0.0
			if cells < count && inked(left+offset) {
				cut = inkCost
			}

			for size := narrowest; size <= min(widest, offset); size++ {
				diff := float64(size) - pitch

				total := best[cells-1][offset-size] + diff*diff + cut
				if total < best[cells][offset] {
					best[cells][offset], from[cells][offset] = total, offset-size
				}
			}
		}
	}

	if math.IsInf(best[count][width], 1) {
		return even()
	}

	edges := make([]int, count+1)
	edges[count] = right

	for cells, offset := count, width; cells > 0; cells-- {
		offset = from[cells][offset]
		edges[cells-1] = left + offset
	}

	return edges
}

// fullwidthPunctuation maps ASCII punctuation tesseract read in a Chinese or
// Japanese run to its fullwidth form, such as "，" for ",".
func fullwidthPunctuation(text string) string {
	const fullwidthOffset = 0xFEE0

	if len(text) == 1 && strings.ContainsRune("!(),:;?", rune(text[0])) {
		return string(rune(text[0]) + fullwidthOffset)
	}

	return text
}

// textHasWide reports whether text has a character that takes two cells.
func textHasWide(text string) bool {
	for _, r := range text {
		if displaywidth.Rune(r) > 1 {
			return true
		}
	}

	return false
}

// wordSymbols splits a word box (img pixels) into one symbol per character.
// The narrowest gaps between ink runs merge until there's one run per
// character. With fewer runs than characters (touching letters) it splits by
// character width.
func wordSymbols(img *image.RGBA, text string, box image.Rectangle, line, word int) []lineSymbol {
	var chars []string
	for char := graphemes.FromString(text); char.Next(); {
		chars = append(chars, char.Value())
	}

	symbol := func(char string, left, right int) lineSymbol {
		return lineSymbol{
			text: char, ink: image.Rect(left, box.Min.Y, right, box.Max.Y), line: line, word: word,
		}
	}

	visible := box.Intersect(img.Rect)
	if len(chars) <= 1 || visible.Empty() {
		return []lineSymbol{symbol(text, box.Min.X, box.Max.X)}
	}

	runs := inkRuns(img, visible)

	for len(runs) > len(chars) {
		narrowest := 0

		for index := 1; index+1 < len(runs); index++ {
			if runs[index+1][0]-runs[index][1] < runs[narrowest+1][0]-runs[narrowest][1] {
				narrowest = index
			}
		}

		next := narrowest + 1
		runs[narrowest][1] = runs[next][1]
		runs = slices.Delete(runs, next, next+1)
	}

	symbols := make([]lineSymbol, len(chars))

	if len(runs) == len(chars) {
		for index, char := range chars {
			symbols[index] = symbol(char, runs[index][0], runs[index][1])
		}

		return symbols
	}

	total := 0
	for _, char := range chars {
		total += max(displaywidth.String(char), 1)
	}

	left, cells := box.Min.X, 0

	for index, char := range chars {
		cells += max(displaywidth.String(char), 1)
		right := box.Min.X + box.Dx()*cells/total
		symbols[index] = symbol(char, left, right)
		left = right
	}

	return symbols
}

// inkRuns returns the inked column runs of box as [first, last+1).
func inkRuns(img *image.RGBA, box image.Rectangle) [][2]int {
	background := lumaOf(img, box)

	var runs [][2]int

	for column := box.Min.X; column < box.Max.X; column++ {
		if !inkedColumn(img, column, box, background) {
			continue
		}

		if len(runs) > 0 && runs[len(runs)-1][1] == column {
			runs[len(runs)-1][1] = column + 1
		} else {
			runs = append(runs, [2]int{column, column + 1})
		}
	}

	return runs
}

// leftToRight reports whether each character's ink in word starts and ends
// right of the one before it.
func leftToRight(word []lineSymbol) bool {
	for index := 1; index < len(word); index++ {
		current, previous := word[index].ink, word[index-1].ink
		if current.Min.X < previous.Min.X || current.Max.X < previous.Max.X {
			return false
		}
	}

	return true
}

// symbolCells returns each character's cell edges, halfway to its neighbors'
// ink, and half the mean gap past the ink at the word's ends.
func symbolCells(word []lineSymbol) [][2]int {
	halfGap := 1

	if len(word) > 1 {
		gaps := 0
		for index := 1; index < len(word); index++ {
			gaps += max(word[index].ink.Min.X-word[index-1].ink.Max.X, 0)
		}

		halfGap = max(gaps/(len(word)-1)/halfDivisor, 1)
	}

	cells := make([][2]int, len(word))

	for index, symbol := range word {
		left, right := symbol.ink.Min.X-halfGap, symbol.ink.Max.X+halfGap
		if index > 0 {
			left = (word[index-1].ink.Max.X + symbol.ink.Min.X) / halfDivisor
		}

		if index+1 < len(word) {
			right = (symbol.ink.Max.X + word[index+1].ink.Min.X) / halfDivisor
		}

		cells[index] = [2]int{left, max(right, left+1)}
	}

	return cells
}

// snapPoints is how far a character boundary may move to a blank column, in
// points. Same as macOS.
const snapPoints = 3

// snapWindow is snapPoints in image pixels.
func snapWindow(pixels, region image.Rectangle) int {
	if region.Dx() == 0 {
		return snapPoints
	}

	return max(snapPoints*pixels.Dx()/region.Dx(), 1)
}

// inkContrast is the luma distance from background that counts as ink. Same
// as macOS.
const inkContrast = 64

// snapToBlankColumns moves each boundary between cells to the nearest blank
// column within window pixels, since tesseract's rough boxes can put the
// midpoint inside a character.
func snapToBlankColumns(cells [][2]int, img *image.RGBA, box image.Rectangle, window int) [][2]int {
	if len(cells) <= 1 {
		return cells
	}

	box = box.Intersect(img.Rect)
	if box.Empty() {
		return cells
	}

	background := lumaOf(img, box)

	blank := func(column int) bool {
		return column < box.Min.X || column >= box.Max.X ||
			!inkedColumn(img, column, box, background)
	}

	for index := 1; index < len(cells); index++ {
		edge := cells[index][0]

		for distance := 0; distance <= window; distance++ {
			if blank(edge - distance) {
				edge -= distance

				break
			}

			if blank(edge + distance) {
				edge += distance

				break
			}
		}

		edge = min(max(edge, cells[index-1][0]+1), cells[index][1]-1)
		cells[index-1][1], cells[index][0] = edge, edge
	}

	return cells
}

// inkedColumn reports whether column has a pixel more than inkContrast from
// background between box's top and bottom. Columns outside img have none.
func inkedColumn(img *image.RGBA, column int, box image.Rectangle, background int) bool {
	if column < img.Rect.Min.X || column >= img.Rect.Max.X {
		return false
	}

	box = box.Intersect(img.Rect)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		i := img.PixOffset(column, y)
		if abs(luma(img.Pix[i], img.Pix[i+1], img.Pix[i+2])-background) > inkContrast {
			return true
		}
	}

	return false
}

// lumaOf is the background luma inside box. It picks the densest band of
// lumas (backgroundBand each side), then its most common luma. Inside the box
// beats the edges, which can sit on a border like a current line highlight.
// The band groups a gradient's lumas, which would otherwise lose to solid
// text.
func lumaOf(img *image.RGBA, box image.Rectangle) int {
	var histogram [256]int

	box = box.Intersect(img.Rect)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		row := img.Pix[img.PixOffset(box.Min.X, y):img.PixOffset(box.Max.X, y)]
		for i := 0; i+2 < len(row); i += bytesPerRGBA {
			histogram[luma(row[i], row[i+1], row[i+2])]++
		}
	}

	band, busiest := 0, -1
	for value := range histogram {
		count := 0
		for near := max(0, value-backgroundBand); near <= min(len(histogram)-1, value+backgroundBand); near++ {
			count += histogram[near]
		}

		if count > busiest {
			band, busiest = value, count
		}
	}

	best := max(0, band-backgroundBand)
	for value := best; value <= min(len(histogram)-1, band+backgroundBand); value++ {
		if histogram[value] > histogram[best] {
			best = value
		}
	}

	return best
}

// backgroundBand is lumaOf's band half width.
const backgroundBand = 8

// The Rec. 601 luma weights, in thousandths.
const (
	lumaRed   = 299
	lumaGreen = 587
	lumaBlue  = 114
	lumaScale = 1000
)

// luma is a pixel's brightness, 0 to 255.
func luma(red, green, blue uint8) int {
	return (lumaRed*int(red) + lumaGreen*int(green) + lumaBlue*int(blue)) / lumaScale
}

func abs(value int) int {
	if value < 0 {
		return -value
	}

	return value
}

// toRegion maps rect from image pixels to region's global coordinates.
func toRegion(rect, pixels, region image.Rectangle) image.Rectangle {
	scale := func(value, from, to, fromSize, toSize int) int {
		if fromSize == 0 {
			return to
		}

		return to + (value-from)*toSize/fromSize
	}

	return image.Rect(
		scale(rect.Min.X, pixels.Min.X, region.Min.X, pixels.Dx(), region.Dx()),
		scale(rect.Min.Y, pixels.Min.Y, region.Min.Y, pixels.Dy(), region.Dy()),
		scale(rect.Max.X, pixels.Min.X, region.Min.X, pixels.Dx(), region.Dx()),
		scale(rect.Max.Y, pixels.Min.Y, region.Min.Y, pixels.Dy(), region.Dy()),
	)
}

// toRegionLength scales a vertical length from image pixels to region units.
// Nonzero stays at least 1, since 0 means no border.
func toRegionLength(length int, pixels, region image.Rectangle) int {
	if length == 0 || pixels.Dy() == 0 {
		return length
	}

	return max(length*region.Dy()/pixels.Dy(), 1)
}

// lineSpans returns each line's column span, first ink to last.
func lineSpans(symbols []lineSymbol) map[int][2]int {
	spans := map[int][2]int{}

	for _, symbol := range symbols {
		span, seen := spans[symbol.line]
		if !seen {
			span = [2]int{symbol.ink.Min.X, symbol.ink.Max.X}
		}

		spans[symbol.line] = [2]int{min(span[0], symbol.ink.Min.X), max(span[1], symbol.ink.Max.X)}
	}

	return spans
}

// bordersOf looks borderReachLines word heights above and below. A row is a
// border when borderCoverPercent of its borderSamples differ from the
// background by more than borderContrast in a channel and agree with each
// other within borderContrast. Text never does.
const (
	borderReachLines   = 3
	borderCoverPercent = 90
	borderContrast     = 12
	borderSamples      = 64
	// borderPercent is the scale borderCoverPercent is on.
	borderPercent = 100
)

// bordersOf returns the pixel distance above and below box to the nearest
// border across span (the line's columns), or 0. Checking the whole line
// keeps underlines and the line above from counting.
func bordersOf(img *image.RGBA, box image.Rectangle, span [2]int) (int, int) {
	return newBorderScan(img).bordersOf(box, span)
}

// borderScan answers bordersOf for the words of one image, remembering each
// row it has checked against a span and background. The words of a line share
// both, so a line's rows are scanned once rather than once per word.
type borderScan struct {
	img  *image.RGBA
	rows map[borderLine][]int8
}

// borderLine is a span and background rows are checked against. Its row
// answers are 0 for not yet checked, 1 for a border and -1 for none.
type borderLine struct {
	span       [2]int
	background color.RGBA
}

func newBorderScan(img *image.RGBA) *borderScan {
	return &borderScan{img: img, rows: map[borderLine][]int8{}}
}

func (s *borderScan) bordersOf(box image.Rectangle, span [2]int) (int, int) {
	img := s.img

	background, found := rawBackgroundOf(img, box)
	if !found || span[1] <= span[0] {
		return 0, 0
	}

	key := borderLine{span: span, background: background}

	rows := s.rows[key]
	if rows == nil {
		rows = make([]int8, img.Rect.Dy())
		s.rows[key] = rows
	}

	border := func(y int) bool {
		answer := &rows[y-img.Rect.Min.Y]
		if *answer == 0 {
			*answer = -1
			if borderRow(img, y, span, background) {
				*answer = 1
			}
		}

		return *answer == 1
	}

	reach := borderReachLines * box.Dy()
	above, below := 0, 0

	for y := box.Min.Y - 1; y >= max(img.Rect.Min.Y, box.Min.Y-reach); y-- {
		if border(y) {
			above = box.Min.Y - y

			break
		}
	}

	for y := box.Max.Y; y < min(img.Rect.Max.Y, box.Max.Y+reach); y++ {
		if border(y) {
			below = y - box.Max.Y + 1

			break
		}
	}

	return above, below
}

// borderRow reports whether row of img is a border across span.
func borderRow(img *image.RGBA, row int, span [2]int, background color.RGBA) bool {
	left, right := max(span[0], img.Rect.Min.X), min(span[1], img.Rect.Max.X)
	if right <= left {
		return false
	}

	step := max((right-left)/borderSamples, 1)
	samples, covered := 0, 0

	var first color.RGBA

	seen := false
	pix := img.Pix[img.PixOffset(left, row) : img.PixOffset(right-1, row)+bytesPerRGBA]

	for x := left; x < right; x += step {
		samples++

		i := (x - left) * bytesPerRGBA
		pixel := color.RGBA{R: pix[i], G: pix[i+1], B: pix[i+2], A: pix[i+3]}

		if !contrasts(pixel, background) {
			continue
		}

		if !seen {
			first, seen = pixel, true
		}

		if !contrasts(pixel, first) {
			covered++
		}
	}

	return samples > 0 && covered*borderPercent >= samples*borderCoverPercent
}

// contrasts reports whether two colors differ by more than borderContrast
// in a channel.
func contrasts(a, b color.RGBA) bool {
	differ := func(x, y uint8) bool { return max(x, y)-min(x, y) > borderContrast }

	return differ(a.R, b.R) || differ(a.G, b.G) || differ(a.B, b.B)
}

// rawBackgroundOf is the most common exact color along box's edges, which a
// border must contrast with.
func rawBackgroundOf(img *image.RGBA, box image.Rectangle) (color.RGBA, bool) {
	box = box.Inset(-1).Intersect(img.Rect)
	if box.Empty() {
		return color.RGBA{}, false
	}

	// A box's edge holds a few colors, so a short list counts them faster
	// than a map.
	type tally struct {
		pixel color.RGBA
		count int
	}

	var counts []tally

	add := func(x, y int) {
		i := img.PixOffset(x, y)
		pixel := color.RGBA{R: img.Pix[i], G: img.Pix[i+1], B: img.Pix[i+2], A: img.Pix[i+3]}

		for k := range counts {
			if counts[k].pixel == pixel {
				counts[k].count++

				return
			}
		}

		counts = append(counts, tally{pixel, 1})
	}

	for x := box.Min.X; x < box.Max.X; x++ {
		add(x, box.Min.Y)
		add(x, box.Max.Y-1)
	}

	for y := box.Min.Y; y < box.Max.Y; y++ {
		add(box.Min.X, y)
		add(box.Max.X-1, y)
	}

	best := counts[0]
	for _, t := range counts[1:] {
		if t.count > best.count || (t.count == best.count && pixelLess(t.pixel, best.pixel)) {
			best = t
		}
	}

	return best.pixel, true
}

// pixelLess orders colors so ties break the same way every time.
func pixelLess(a, b color.RGBA) bool {
	return uint32(a.R)<<16|uint32(a.G)<<8|uint32(a.B) < uint32(b.R)<<16|uint32(b.G)<<8|uint32(b.B)
}

// backgroundChannelBits is the high bits per channel kept when comparing
// backgrounds, so antialiasing and gradients bucket together.
const backgroundChannelBits = 4

// backgroundOf is the most common color along box's edges as 0xRRGGBB, each
// channel cut to backgroundChannelBits, or 0 for an empty box.
func backgroundOf(img *image.RGBA, box image.Rectangle) uint32 {
	box = box.Inset(-1).Intersect(img.Rect)
	if box.Empty() {
		return 0
	}

	const (
		shift  = 8 - backgroundChannelBits
		levels = 1 << backgroundChannelBits
	)

	var counts [levels * levels * levels]int

	tally := func(x, y int) {
		i := img.PixOffset(x, y)
		counts[(int(img.Pix[i]>>shift)*levels+int(img.Pix[i+1]>>shift))*levels+int(img.Pix[i+2]>>shift)]++
	}

	for x := box.Min.X; x < box.Max.X; x++ {
		tally(x, box.Min.Y)
		tally(x, box.Max.Y-1)
	}

	for y := box.Min.Y; y < box.Max.Y; y++ {
		tally(box.Min.X, y)
		tally(box.Max.X-1, y)
	}

	best := 0
	for index, count := range counts {
		if count > counts[best] {
			best = index
		}
	}

	red := uint32(best/(levels*levels)) << shift
	green := uint32(best/levels%levels) << shift
	blue := uint32(best%levels) << shift

	return red<<16 | green<<8 | blue
}

// mergeSecondLines replaces eng lines with an overlapping second language line
// when that line is in another script (lineInOtherScript) and they aren't.
// Those are lines eng garbled. Lines only the second read found are added.
// Lines match when they overlap by half the smaller box, as on macOS.
func mergeSecondLines(detected, second [][]ports.TextPiece) [][]ports.TextPiece {
	merged := slices.Clone(detected)

	for _, line := range second {
		if !lineInOtherScript(line) {
			continue
		}

		box := lineBounds(line)
		overlaps := func(other []ports.TextPiece) bool {
			otherBox := lineBounds(other)
			smaller := min(area(box), area(otherBox))

			return smaller > 0 && area(box.Intersect(otherBox))*halfDivisor >= smaller
		}

		if slices.ContainsFunc(merged, func(other []ports.TextPiece) bool {
			return overlaps(other) && lineInOtherScript(other)
		}) {
			continue
		}

		merged = append(slices.DeleteFunc(merged, overlaps), line)
	}

	return merged
}

// lineInOtherScript reports whether a line has a character taking two cells,
// or whether most of its letters are outside Latin script.
func lineInOtherScript(line []ports.TextPiece) bool {
	letters, other := 0, 0

	for _, piece := range line {
		if textHasWide(piece.Text) {
			return true
		}

		for _, r := range piece.Text {
			if unicode.IsLetter(r) {
				letters++

				if !unicode.Is(unicode.Latin, r) {
					other++
				}
			}
		}
	}

	return other > 0 && other*halfDivisor >= letters
}

// lineBounds is the box around a line's pieces.
func lineBounds(line []ports.TextPiece) image.Rectangle {
	var box image.Rectangle
	for _, piece := range line {
		box = box.Union(piece.Bounds)
	}

	return box
}
