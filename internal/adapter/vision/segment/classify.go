package segment

import (
	"image"
	"math"

	"github.com/y3owk1n/neru/v2/internal/domain"
)

// Size rules in logical pixels. They describe desktop UI and aren't tuning
// knobs. Each was checked against light and dark scenes with known targets.
const (
	// maxControlHeight is the tallest single control. Taller is a card or
	// panel whose children are the targets.
	maxControlHeight = 64
	// maxTargetWidth is the widest target. Anything wider is layout.
	maxTargetWidth = 650
	// maxPictureSide bounds a picture that is one target (avatar, thumbnail).
	// Bigger pictures are content.
	maxPictureSide = 5 * maxControlHeight
	// minPictureSide and pictureFill describe a picture. Text leaves a third
	// of its box empty or more.
	minPictureSide = 16
	pictureFill    = 0.85
	// minFrameSide is the smallest box that can be a frame. Smaller is a glyph.
	minFrameSide = 10
	// frameCover is the least share of each side a frame's ink must cover.
	frameCover = 0.7
	// lineArtFill is the ink density under which a big blob is crossing rules,
	// such as a table grid.
	lineArtFill = 0.1
	// lineLength and lineThickness describe a separator.
	lineLength    = 12
	lineThickness = 2
	// minTargetArea is the smallest target area. Smaller blobs are specks.
	minTargetArea = 12
	// markGap is how far a dot, accent or underline may sit from its glyph.
	markGap = 2
	// wordGap is the widest gap between glyphs of one label, in glyph heights,
	// and phraseGap the same when words join into phrases.
	wordGap   = 0.4
	phraseGap = 0.6
	// iconSide is the smallest height at which a label reads as an icon.
	// Controls targets keep only icon labels.
	iconSide = 12
	// inkCos is the least cosine between two glyphs' ink directions that
	// counts as one color.
	inkCos = 0.97
	// inkRatio is the least ratio of two glyphs' ink lengths that counts as
	// one color. It tells white text from gray.
	inkRatio = 0.5
	// bgMatch is the largest background difference between glyphs of one label.
	bgMatch = 40
	// smallGlyph is the height under which ink is too antialiased to compare.
	// smallCount is the ink count under which a glyph is a mark.
	smallGlyph = 6
	smallCount = 12
	// shellChild makes a holder a shell when a child is at least
	// 1/shellChild of its height, frame or not.
	shellChild = 4
	// coincidentSlack and coincidentShare bound how far apart nested centers
	// can be and still count as one target: a few pixels, or a fifth of the
	// outer target's shorter side.
	coincidentSlack = 3
	coincidentShare = 5
	// gridCell is the bucket size of the spatial index, in frame pixels.
	gridCell = 32
)

// limits are the size rules in frame pixels, and what is hinted.
type limits struct {
	maxControlHeight, maxTargetWidth, maxPictureSide, minPictureSide int
	minFrameSide, lineLength, lineThickness, minTargetArea, markGap  int
	smallGlyph, iconSide                                             int
	// labelGap is the widest gap within a label, in glyph heights. phrases
	// joins words into phrases. textOnlyIcons removes all labels except icons.
	labelGap      float64
	phrases       bool
	textOnlyIcons bool
}

//nolint:varnamelen // blob indices and box sides read as the geometry writes them
func newLimits(scale float64, targets string) limits {
	px := func(v float64) int { return max(int(math.Round(v*scale)), 1) }

	return limits{
		labelGap:         wordGap,
		phrases:          targets == domain.SegmentTargetsPhrases,
		textOnlyIcons:    targets == domain.SegmentTargetsControls,
		iconSide:         px(iconSide),
		maxControlHeight: px(maxControlHeight),
		maxTargetWidth:   px(maxTargetWidth),
		maxPictureSide:   px(maxPictureSide),
		minPictureSide:   px(minPictureSide),
		minFrameSide:     px(minFrameSide),
		lineLength:       px(lineLength),
		lineThickness:    px(lineThickness),
		minTargetArea:    max(int(math.Round(minTargetArea*scale*scale)), 1),
		markGap:          px(markGap),
		smallGlyph:       px(smallGlyph),
	}
}

type kind uint8

const (
	glyph kind = iota
	line
	picture
	control
	container
)

