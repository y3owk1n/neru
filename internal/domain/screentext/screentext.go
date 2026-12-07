// Package screentext lays out words read off the screen as text, so vim
// motions work on the screen like a buffer. Each byte maps back to the pixels
// it was read from.
package screentext

import (
	"image"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/clipperhouse/displaywidth"
	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/y3owk1n/fude/vim"
)

const (
	// maxBlankLines caps the blank lines one vertical gap becomes. Paragraph
	// motions need one.
	maxBlankLines = 2
	// halfDivisor halves a length to find a middle.
	halfDivisor = 2
	// A blank line's box is blankLineNumerator/blankLineDenominator of the
	// line pitch tall.
	blankLineNumerator   = 2
	blankLineDenominator = 3
)

// IconGlyph is the character written for an icon or picture on screen.
const IconGlyph = "□"

// Word is one word read off the screen, bounds in global coordinates. Boxes,
// when there's one per grapheme cluster of Text, are per character bounds.
// Without them each character gets a share of Bounds by cell width.
// Background is 0xRRGGBB, or zero when unknown.
type Word struct {
	Text       string
	Bounds     image.Rectangle
	Boxes      []image.Rectangle
	Background uint32
	// Line is the reader's line number, from 1, or 0 when unknown. Readers
	// split lines at column gutters, so words of two lines on one row join
	// only across a gap their spacing allows.
	Line int
	// BorderAbove and BorderBelow are the distance from Bounds to the nearest
	// border, or zero for none. Words never join across a border, so a card or
	// input is its own container even on a near identical background.
	BorderAbove, BorderBelow int

	icon bool
}

// Icon is an icon or picture at bounds, written as IconGlyph so motions can
// move to it. It's excluded from copies and edit selections, since the app has
// no such text.
func Icon(bounds image.Rectangle) Word {
	return Word{Text: IconGlyph, Bounds: bounds, Boxes: []image.Rectangle{bounds}, icon: true}
}

// Container is a block of screen text that belongs together, such as a
// column, sidebar or card, with its screen bounds and byte range.
type Container struct {
	Bounds     image.Rectangle
	Start, End int
	// Parent indexes the enclosing block in Text.Tree, or is -1 at the top.
	Parent int

	node int // index in the tree
}

// Text is the screen as lines of words. It implements vim.Text.
type Text struct {
	s          string
	starts     []int             // byte offset where each line starts
	boxes      []image.Rectangle // per byte, the pixels it was read from
	words      []image.Rectangle // every word's bounds
	containers []Container       // the leaves, in reading order
	tree       []Container       // every container, blocks too, root first
	icons      map[int]bool      // the bytes that are an icon's glyph
	iconStarts []int             // where each icon's glyph starts, in order
	cell       int               // the width of one character
}

// New lays words out as a vim buffer. Each container (column, sidebar, card)
// becomes a block in reading order, separated by a blank line so motions stay
// in a block.
//
// A word joins the line whose vertical span holds its center, and lines sort
// left to right. Indentation becomes spaces counted in character widths from
// the container's left edge, and gaps between words are one space. Vertical
// gaps with room for more lines become blank lines, which end paragraphs.
// None of this padding is app text. j and k use pixels via Host.Goal.
func New(words []Word) *Text {
	kept := slices.DeleteFunc(slices.Clone(words), func(word Word) bool {
		return strings.TrimSpace(word.Text) == "" || word.Bounds.Empty()
	})

	cell := cellWidth(kept)
	text := &Text{cell: cell}

	var (
		builder strings.Builder
		last    image.Rectangle
	)

	groups := findContainers(kept, cell)
	nodes := buildTree(groups)

	text.tree = make([]Container, len(nodes))
	for index, node := range nodes {
		text.tree[index] = Container{Bounds: node.bounds, Parent: node.parent, node: index}
	}

	for index, leaf := range leavesInOrder(nodes) {
		group := groups[nodes[leaf].group]
		bounds := nodes[leaf].bounds

		if index > 0 {
			text.newline(&builder, image.Rect(last.Max.X, last.Min.Y, last.Max.X+1, last.Max.Y))
			text.starts = append(text.starts, builder.Len())
			text.newline(
				&builder,
				image.Rect(bounds.Min.X, bounds.Min.Y-cell, bounds.Min.X+cell, bounds.Min.Y),
			)
		}

		text.tree[leaf].Start = builder.Len()
		last = text.addBlock(&builder, group, cell)
		text.tree[leaf].End = builder.Len()
		text.containers = append(text.containers, text.tree[leaf])
	}

	// A block spans its children, which are contiguous since leaves are laid
	// out depth first. Children follow their parent, so walk backwards.
	for index := len(nodes) - 1; index >= 0; index-- {
		if children := nodes[index].children; len(children) > 0 {
			text.tree[index].Start = text.tree[children[0]].Start
			text.tree[index].End = text.tree[children[len(children)-1]].End
		}
	}

	text.s = builder.String()
	if len(text.starts) == 0 {
		text.starts = []int{0}
	}

	return text
}

