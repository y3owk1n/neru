package screentext

import (
	"image"
	"slices"
)

const (
	// sameLevelGapPercent is the minimum gap, as a percent of the widest gap
	// across a block, to split at the same level. Narrower gaps split the
	// parts later, so a distant footer is a sibling of a column and the
	// column's sections are its children.
	sameLevelGapPercent = 60
	// percent is the scale sameLevelGapPercent is on.
	percent = 100
)

// treeNode is a leaf holding a word group, or a block of child nodes.
type treeNode struct {
	parent   int
	group    int // the group a leaf holds, or -1 for a block
	children []int
	bounds   image.Rectangle
}

// buildTree arranges groups into a tree, root first. It recursively cuts at
// the widest gaps running fully across, horizontally or vertically, until a
// part is one group or has no such gap. Then its groups become children in
// reading order.
func buildTree(groups [][]Word) []treeNode {
	bounds := make([]image.Rectangle, len(groups))
	all := make([]int, len(groups))

	for index, group := range groups {
		bounds[index] = boundsOf(group)
		all[index] = index
	}

	var nodes []treeNode

	var build func(members []int, parent int) int

	build = func(members []int, parent int) int {
		index := len(nodes)

		if len(members) == 1 {
			nodes = append(
				nodes,
				treeNode{parent: parent, group: members[0], bounds: bounds[members[0]]},
			)

			return index
		}

		span := bounds[members[0]]
		for _, member := range members[1:] {
			span = span.Union(bounds[member])
		}

		nodes = append(nodes, treeNode{parent: parent, group: -1, bounds: span})

		parts := cutAcross(members, bounds)
		if parts == nil {
			parts = make([][]int, 0, len(members))
			for _, member := range readingOrder(members, bounds) {
				parts = append(parts, []int{member})
			}
		}

		for _, part := range parts {
			child := build(part, index)
			nodes[index].children = append(nodes[index].children, child)
		}

		return index
	}

	if len(groups) > 0 {
		build(all, -1)
	}

	return nodes
}

// cutAcross splits members at full width gaps on the axis with the widest
// gap, keeping parts in reading order. Returns nil when there's no such gap.
func cutAcross(members []int, bounds []image.Rectangle) [][]int {
	rows, rowGap := cutAlong(members, bounds, func(r image.Rectangle) (int, int) {
		return r.Min.Y, r.Max.Y
	})
	columns, columnGap := cutAlong(members, bounds, func(r image.Rectangle) (int, int) {
		return r.Min.X, r.Max.X
	})

	switch {
	case rowGap == 0 && columnGap == 0:
		return nil
	case columnGap > rowGap:
		return columns
	default:
		return rows
	}
}

// cutAlong splits members along one axis at gaps within sameLevelGapPercent
// of the widest. Returns the parts in order and the widest gap, or zero.
func cutAlong(
	members []int,
	bounds []image.Rectangle,
	span func(image.Rectangle) (int, int),
) ([][]int, int) {
	sorted := slices.Clone(members)
	slices.SortStableFunc(sorted, func(a, b int) int {
		startA, _ := span(bounds[a])
		startB, _ := span(bounds[b])

		return startA - startB
	})

	gaps := make([]int, len(sorted))
	widest := 0

	_, reach := span(bounds[sorted[0]])

	for index := 1; index < len(sorted); index++ {
		start, end := span(bounds[sorted[index]])
		if start > reach {
			gaps[index] = start - reach
			widest = max(widest, gaps[index])
		}

		reach = max(reach, end)
	}

	if widest == 0 {
		return nil, 0
	}

	parts := [][]int{{sorted[0]}}

	for index := 1; index < len(sorted); index++ {
		if gaps[index]*percent >= widest*sameLevelGapPercent {
			parts = append(parts, nil)
		}

		parts[len(parts)-1] = append(parts[len(parts)-1], sorted[index])
	}

	return parts, widest
}

// readingOrder sorts members top to bottom, then left to right.
func readingOrder(members []int, bounds []image.Rectangle) []int {
	sorted := slices.Clone(members)
	slices.SortStableFunc(sorted, func(a, b int) int {
		if bounds[a].Min.Y != bounds[b].Min.Y {
			return bounds[a].Min.Y - bounds[b].Min.Y
		}

		return bounds[a].Min.X - bounds[b].Min.X
	})

	return sorted
}

// leavesInOrder lists leaf indices depth first, the layout order.
func leavesInOrder(nodes []treeNode) []int {
	var order []int

	var walk func(index int)

	walk = func(index int) {
		if nodes[index].group >= 0 {
			order = append(order, index)

			return
		}

		for _, child := range nodes[index].children {
			walk(child)
		}
	}

	if len(nodes) > 0 {
		walk(0)
	}

	return order
}