// classify sorts blobs by kind, groups glyphs into labels, and returns
// controls, small pictures and labels in frame pixels. Anything inside a
// control or picture gets no separate target.
//
//nolint:varnamelen // blob indices and box sides read as the geometry writes them
func classify(blobs []blob, lim limits) []image.Rectangle {
	kinds := make([]kind, len(blobs))

	for i := range blobs {
		b := &blobs[i]
		w, h := b.width(), b.height()

		switch {
		case (h <= lim.lineThickness && w >= lim.lineLength) ||
			(w <= lim.lineThickness && h >= lim.lineLength):
			kinds[i] = line
		case max(w, h) >= 3*lim.lineLength && !isFrame(b, lim) &&
			float64(b.count) < lineArtFill*float64(w*h):
			kinds[i] = line
		case w >= lim.minPictureSide && h >= lim.minPictureSide &&
			float64(b.count) >= pictureFill*float64(w*h):
			kinds[i] = picture
		}
	}

	holder := holders(blobs, kinds)

	// A shell is a frame or an outline around a real-sized child (a round key,
	// an icon tile). Control-sized shells are controls, bigger ones containers.
	// A blob holding only a mark stays a glyph.
	for i, j := range holder {
		if j < 0 || kinds[j] != glyph {
			continue
		}

		child, shell := &blobs[i], &blobs[j]

		substantial := child.count > smallCount && child.height()*shellChild >= shell.height()
		if !substantial && !isFrame(shell, lim) {
			continue
		}

		kinds[j] = container
		if fits(shell, lim) {
			kinds[j] = control
		}
	}

	// scope is the nearest enclosing frame or picture. Glyphs group only
	// within one scope.
	scope := make([]int, len(blobs))
	for i := range blobs {
		j := holder[i]
		for j >= 0 && kinds[j] == glyph && !isFrame(&blobs[j], lim) {
			j = holder[j]
		}

		scope[i] = j
	}

	inPicture := func(i int) bool {
		for j := scope[i]; j >= 0; j = scope[j] {
			if kinds[j] == picture {
				return true
			}
		}

		return false
	}

	glyphs := make([]bool, len(blobs))
	for i := range blobs {
		glyphs[i] = kinds[i] == glyph && !isFrame(&blobs[i], lim) && fits(&blobs[i], lim) &&
			!inPicture(i)
	}

	dropSeparators(blobs, glyphs, lim)

	label := groupLabels(blobs, glyphs, scope, lim)

	if lim.phrases {
		wide := lim
		wide.labelGap = phraseGap
		label = joinPhrases(blobs, glyphs, label, groupLabels(blobs, glyphs, scope, wide), lim)
	}

	// A control holding two or more things (segmented control, tab strip) is a
	// container. One caption ("Save changes") counts as one thing, as does each
	// inner frame.
	wordBoxes := map[int]map[int]image.Rectangle{}
	frameParts := map[int]int{}

	for i := range blobs {
		j := scope[i]
		if j < 0 || kinds[j] != control || kinds[i] == line {
			continue
		}

		if !glyphs[i] {
			frameParts[j]++

			continue
		}

		if wordBoxes[j] == nil {
			wordBoxes[j] = map[int]image.Rectangle{}
		}

		if box, ok := wordBoxes[j][label[i]]; ok {
			wordBoxes[j][label[i]] = box.Union(blobs[i].rect())
		} else {
			wordBoxes[j][label[i]] = blobs[i].rect()
		}
	}

	for j := range blobs {
		if kinds[j] == control &&
			frameParts[j]+captions(wordBoxes[j]) >= 2 {
			kinds[j] = container
		}
	}

	absorbed := func(i int) bool {
		for j := scope[i]; j >= 0; j = scope[j] {
			if kinds[j] == control || kinds[j] == picture {
				return true
			}
		}

		return false
	}

	targets := make([]image.Rectangle, 0, len(blobs)/4) //nolint:mnd // a first guess
	boxes := map[int]image.Rectangle{}

	for i := range blobs {
		b := &blobs[i]
		if absorbed(i) {
			continue
		}

		switch {
		case glyphs[i]:
			if box, ok := boxes[label[i]]; ok {
				boxes[label[i]] = box.Union(b.rect())
			} else {
				boxes[label[i]] = b.rect()
			}
		case kinds[i] == control,
			kinds[i] == glyph && isFrame(b, lim) && fits(b, lim),
			kinds[i] == picture && b.height() <= lim.maxPictureSide && b.width() <= lim.maxPictureSide:
			targets = append(targets, b.rect())
		}
	}

	for _, box := range boxes {
		if box.Dx()*box.Dy() < lim.minTargetArea || box.Dx() > lim.maxTargetWidth {
			continue
		}

		// Controls targets keep icons and drop text. Icons are tall enough and
		// roughly square.
		if lim.textOnlyIcons && (box.Dy() < lim.iconSide || box.Dx() > 2*box.Dy()) {
			continue
		}

		targets = append(targets, box)
	}

	return dropCoincident(targets)
}