// Edit returns the text with edits applied. Edits are sorted, non
// overlapping offsets in t, as vim.Host's Apply passes them. Inserted runes
// take the box of the character after them. Containers are dropped until the
// next read. Icons move with their bytes, and an icon an edit touches is gone.
func (t *Text) Edit(edits []vim.Edit) *Text {
	out := &Text{words: t.words, cell: t.cell}

	var builder strings.Builder

	// kept are the runs of t the edits leave, with how far each moved.
	type run struct{ from, to, shift int }

	kept := make([]run, 0, len(edits)+1)

	from := 0

	for _, edit := range edits {
		kept = append(kept, run{from, edit.Start, builder.Len() - from})
		builder.WriteString(t.s[from:edit.Start])
		out.boxes = append(out.boxes, t.boxes[from:edit.Start]...)

		box := t.boxAt(edit.Start)
		for range len(edit.Text) {
			out.boxes = append(out.boxes, box)
		}

		builder.WriteString(edit.Text)

		from = edit.End
	}

	kept = append(kept, run{from, len(t.s), builder.Len() - from})
	builder.WriteString(t.s[from:])
	out.boxes = append(out.boxes, t.boxes[from:]...)
	out.s = builder.String()

	for _, start := range t.iconStarts {
		end := start + len(IconGlyph)

		for _, keptRun := range kept {
			if start < keptRun.from || end > keptRun.to {
				continue
			}

			if out.icons == nil {
				out.icons = map[int]bool{}
			}

			out.iconStarts = append(out.iconStarts, start+keptRun.shift)
			for pos := start; pos < end; pos++ {
				out.icons[pos+keptRun.shift] = true
			}

			break
		}
	}

	out.starts = []int{0}
	for offset := range len(out.s) {
		if out.s[offset] == '\n' {
			out.starts = append(out.starts, offset+1)
		}
	}

	return out
}

// AppChars counts grapheme clusters in [start, end) the app actually has,
// since Shift+Right selects one. Leading indent spaces and icons don't count.
func (t *Text) AppChars(start, end int) int {
	end = min(end, len(t.s))
	count := 0

	for char := graphemes.FromString(t.s[start:end]); char.Next(); {
		pos := start + char.Start()

		switch {
		case t.icons[pos]:
		case char.Value() != " ":
			count++
		case !t.leading(pos) && (pos == start || t.s[pos-1] != ' '):
			count += t.appSpaces(pos, end)
		}
	}

	return count
}

// AppStart returns pos, or the line's first real character when pos is in
// the leading padding or icons, since the app has no text for those.
func (t *Text) AppStart(pos int) int {
	if pos < 0 || pos >= len(t.s) {
		return pos
	}

	for at := t.starts[t.LineOf(pos)]; at < pos; at++ {
		if t.s[at] != ' ' && !t.icons[at] {
			return pos
		}
	}

	for pos < len(t.s) && (t.s[pos] == ' ' || t.icons[pos]) {
		pos++
	}

	return pos
}

// AppText returns the app's text for [start, end). Icon glyphs are dropped,
// along with a space the icon leaves doubled or trailing, so spacing stays
// right.
func (t *Text) AppText(start, end int) string {
	end = min(end, len(t.s))

	var builder strings.Builder

	for pos := start; pos < end; pos++ {
		if t.s[pos] == ' ' && !t.icons[pos] && !t.leading(pos) {
			builder.WriteString(strings.Repeat(" ", t.appSpaces(pos, end)))

			for pos+1 < end && t.s[pos+1] == ' ' && !t.icons[pos+1] {
				pos++
			}

			continue
		}

		if !t.icons[pos] {
			builder.WriteByte(t.s[pos])

			continue
		}

		if strings.HasPrefix(t.s[pos:], IconGlyph) {
			pos += len(IconGlyph) - 1

			out := builder.String()
			if pos+1 < end && t.s[pos+1] == ' ' &&
				(out == "" || strings.HasSuffix(out, " ") || strings.HasSuffix(out, "\n")) {
				pos++
			}
		}
	}

	// Layout never ends a line with a space, so a trailing one preceded an
	// icon.
	lines := strings.Split(builder.String(), "\n")
	for index, line := range lines {
		lines[index] = strings.TrimRight(line, " ")
	}

	return strings.Join(lines, "\n")
}

