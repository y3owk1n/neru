package element

import (
	"cmp"
	"image"
	"slices"

	"github.com/y3owk1n/neru/v2/internal/domain"
)

// Off-axis weights for Toward, from the CSS Spatial Navigation draft. Drift
// costs more on a horizontal move, since that moves along a row.
const (
	horizontalDriftWeight = 30
	verticalDriftWeight   = 2
)

// Bounds on Nearest's vertical distance weight. At least 1 so a tall region
// doesn't favor the row above. At most 3 so a sidebar icon just above still
// beats a button far along the row.
const (
	minVerticalWeight = 1
	maxVerticalWeight = 3
)

// Target is a snap result. It holds the element and the center of the part of
// it inside the search region.
type Target struct {
	Element *Element
	Point   image.Point
}

// candidate is an element as a snap weighs it, clipped to the search region.
type candidate struct {
	elem *Element
	rect image.Rectangle
}

// Nearest picks the element a snap from origin moves to, among the elements
// overlapping region. Reports false when none overlaps.
//
// Elements are clipped to region. A container (row, list) wins only when
// nothing smaller is there, or it would always win at the cell center. An
// element containing origin wins, smallest first. Otherwise the closest wins,
// then the smaller. Vertical distance is weighted by region width over height
// (see verticalWeight), so the same row beats a slightly nearer next row.
func Nearest(elements []*Element, origin image.Point, region image.Rectangle) (Target, bool) {
	candidates := clipCandidates(elements, region)
	weight := verticalWeight(region)

	type rank struct {
		covered int
		dist    float64
		area    int
	}

	ranks := make([]rank, len(candidates))
	for idx, cand := range candidates {
		covered := 1
		if origin.In(cand.rect) {
			covered = 0
		}

		ranks[idx] = rank{
			covered,
			weightedDistanceSquared(origin, cand.rect, weight),
			area(cand.rect),
		}
	}

	return firstHoldingNothing(candidates, candidates, func(a, b int) int {
		return cmp.Or(
			cmp.Compare(ranks[a].covered, ranks[b].covered),
			cmp.Compare(ranks[a].dist, ranks[b].dist),
			cmp.Compare(ranks[a].area, ranks[b].area),
		)
	})
}

// Toward picks the element a snap from origin steps to in dir, among the
// elements overlapping region. Reports false when nothing lies that way.
//
// The step starts from stepStart. Candidates have their center past its
// leading edge and don't contain origin. Containers lose to anything smaller,
// as in Nearest. Lowest stepCost wins, then the closer center across the
// axis, then the smaller.
func Toward(
	elements []*Element,
	origin image.Point,
	region image.Rectangle,
	dir domain.Direction,
) (Target, bool) {
	all := clipCandidates(elements, region)
	from := stepStart(all, origin)

	type rank struct{ score, skew, area int }

	var (
		steps []candidate
		ranks []rank
	)

	for _, cand := range all {
		if origin.In(cand.rect) || !beyond(cand.rect, from, dir) {
			continue
		}

		score, skew := stepCost(cand.rect, from, dir)
		steps = append(steps, cand)
		ranks = append(ranks, rank{score, skew, area(cand.rect)})
	}

	return firstHoldingNothing(steps, all, func(a, b int) int {
		return cmp.Or(
			cmp.Compare(ranks[a].score, ranks[b].score),
			cmp.Compare(ranks[a].skew, ranks[b].skew),
			cmp.Compare(ranks[a].area, ranks[b].area),
		)
	})
}

// stepStart is the smallest element containing origin that holds no other,
// or a one-pixel box at origin when there is none.
func stepStart(candidates []candidate, origin image.Point) image.Rectangle {
	var under []candidate

	for _, cand := range candidates {
		if origin.In(cand.rect) {
			under = append(under, cand)
		}
	}

	slices.SortStableFunc(under, func(a, b candidate) int {
		return cmp.Compare(area(a.rect), area(b.rect))
	})

	for _, cand := range under {
		if !holdsAnother(cand, candidates) {
			return cand.rect
		}
	}

	return image.Rectangle{Min: origin, Max: origin.Add(image.Pt(1, 1))}
}