// dropCoincident drops a target inside another with nearly the same center,
// such as a ring and its glyph. The outer one keeps the hint.
//
//nolint:varnamelen // target indices read as the geometry writes them
func dropCoincident(targets []image.Rectangle) []image.Rectangle {
	center := func(r image.Rectangle) image.Point {
		return image.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2) //nolint:mnd // the midpoint
	}

	cells := map[image.Point][]int{}
	for i, t := range targets {
		c := center(t)
		key := image.Pt(c.X/gridCell, c.Y/gridCell)
		cells[key] = append(cells[key], i)
	}

	dropped := make([]bool, len(targets))

	for i, outer := range targets {
		oc := center(outer)
		slack := max(coincidentSlack, min(outer.Dx(), outer.Dy())/coincidentShare)

		for cy := (oc.Y - slack) / gridCell; cy <= (oc.Y+slack)/gridCell; cy++ {
			for cx := (oc.X - slack) / gridCell; cx <= (oc.X+slack)/gridCell; cx++ {
				for _, j := range cells[image.Pt(cx, cy)] {
					inner := targets[j]
					if j == i || dropped[j] || inner == outer || !inner.In(outer) {
						continue
					}

					ic := center(inner)
					if abs(ic.X-oc.X) <= slack && abs(ic.Y-oc.Y) <= slack {
						dropped[j] = true
					}
				}
			}
		}
	}

	kept := targets[:0]
	for i, t := range targets {
		if !dropped[i] {
			kept = append(kept, t)
		}
	}

	return kept
}

// captions counts the captions a control's words make. Words on one line
// with a gap up to half their height (about a space) are one caption. Tabs
// and bar links sit further apart.
//
//nolint:varnamelen // word indices read as the geometry writes them
func captions(words map[int]image.Rectangle) int {
	boxes := make([]image.Rectangle, 0, len(words))
	for _, box := range words {
		boxes = append(boxes, box)
	}

	parent := make([]int, len(boxes))
	for i := range parent {
		parent[i] = i
	}

	find := func(a int) int {
		for parent[a] != a {
			a = parent[a]
		}

		return a
	}

	for i, a := range boxes {
		for j := i + 1; j < len(boxes); j++ {
			b := boxes[j]
			overlap := min(a.Max.Y, b.Max.Y) - max(a.Min.Y, b.Min.Y)
			gap := max(a.Min.X, b.Min.X) - min(a.Max.X, b.Max.X)

			if overlap*2 >= min(a.Dy(), b.Dy()) && gap*2 <= max(a.Dy(), b.Dy()) {
				parent[find(j)] = find(i)
			}
		}
	}

	count := 0

	for i := range boxes {
		if find(i) == i {
			count++
		}
	}

	return count
}

// fits reports whether a blob is small enough to be one target.
func fits(b *blob, lim limits) bool {
	return b.height() <= lim.maxControlHeight && b.width() <= lim.maxTargetWidth
}

// isFrame reports a closed outline, with ink covering at least frameCover of
// every side. Words fail at the top, where only ascenders reach.
//
//nolint:varnamelen // blob indices and box sides read as the geometry writes them
func isFrame(b *blob, lim limits) bool {
	w, h := b.width(), b.height()
	if w < lim.minFrameSide || h < lim.minFrameSide {
		return false
	}

	covered := func(ink, length int) bool { return float64(ink) >= frameCover*float64(length) }

	return covered(max(b.top[0], b.top[1]), w) && covered(max(b.bottom[0], b.bottom[1]), w) &&
		covered(b.leftRows, h) && covered(b.rightRows, h)
}

// holders returns, for each blob, the smallest other blob whose box strictly
// encloses it, or -1. Lines hold nothing.
//
//nolint:varnamelen // blob indices and box sides read as the geometry writes them
func holders(blobs []blob, kinds []kind) []int {
	index := newGrid(blobs, func(*blob) int { return 0 })
	holder := make([]int, len(blobs))

	for i := range blobs {
		b := &blobs[i]
		holder[i] = -1
		best := math.MaxInt
		ownArea := b.width() * b.height()

		for _, j := range index.at(b.centerX(), b.centerY()) {
			o := &blobs[j]
			if int(j) == i || kinds[j] == line || !o.encloses(b) {
				continue
			}

			if area := o.width() * o.height(); area > ownArea && area < best {
				best, holder[i] = area, int(j)
			}
		}
	}

	return holder
}