// IconAfter returns the start of the count-th icon after pos, or before it
// when back is true. False when there aren't that many.
func (t *Text) IconAfter(pos, count int, back bool) (int, bool) {
	found := 0

	for index := range t.iconStarts {
		start := t.iconStarts[index]
		if back {
			start = t.iconStarts[len(t.iconStarts)-1-index]
		}

		if (!back && start > pos) || (back && start < pos) {
			found++

			if found == max(count, 1) {
				return start, true
			}
		}
	}

	return 0, false
}

// CellWidth returns the width of one character on screen.
func (t *Text) CellWidth() int { return max(t.cell, 1) }

// Words returns the bounds of every word, in reading order.
func (t *Text) Words() []image.Rectangle { return t.words }

// Containers returns the innermost containers, in reading order.
func (t *Text) Containers() []Container { return t.containers }

// Tree returns every container, including enclosing blocks, root first.
// Container.Parent indexes into it.
func (t *Text) Tree() []Container { return t.tree }

// ContainerAt returns the index of the container holding pos, or false, as
// on the blank line between two.
func (t *Text) ContainerAt(pos int) (int, bool) {
	for index, container := range t.containers {
		if pos >= container.Start && pos < max(container.End, container.Start+1) {
			return index, true
		}
	}

	return 0, false
}

// NearestIn returns the byte of container whose pixels lie closest to
// point.
func (t *Text) NearestIn(container Container, point image.Point) int {
	best, bestDistance := container.Start, -1

	for offset := container.Start; offset < container.End; offset++ {
		box := t.boxes[offset]
		if t.s[offset] == '\n' {
			continue
		}

		dx := max(box.Min.X-point.X, 0, point.X-box.Max.X)
		dy := max(box.Min.Y-point.Y, 0, point.Y-box.Max.Y)

		distance := dx*dx + dy*dy
		if bestDistance < 0 || distance < bestDistance {
			best, bestDistance = offset, distance
		}
	}

	return best
}

// String returns the whole text.
func (t *Text) String() string { return t.s }

// Len returns the text's length in bytes.
func (t *Text) Len() int { return len(t.s) }

// Slice returns the bytes from start to end.
func (t *Text) Slice(start, end int) string { return t.s[start:end] }

// Lines returns how many lines the text has.
func (t *Text) Lines() int { return len(t.starts) }

// LineStart returns the byte offset where line starts.
func (t *Text) LineStart(line int) int { return t.starts[line] }

// LineOf returns the line that holds pos.
func (t *Text) LineOf(pos int) int {
	return sort.Search(len(t.starts), func(line int) bool { return t.starts[line] > pos }) - 1
}

// Box returns the pixels the byte at pos was read from, or false past the
// end of the text.
func (t *Text) Box(pos int) (image.Rectangle, bool) {
	if pos < 0 || pos >= len(t.boxes) {
		return image.Rectangle{}, false
	}

	return t.boxes[pos], true
}

// Point returns the center of the byte at pos, clamped into the text.
func (t *Text) Point(pos int) (image.Point, bool) {
	if len(t.boxes) == 0 {
		return image.Point{}, false
	}

	box, _ := t.Box(min(max(pos, 0), len(t.boxes)-1))

	return box.Min.Add(box.Size().Div(halfDivisor)), true
}

// Nearest returns the byte whose pixels lie closest to point.
func (t *Text) Nearest(point image.Point) int {
	best, bestDistance := 0, -1

	for offset, box := range t.boxes {
		if t.s[offset] == '\n' {
			continue
		}

		dx := max(box.Min.X-point.X, 0, point.X-box.Max.X)
		dy := max(box.Min.Y-point.Y, 0, point.Y-box.Max.Y)

		distance := dx*dx + dy*dy
		if bestDistance < 0 || distance < bestDistance {
			best, bestDistance = offset, distance
		}
	}

	return best
}