// firstHoldingNothing sorts ranked by compare (indices into ranked) and
// returns the best one holding none of all, or the best one if all hold
// something. Checks holding in rank order, so a busy page skips most checks.
func firstHoldingNothing(
	ranked []candidate,
	all []candidate,
	compare func(a, b int) int,
) (Target, bool) {
	if len(ranked) == 0 {
		return Target{}, false
	}

	order := make([]int, len(ranked))
	for idx := range order {
		order[idx] = idx
	}

	slices.SortStableFunc(order, compare)

	for _, idx := range order {
		if !holdsAnother(ranked[idx], all) {
			return targetOf(ranked[idx]), true
		}
	}

	return targetOf(ranked[order[0]]), true
}

// holdsAnother reports whether another candidate lies inside cand. Of two with
// equal bounds (a row and its only cell), the later one holds the earlier.
func holdsAnother(cand candidate, all []candidate) bool {
	beforeCand := true

	for _, other := range all {
		if other.elem == cand.elem {
			beforeCand = false

			continue
		}

		if !other.rect.In(cand.rect) {
			continue
		}

		if other.rect != cand.rect || beforeCand {
			return true
		}
	}

	return false
}

func targetOf(cand candidate) Target {
	return Target{Element: cand.elem, Point: center(cand.rect)}
}

// clipCandidates clips each element to region and drops the ones outside it.
func clipCandidates(elements []*Element, region image.Rectangle) []candidate {
	candidates := make([]candidate, 0, len(elements))

	for _, elem := range elements {
		clipped := elem.Bounds().Intersect(region)
		if !clipped.Empty() {
			candidates = append(candidates, candidate{elem: elem, rect: clipped})
		}
	}

	return candidates
}

// beyond reports whether candidate's center lies past from's leading edge in
// dir.
func beyond(candidate, from image.Rectangle, dir domain.Direction) bool {
	mid := center(candidate)

	switch dir {
	case domain.DirectionRight:
		return mid.X >= from.Max.X
	case domain.DirectionLeft:
		return mid.X < from.Min.X
	case domain.DirectionDown:
		return mid.Y >= from.Max.Y
	case domain.DirectionUp:
		return mid.Y < from.Min.Y
	default:
		return false
	}
}

// stepCost scores stepping to candidate in dir. Returns the gap along
// dir plus the weighted gap across it, and the center offset across it as a
// tiebreak.
func stepCost(candidate, from image.Rectangle, dir domain.Direction) (int, int) {
	fromMid, candMid := center(from), center(candidate)

	switch dir {
	case domain.DirectionRight, domain.DirectionLeft:
		along := max(candidate.Min.X-from.Max.X, from.Min.X-candidate.Max.X, 0)
		across := max(candidate.Min.Y-from.Max.Y, from.Min.Y-candidate.Max.Y, 0)

		return along + horizontalDriftWeight*across, abs(candMid.Y - fromMid.Y)
	case domain.DirectionUp, domain.DirectionDown:
		along := max(candidate.Min.Y-from.Max.Y, from.Min.Y-candidate.Max.Y, 0)
		across := max(candidate.Min.X-from.Max.X, from.Min.X-candidate.Max.X, 0)

		return along + verticalDriftWeight*across, abs(candMid.X - fromMid.X)
	default:
		return 0, 0
	}
}

// verticalWeight is region's width over height, clamped to the bounds above.
func verticalWeight(region image.Rectangle) float64 {
	return min(max(float64(region.Dx())/float64(region.Dy()), minVerticalWeight), maxVerticalWeight)
}

// weightedDistanceSquared is the squared distance from point to rect, with
// the vertical part scaled by weight. Zero when rect contains point.
func weightedDistanceSquared(point image.Point, rect image.Rectangle, weight float64) float64 {
	dx := float64(max(rect.Min.X-point.X, 0, point.X-(rect.Max.X-1)))
	dy := weight * float64(max(rect.Min.Y-point.Y, 0, point.Y-(rect.Max.Y-1)))

	return dx*dx + dy*dy
}

func center(rect image.Rectangle) image.Point {
	return image.Point{X: rect.Min.X + rect.Dx()/2, Y: rect.Min.Y + rect.Dy()/2}
}

func area(rect image.Rectangle) int {
	return rect.Dx() * rect.Dy()
}

func abs(value int) int {
	return max(value, -value)
}