// dropSeparators unmarks thin vertical strokes standing between two words,
// like the "|" in "hide | 93 comments", so they don't join labels. Strokes
// inside a word ("l", "I", "1") or with no word on one side stay glyphs.
//
//nolint:varnamelen // blob indices and box sides read as the geometry writes them
func dropSeparators(blobs []blob, glyphs []bool, lim limits) {
	index := newGrid(blobs, func(*blob) int { return lim.markGap + 1 })

	for i := range blobs {
		b := &blobs[i]
		if !glyphs[i] || b.width() > lim.lineThickness+1 ||
			b.height() < lim.smallGlyph+lim.markGap {
			continue
		}

		// Words on both sides within the stroke's own height, none touching.
		reach := b.height()
		touching, left, right := false, false, false

		index.each(b.minX-reach, b.minY, b.maxX+reach, b.maxY, func(j int32) {
			o := &blobs[j]
			if int(j) == i || !glyphs[j] || o.maxY < b.minY || o.minY > b.maxY {
				return
			}

			gap := max(o.minX, b.minX) - min(o.maxX, b.maxX) - 1

			switch {
			case gap <= lim.markGap:
				touching = true
			case gap <= reach && o.maxX < b.minX:
				left = true
			case gap <= reach && o.minX > b.maxX:
				right = true
			}
		})

		if !touching && left && right {
			glyphs[i] = false
		}
	}
}

// groupLabels unions glyphs in one scope that read as one label. Each blob's
// label is the index of one member of its group.
//
//nolint:varnamelen // blob indices and box sides read as the geometry writes them
func groupLabels(blobs []blob, glyphs []bool, scope []int, lim limits) []int {
	parent := make([]int32, len(blobs))
	for i := range parent {
		parent[i] = int32(i)
	}

	find := func(a int32) int32 {
		for parent[a] != a {
			parent[a] = parent[parent[a]]
			a = parent[a]
		}

		return a
	}

	reach := func(b *blob) int { return int(lim.labelGap*float64(b.height())) + lim.markGap }
	index := newGrid(blobs, reach)

	for i := range blobs {
		if !glyphs[i] {
			continue
		}

		a := &blobs[i]
		pad := reach(a)

		index.each(a.minX-pad, a.minY-pad, a.maxX+pad, a.maxY+pad, func(j int32) {
			if int(j) <= i || !glyphs[j] || scope[j] != scope[i] || find(int32(i)) == find(j) {
				return
			}

			if sameLabel(a, &blobs[j], lim) {
				parent[find(j)] = find(int32(i))
			}
		})
	}

	label := make([]int, len(blobs))
	for i := range label {
		label[i] = int(find(int32(i)))
	}

	return label
}

// joinPhrases relabels each glyph with its phrase unless the phrase is wider
// than maxTargetWidth. Then, as for a line of body text, glyphs keep their
// words. Phrases are whole words, so labels never collide.
//
//nolint:varnamelen // blob indices read as the geometry writes them
func joinPhrases(blobs []blob, glyphs []bool, words, phrases []int, lim limits) []int {
	type span struct{ minX, maxX int }

	spans := map[int]span{}

	for i := range blobs {
		if !glyphs[i] {
			continue
		}

		s, ok := spans[phrases[i]]
		if !ok {
			s = span{blobs[i].minX, blobs[i].maxX}
		}

		spans[phrases[i]] = span{min(s.minX, blobs[i].minX), max(s.maxX, blobs[i].maxX)}
	}

	for i := range blobs {
		if s := spans[phrases[i]]; glyphs[i] && s.maxX-s.minX+1 <= lim.maxTargetWidth {
			words[i] = phrases[i]
		}
	}

	return words
}

// sameLabel reports whether two glyphs read as one label. That is a mark
// (dot, accent, underline) on a glyph, or same-line neighbors within labelGap
// in the same ink and background. Enclosing blobs never group.
//
//nolint:varnamelen // blob indices and box sides read as the geometry writes them
func sameLabel(a, b *blob, lim limits) bool {
	if a.encloses(b) || b.encloses(a) {
		return false
	}

	gapX := max(a.minX, b.minX) - min(a.maxX, b.maxX) - 1
	gapY := max(a.minY, b.minY) - min(a.maxY, b.maxY) - 1
	lo, hi := min(a.height(), b.height()), max(a.height(), b.height())

	mark := min(a.count, b.count) <= smallCount || lo <= lim.lineThickness+1 || lo*3 <= hi
	if gapX < 0 && gapY <= lim.markGap && mark {
		return true
	}

	// Same line: overlapping by at least half the shorter height.
	if gapY >= 0 || -gapY*2 < lo {
		return false
	}

	// Boxes start one pixel early (see rect), so the ink gap is one wider and
	// the ink one shorter than the boxes.
	inkGap, inkHeight := gapX+1, hi-1
	if float64(inkGap) > max(lim.labelGap*float64(inkHeight), float64(lim.markGap)) ||
		distance(a.bg, b.bg) > bgMatch {
		return false
	}

	return lo < lim.smallGlyph || sameInk(a, b)
}