// enclosing returns the smallest container strictly larger than start to
// end, so repeating it walks outward. With around, each container extends
// through the blank line to the next one.
func (t *Text) enclosing(start, end int, around bool) (int, int, bool) {
	best, bestStart, bestEnd := -1, 0, 0

	for index, container := range t.tree {
		last := container.End
		if around {
			last = t.Len()

			for _, leaf := range t.containers {
				if leaf.Start >= container.End {
					last = leaf.Start

					break
				}
			}
		}

		if container.Start > start || last < end || (container.Start == start && last == end) {
			continue
		}

		if best < 0 || last-container.Start < bestEnd-bestStart {
			best, bestStart, bestEnd = index, container.Start, last
		}
	}

	return bestStart, bestEnd, best >= 0
}

// leading reports whether pos is in a line's leading padding or icons.
func (t *Text) leading(pos int) bool {
	for at := t.starts[t.LineOf(pos)]; at < pos; at++ {
		if t.s[at] != ' ' && !t.icons[at] {
			return false
		}
	}

	return true
}

// appSpaces is how many spaces the app has for the padding run from pos to
// end, measured as on screen width in characters, at least one. Counting
// layout spaces would overcount when the cell width reads slightly narrow.
func (t *Text) appSpaces(pos, end int) int {
	last := pos
	for last+1 < end && t.s[last+1] == ' ' && !t.icons[last+1] {
		last++
	}

	width := t.boxes[last].Max.X - t.boxes[pos].Min.X

	return max(int(math.Round(float64(width)/float64(max(t.cell, 1)))), 1)
}

// addBlock lays out one container's words as lines and returns the last
// word's box.
func (t *Text) addBlock(builder *strings.Builder, words []Word, cell int) image.Rectangle {
	sort.SliceStable(words, func(a, b int) bool { return centerY(words[a]) < centerY(words[b]) })

	lines := groupLines(words)
	pitch := linePitch(lines)
	left := leftEdge(words)

	for index, line := range lines {
		sort.SliceStable(
			line,
			func(a, b int) bool { return line[a].Bounds.Min.X < line[b].Bounds.Min.X },
		)

		if index > 0 {
			t.breakLine(builder, lines[index-1], line, left, cell, pitch)
		}

		t.starts = append(t.starts, builder.Len())
		t.addLine(builder, line, left, cell)
	}

	last := lines[len(lines)-1]

	return last[len(last)-1].Bounds
}

// breakLine ends prev and adds blank lines for the gap to next at pitch.
func (t *Text) breakLine(builder *strings.Builder, prev, next []Word, left, cell, pitch int) {
	last := prev[len(prev)-1].Bounds
	t.newline(builder, image.Rect(last.Max.X, last.Min.Y, last.Max.X+1, last.Max.Y))

	top, prevTop := lineTop(next), lineTop(prev)

	for blank := range blankLines(top-prevTop, pitch) {
		y := prevTop + (blank+1)*pitch

		t.starts = append(t.starts, builder.Len())
		t.newline(
			builder,
			image.Rect(left, y, left+cell, y+pitch*blankLineNumerator/blankLineDenominator),
		)
	}
}

// addLine writes a line's words. The first is indented by spaces that split
// the indent's screen width. Later words follow one space whose box spans
// the whole gap, so h and l cross it in one step.
func (t *Text) addLine(builder *strings.Builder, line []Word, left, cell int) {
	from := left

	for index, word := range line {
		pad := 1
		if index == 0 {
			pad = max(int(math.Round(float64(word.Bounds.Min.X-left)/float64(cell))), 0)
		}

		gap := max(word.Bounds.Min.X-from, pad)

		for space := range pad {
			start, end := from+gap*space/pad, from+gap*(space+1)/pad

			builder.WriteByte(' ')

			t.boxes = append(
				t.boxes,
				image.Rect(start, word.Bounds.Min.Y, max(end, start+1), word.Bounds.Max.Y),
			)
		}

		from = word.Bounds.Max.X

		t.addWord(builder, word)
		t.words = append(t.words, word.Bounds)
	}
}

// newline writes a line break with the box it shows at.
func (t *Text) newline(builder *strings.Builder, box image.Rectangle) {
	builder.WriteByte('\n')

	t.boxes = append(t.boxes, box)
}