// sameInk compares the direction of each glyph's ink from its background.
// Antialiasing changes the vector's length but not its direction. Neutral inks
// share a direction, and bigger glyphs must also match length to tell white
// from gray.
//
//nolint:varnamelen // blob indices and box sides read as the geometry writes them
func sameInk(a, b *blob) bool {
	var dot, na, nb float64

	for k := range a.ink {
		va, vb := float64(a.ink[k]-a.bg[k]), float64(b.ink[k]-b.bg[k])
		dot += va * vb
		na += va * va
		nb += vb * vb
	}

	if dot <= 0 || dot*dot < inkCos*inkCos*na*nb {
		return false
	}

	if a.count > smallCount && b.count > smallCount {
		return min(na, nb) >= inkRatio*inkRatio*max(na, nb)
	}

	return true
}

// grid buckets blob indices by the gridCell squares their padded boxes cover.
// Cell c's blobs are items[start[c]:start[c+1]], in blob order.
type grid struct {
	cols, rows int
	start      []int32
	items      []int32
}

//nolint:varnamelen // blob indices and box sides read as the geometry writes them
func newGrid(blobs []blob, pad func(*blob) int) *grid {
	maxX, maxY := 0, 0
	for i := range blobs {
		maxX, maxY = max(maxX, blobs[i].maxX), max(maxY, blobs[i].maxY)
	}

	g := &grid{cols: maxX/gridCell + 1, rows: maxY/gridCell + 1}
	g.start = make([]int32, g.cols*g.rows+1)

	// Count per cell, prefix-sum into starts, then place.
	for i := range blobs {
		x0, y0, x1, y1 := g.padded(&blobs[i], pad)
		for cy := y0; cy <= y1; cy++ {
			for cx := x0; cx <= x1; cx++ {
				g.start[cy*g.cols+cx+1]++
			}
		}
	}

	for c := 1; c < len(g.start); c++ {
		g.start[c] += g.start[c-1]
	}

	g.items = make([]int32, g.start[len(g.start)-1])
	next := make([]int32, len(g.start)-1)
	copy(next, g.start)

	for i := range blobs {
		x0, y0, x1, y1 := g.padded(&blobs[i], pad)
		for cy := y0; cy <= y1; cy++ {
			for cx := x0; cx <= x1; cx++ {
				c := cy*g.cols + cx
				g.items[next[c]] = int32(i)
				next[c]++
			}
		}
	}

	return g
}

// padded returns the cell span of a blob's box grown by pad on each side.
func (g *grid) padded(b *blob, pad func(*blob) int) (int, int, int, int) {
	p := pad(b)

	return g.span(b.minX-p, b.minY-p, b.maxX+p, b.maxY+p)
}

// cell returns the blobs bucketed in one cell.
func (g *grid) cell(c int) []int32 {
	return g.items[g.start[c]:g.start[c+1]]
}

// span returns the first and last column and row under a pixel box.
func (g *grid) span(minX, minY, maxX, maxY int) (int, int, int, int) {
	clamp := func(v, n int) int { return min(max(v/gridCell, 0), n-1) }

	return clamp(max(minX, 0), g.cols), clamp(max(minY, 0), g.rows),
		clamp(max(maxX, 0), g.cols), clamp(max(maxY, 0), g.rows)
}

// at returns the blobs bucketed in the cell holding a pixel.
func (g *grid) at(x, y int) []int32 {
	x0, y0, _, _ := g.span(x, y, x, y)

	return g.cell(y0*g.cols + x0)
}

// each calls fn for each blob in the cells under a pixel box. A blob can
// repeat once per cell, so fn must tolerate repeats.
func (g *grid) each(minX, minY, maxX, maxY int, fn func(int32)) {
	x0, y0, x1, y1 := g.span(minX, minY, maxX, maxY)
	for cy := y0; cy <= y1; cy++ {
		for cx := x0; cx <= x1; cx++ {
			for _, j := range g.cell(cy*g.cols + cx) {
				fn(j)
			}
		}
	}
}