// addWord writes word with each character's read box, or its share of the
// word's width.
func (t *Text) addWord(builder *strings.Builder, word Word) {
	if word.icon {
		if t.icons == nil {
			t.icons = map[int]bool{}
		}

		t.iconStarts = append(t.iconStarts, builder.Len())

		for offset := range len(word.Text) {
			t.icons[builder.Len()+offset] = true
		}
	}

	text := strings.Join(strings.Fields(word.Text), " ")
	chars := Characters(text)

	boxes := word.Boxes
	if len(boxes) != len(chars) || text != word.Text {
		boxes = shares(word.Bounds, chars)
	}

	for index, char := range chars {
		for range len(char) {
			t.boxes = append(t.boxes, boxes[index])
		}

		builder.WriteString(char)
	}
}

// boxAt is the box of the byte at pos, or of the last byte past the end.
func (t *Text) boxAt(pos int) image.Rectangle {
	if len(t.boxes) == 0 {
		return image.Rectangle{}
	}

	return t.boxes[min(max(pos, 0), len(t.boxes)-1)]
}

// groupLines puts words sorted top to bottom into lines.
func groupLines(words []Word) [][]Word {
	var lines [][]Word

	for _, word := range words {
		if count := len(lines); count > 0 && sameLine(lines[count-1], word) {
			lines[count-1] = append(lines[count-1], word)

			continue
		}

		lines = append(lines, []Word{word})
	}

	return lines
}

// leftEdge is the leftmost word's left edge, or zero with no words.
func leftEdge(words []Word) int {
	if len(words) == 0 {
		return 0
	}

	left := words[0].Bounds.Min.X
	for _, word := range words {
		left = min(left, word.Bounds.Min.X)
	}

	return left
}

// cellWidth is one character's width, the median advance between read
// character boxes, or else the median word width per cell. Icons are skipped.
func cellWidth(words []Word) int {
	var samples []int

	for _, word := range words {
		if word.icon {
			continue
		}

		chars := Characters(word.Text)

		if len(word.Boxes) > 1 && len(word.Boxes) == len(chars) {
			for index := 1; index < len(chars); index++ {
				advance := word.Boxes[index].Min.X - word.Boxes[index-1].Min.X
				if advance > 0 {
					samples = append(samples, max(advance/cellsOf(chars[index-1]), 1))
				}
			}

			continue
		}

		if cells := displaywidth.String(word.Text); cells > 0 {
			samples = append(samples, max(word.Bounds.Dx()/cells, 1))
		}
	}

	if len(samples) == 0 {
		return 1
	}

	slices.Sort(samples)

	return max(samples[len(samples)/halfDivisor], 1)
}

// linePitch is the smallest top to top distance between consecutive lines
// that's at least the median line height, or that height when none is.
func linePitch(lines [][]Word) int {
	heights := make([]int, 0, len(lines))

	for _, line := range lines {
		heights = append(heights, lineBottom(line)-lineTop(line))
	}

	if len(heights) == 0 {
		return 1
	}

	slices.Sort(heights)
	height := max(heights[len(heights)/halfDivisor], 1)
	pitch := 0

	for index := 1; index < len(lines); index++ {
		distance := lineTop(lines[index]) - lineTop(lines[index-1])
		if distance >= height && (pitch == 0 || distance < pitch) {
			pitch = distance
		}
	}

	if pitch == 0 {
		return height
	}

	return pitch
}

// blankLines is how many blank lines a gap of dy between two lines' tops
// leaves room for at pitch.
func blankLines(dy, pitch int) int {
	return min(max(int(math.Round(float64(dy)/float64(pitch)))-1, 0), maxBlankLines)
}

func lineTop(line []Word) int {
	top := line[0].Bounds.Min.Y
	for _, word := range line[1:] {
		top = min(top, word.Bounds.Min.Y)
	}

	return top
}

func lineBottom(line []Word) int {
	bottom := line[0].Bounds.Max.Y
	for _, word := range line[1:] {
		bottom = max(bottom, word.Bounds.Max.Y)
	}

	return bottom
}

func centerY(word Word) int { return (word.Bounds.Min.Y + word.Bounds.Max.Y) / halfDivisor }

// sameLine reports whether word's vertical center falls inside the line's
// span.
func sameLine(line []Word, word Word) bool {
	center := centerY(word)

	return center >= lineTop(line) && center < lineBottom(line)
}
