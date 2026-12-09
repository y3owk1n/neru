//go:build darwin

package darwin

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#include "../../../platform/darwin/accessibility.h"
#include <stdlib.h>

*/
import "C"

import (
	"context"
	"image"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/element"
)

// defaultChildrenCapacity is the child slice capacity a tree node starts with.
const defaultChildrenCapacity = 8

// Pre-allocated common errors.
var errRootElementNil = derrors.New(derrors.CodeAccessibilityFailed, "root element is nil")

// rectFromInfo returns info's frame as a rectangle.
func rectFromInfo(info *ElementInfo) image.Rectangle {
	pos := info.Position()
	size := info.Size()

	return image.Rect(
		pos.X,
		pos.Y,
		pos.X+size.X,
		pos.Y+size.Y,
	)
}

// screenBoundsOrRect returns r, or the active screen bounds when r is empty
// (an AXApplication root has no frame).
func screenBoundsOrRect(r image.Rectangle) image.Rectangle {
	if r.Empty() {
		return PlatformActiveScreenBounds()
	}

	return r
}

// treeNodePool recycles TreeNodes. An activation allocates hundreds and frees
// them right after the clickable ones are picked.
var treeNodePool = sync.Pool{
	New: func() any {
		return &TreeNode{}
	},
}

// getTreeNode takes a TreeNode from the pool and fills it in, reusing the
// children array when it's big enough.
func getTreeNode(elem *Element, info *ElementInfo, parent *TreeNode, childrenCap int) *TreeNode {
	_node, ok := treeNodePool.Get().(*TreeNode)
	if !ok {
		_node = &TreeNode{}
	}
	_node.element = elem
	_node.info = info
	_node.parent = parent
	// Always reset to [:0], even for childrenCap 0, so the node starts clean.
	if cap(_node.children) >= childrenCap {
		_node.children = _node.children[:0]
	} else {
		_node.children = make([]*TreeNode, 0, childrenCap)
	}

	return _node
}

// maxPooledChildrenCap is the largest children array kept when a node returns
// to the pool. Bigger ones are dropped.
const maxPooledChildrenCap = 64

// putTreeNode clears all references in the node and returns it to the pool.
func putTreeNode(node *TreeNode) {
	// Don't keep released elements alive from the pool.
	node.element = nil
	node.info = nil
	node.parent = nil
	// Keep the backing array unless it's oversized.
	if cap(node.children) > maxPooledChildrenCap {
		node.children = nil
	} else {
		for i := range node.children {
			node.children[i] = nil
		}
		node.children = node.children[:0]
	}
	treeNodePool.Put(node)
}

// TreeNode is a node in the accessibility tree. Release recycles the nodes not
// kept and clears children and parent on kept ones. After Release, callers may
// only use Element() and Info() on a kept node.
type TreeNode struct {
	element  *Element
	info     *ElementInfo
	children []*TreeNode
	parent   *TreeNode
}

// Element returns the node's element.
func (n *TreeNode) Element() *Element {
	return n.element
}

// Info returns the node's element info.
func (n *TreeNode) Info() *ElementInfo {
	return n.info
}

// Children returns the node's children.
func (n *TreeNode) Children() []*TreeNode {
	return n.children
}

// Parent returns the node's parent.
func (n *TreeNode) Parent() *TreeNode {
	return n.parent
}

// AddChild adds a child node.
func (n *TreeNode) AddChild(child *TreeNode) {
	n.children = append(n.children, child)
	child.parent = n
}

// TreeOptions configures accessibility tree traversal behavior and filtering.
type TreeOptions struct {
	filterFunc     func(*ElementInfo) bool
	maxDepth       int
	logger         *zap.Logger
	stats          *treeStats
	settingsSource ax.SettingsSource // Per-app clickable and visible checks
	bundleType     string            // "electron", "chromium", "firefox", "webkit", or ""
}

// Logger returns the logger.
func (o *TreeOptions) Logger() *zap.Logger {
	return o.logger
}

// SetSettingsSource sets where the tree reads the per-app clickable and
// visible checks.
func (o *TreeOptions) SetSettingsSource(source ax.SettingsSource) {
	o.settingsSource = source
}

// SetFilterFunc sets the filter function.
func (o *TreeOptions) SetFilterFunc(fn func(*ElementInfo) bool) {
	o.filterFunc = fn
}

// SetRoles does nothing on macOS. FindClickableElements filters by role.
func (o *TreeOptions) SetRoles(_ map[string]struct{}) {}

// SetReadState does nothing on macOS. Every element's batched read already
// includes identifier and focus.
func (o *TreeOptions) SetReadState(_ bool) {}

// SetMaxDepth sets the max depth for tree traversal.
func (o *TreeOptions) SetMaxDepth(depth int) {
	o.maxDepth = depth
}

// DefaultTreeOptions returns default tree traversal options.
func DefaultTreeOptions(logger *zap.Logger) TreeOptions {
	return TreeOptions{
		filterFunc: nil,
		maxDepth:   element.DefaultMaxDepth,
		logger:     logger,
	}
}

// treeStats counts what a tree walk did. Fields are atomic.
type treeStats struct {
	nodesVisited          atomic.Int64
	skippedNonInteractive atomic.Int64
	stoppedAtLeaf         atomic.Int64
	maxDepthHits          atomic.Int64
	childErrors           atomic.Int64
	filteredOut           atomic.Int64
	noChildren            atomic.Int64
	childrenErrors        atomic.Int64
	sequentialBatches     atomic.Int64
	maxDepthSeen          atomic.Int64
	outOfBoundsSkipped    atomic.Int64
}

// recordDepth atomically updates the max depth seen.
func (s *treeStats) recordDepth(depth int) {
	for {
		old := s.maxDepthSeen.Load()
		if int64(depth) <= old {
			return
		}
		if s.maxDepthSeen.CompareAndSwap(old, int64(depth)) {
			return
		}
	}
}

// BuildTree builds the accessibility tree under root.
func BuildTree(ctx context.Context, root *Element, opts TreeOptions) (*TreeNode, error) {
	select {
	case <-ctx.Done():
		return nil, derrors.Wrap(
			ctx.Err(),
			derrors.CodeContextCanceled,
			"operation canceled before tree build",
		)
	default:
	}

	if root == nil {
		if ce := opts.Logger().
			Check(zap.DebugLevel, "BuildTree called with nil root element"); ce != nil {
			ce.Write()
		}

		return nil, errRootElementNil
	}

	info, infoErr := root.Info()
	if infoErr != nil {
		return nil, infoErr
	}

	if info == nil {
		return nil, derrors.New(derrors.CodeAccessibilityFailed, "root element info is nil")
	}

	stats := &treeStats{}

	buildStart := time.Now()

	// Bounds for spatial filtering. AXMenuBar uses the screen, since its menus
	// drop below the bar.
	windowBounds := screenBoundsOrRect(rectFromInfo(info))
	if info.Role() == string(element.RoleMenuBar) {
		windowBounds = PlatformActiveScreenBounds()
	}

	// Chromium and Electron get strict filtering.
	bundleID := root.BundleIdentifier()
	opts.bundleType = DetectBundleType(bundleID)

	node := getTreeNode(root, info, nil, defaultChildrenCapacity)

	opts.stats = stats
	buildTreeRecursive(ctx, node, 1, opts, windowBounds, windowBounds)

	select {
	case <-ctx.Done():
		ReleaseTreeExcept(node, nil)

		return nil, derrors.Wrap(
			ctx.Err(),
			derrors.CodeContextCanceled,
			"tree build canceled mid-traversal",
		)
	default:
	}

	clipToWindow(node, windowBounds)
	accumulateSearchText(node)

	buildElapsed := time.Since(buildStart)
	if ce := opts.Logger().Check(zap.DebugLevel, "Built accessibility tree"); ce != nil {
		ce.Write(
			zap.Duration("elapsed", buildElapsed),
			zap.String("root_role", info.Role()),
			zap.Int("pid", info.PID()),
			zap.String("bundle_id", bundleID),
			zap.String("bundle_type", opts.bundleType),
			zap.Int64("nodes_visited", stats.nodesVisited.Load()),
			zap.Int64("skipped_non_interactive", stats.skippedNonInteractive.Load()),
			zap.Int64("stopped_at_leaf", stats.stoppedAtLeaf.Load()),
			zap.Int64("max_depth_hits", stats.maxDepthHits.Load()),
			zap.Int64("child_errors", stats.childErrors.Load()),
			zap.Int64("filtered_out", stats.filteredOut.Load()),
			zap.Int64("no_children", stats.noChildren.Load()),
			zap.Int64("children_errors", stats.childrenErrors.Load()),
			zap.Int64("sequential_batches", stats.sequentialBatches.Load()),
			zap.Int64("out_of_bounds_skipped", stats.outOfBoundsSkipped.Load()),
			zap.Int64("max_depth_seen", stats.maxDepthSeen.Load()),
		)
	}

	return node, nil
}

// nonInteractiveRoles rarely contain interactive elements.
var nonInteractiveRoles = map[element.Role]bool{
	element.RoleStaticText: true,
	element.RoleImage:      true,
}

// interactiveLeafRoles are interactive themselves, so the walk stops there.
var interactiveLeafRoles = map[element.Role]bool{
	element.RoleButton:             true,
	element.RoleMenuButton:         true,
	element.RoleComboBox:           true,
	element.RoleCheckBox:           true,
	element.RoleLink:               true,
	element.RolePopUpButton:        true,
	element.RoleSlider:             true,
	element.RoleTabButton:          true,
	element.RoleSwitch:             true,
	element.RoleDisclosureTriangle: true,
	element.RoleTextField:          true,
	element.RoleGenericElement:     true,
	element.RoleTextArea:           true,
	element.RoleRadioButton:        true,
}

// importantContainerRoles, found under an interactive leaf, keep the walk
// going (a button that opens a popover, sheet or menu).
var importantContainerRoles = map[element.Role]bool{
	element.RolePopover: true,
	element.RoleSheet:   true,
	element.RoleMenu:    true,
	element.RoleSGTMenu: true,
	element.RoleList:    true,
	element.RoleLink:    true,
	element.RoleButton:  true,
}

// leafRolesWithImportantChildren are the leaf roles whose children get checked
// for important containers. Other leaves skip the read.
var leafRolesWithImportantChildren = map[element.Role]bool{
	element.RoleButton:             true,
	element.RoleMenuButton:         true,
	element.RolePopUpButton:        true,
	element.RoleLink:               true,
	element.RoleComboBox:           true, // dropdown AXMenu
	element.RoleDisclosureTriangle: true, // reveals children when expanded
	element.RoleGenericElement:     true, // catch-all, could contain anything
	element.RoleTextArea:           true, // Notes link fields
	element.RoleRadioButton:        true, // Safari URL bar has a nested button
}

func buildTreeRecursive(
	ctx context.Context,
	parent *TreeNode,
	depth int,
	opts TreeOptions,
	clipBounds image.Rectangle,
	windowBounds image.Rectangle,
) {
	select {
	case <-ctx.Done():
		return
	default:
	}

	if opts.stats != nil {
		opts.stats.nodesVisited.Add(1)
		opts.stats.recordDepth(depth)
	}

	// Depth limit.
	if opts.maxDepth > 0 && depth > opts.maxDepth {
		if opts.stats != nil {
			opts.stats.maxDepthHits.Add(1)
		}

		return
	}

	// Roles with no interactive children.
	if nonInteractiveRoles[element.Role(parent.info.Role())] {
		if opts.stats != nil {
			opts.stats.skippedNonInteractive.Add(1)
		}

		return
	}

	// Skip under hidden or AXVisible=false parents. Web content marks only the
	// parent for CSS visibility:hidden and opacity:0.
	if parent.info != nil && (parent.info.IsHidden() || !parent.info.IsVisible()) {
		return
	}

	// Skip offscreen subtrees in Chromium, Electron and WebKit before reading
	// children. Long pages are mostly offscreen elements. Try
	// https://nix-darwin.github.io/nix-darwin/manual/
	elementRect := rectFromInfo(parent.info)
	if !elementRect.Overlaps(windowBounds) &&
		(opts.bundleType == "chromium" || opts.bundleType == "electron" || opts.bundleType == "webkit") {
		if opts.stats != nil {
			opts.stats.outOfBoundsSkipped.Add(1)
		}

		return
	}

	// Stop at interactive leaves unless a child is an important container,
	// like a toolbar button's popover.
	var children []*Element
	if interactiveLeafRoles[element.Role(parent.info.Role())] {
		if !leafRolesWithImportantChildren[element.Role(parent.info.Role())] {
			if opts.stats != nil {
				opts.stats.stoppedAtLeaf.Add(1)
			}

			return
		}

		var childrenErr error
		children, childrenErr = parent.element.Children(parent.info.Role())
		hasImportantContainer := false
		if childrenErr == nil && len(children) > 0 {
			// Read only the role, about 4x faster than Info().
			for _, child := range children {
				role, roleErr := child.Attribute("AXRole")
				if roleErr != nil {
					continue
				}
				if importantContainerRoles[element.Role(role)] {
					hasImportantContainer = true

					break
				}
			}
		}
		if !hasImportantContainer {
			for _, child := range children {
				child.Release()
			}
			if opts.stats != nil {
				switch {
				case childrenErr != nil:
					opts.stats.childrenErrors.Add(1)
				case len(children) == 0:
					opts.stats.noChildren.Add(1)
				default:
					opts.stats.stoppedAtLeaf.Add(1)
				}
			}

			return
		}
		// Reuse children below.
	} else {
		var err error
		children, err = parent.element.Children(parent.info.Role())
		if err != nil || len(children) == 0 {
			if opts.stats != nil {
				if err != nil {
					opts.stats.childrenErrors.Add(1)
				} else {
					opts.stats.noChildren.Add(1)
				}
			}

			return
		}
	}

	// Sequential. Concurrency is per window (maxConcurrentWindows).
	buildChildrenSequential(ctx, parent, children, depth, opts, clipBounds, windowBounds)
}

func buildChildrenSequential(
	ctx context.Context,
	parent *TreeNode,
	children []*Element,
	depth int,
	opts TreeOptions,
	clipBounds image.Rectangle,
	windowBounds image.Rectangle,
) {
	// First pass: read info and filter.
	type childData struct {
		element *Element
		info    *ElementInfo
	}
	validChildren := make([]childData, 0, len(children))

	for index, child := range children {
		select {
		case <-ctx.Done():
			for _, vc := range validChildren {
				vc.element.Release()
			}
			for _, remaining := range children[index:] {
				remaining.Release()
			}

			return
		default:
		}

		info, err := child.Info()
		if err != nil {
			if opts.stats != nil {
				opts.stats.childErrors.Add(1)
			}
			child.Release()

			continue
		}

		if !shouldIncludeElement(info, opts, clipBounds) {
			if opts.stats != nil {
				opts.stats.filteredOut.Add(1)
			}
			child.Release()

			continue
		}

		validChildren = append(validChildren, childData{element: child, info: info})
	}

	// Reuse the pooled backing array when it has enough room.
	if cap(parent.children) >= len(validChildren) {
		parent.children = parent.children[:0]
	} else {
		parent.children = make([]*TreeNode, 0, len(validChildren))
	}

	// Second pass: create nodes and recurse.
	for _, data := range validChildren {
		childNode := getTreeNode(data.element, data.info, parent, 0)

		parent.children = append(parent.children, childNode)

		newClipBounds := clipBounds
		if element.Role(data.info.Role()) == element.RoleScrollArea {
			childRect := rectFromInfo(data.info)
			if childRect.Dx() > 0 && childRect.Dy() > 0 {
				newClipBounds = childRect.Intersect(clipBounds)
			}
		}

		buildTreeRecursive(ctx, childNode, depth+1, opts, newClipBounds, windowBounds)
	}

	if opts.stats != nil {
		opts.stats.sequentialBatches.Add(1)
	}
}

// clipToWindow cuts each frame to the window, so a half-visible element is
// labeled, hit tested and clicked at the center of the part that shows.
func clipToWindow(root *TreeNode, window image.Rectangle) {
	root.walkTree(func(node *TreeNode) bool {
		clipped := rectFromInfo(node.info).Intersect(window)
		if !clipped.Empty() {
			node.info.position = clipped.Min
			node.info.size = clipped.Size()
		}

		return true
	})
}

// minElementSize is the smallest side, in points, a Chromium element keeps.
const minElementSize = 10

// shouldIncludeElement applies every element filter. The clip bounds check
// runs for all sources, supplementary ones included.
func shouldIncludeElement(
	info *ElementInfo,
	opts TreeOptions,
	clipBounds image.Rectangle,
) bool {
	elementRect := rectFromInfo(info)

	// Drop elements fully outside the window, scroll area or screen clip.
	if elementRect.Dx() > 0 && elementRect.Dy() > 0 {
		if !elementRect.Overlaps(clipBounds) {
			return false
		}
	}

	// Empty interactive elements are broken.
	if elementRect.Dx() == 0 || elementRect.Dy() == 0 {
		if interactiveLeafRoles[element.Role(info.Role())] {
			return false
		}
	}

	// Strict filtering for Chromium and Electron. WebKit trees are clean.
	if (opts.bundleType == "chromium" || opts.bundleType == "electron") && elementRect.Dx() > 0 &&
		elementRect.Dy() > 0 {
		// Drop tiny non interactive elements, small in either dimension.
		if elementRect.Dx() < minElementSize || elementRect.Dy() < minElementSize {
			if !interactiveLeafRoles[element.Role(info.Role())] {
				return false
			}
		}

		// Drop non interactive elements whose center is clipped.
		halfWidth := elementRect.Dx() / 2  //nolint:mnd
		halfHeight := elementRect.Dy() / 2 //nolint:mnd
		centerX := elementRect.Min.X + halfWidth
		centerY := elementRect.Min.Y + halfHeight
		if centerX < clipBounds.Min.X || centerX > clipBounds.Max.X ||
			centerY < clipBounds.Min.Y || centerY > clipBounds.Max.Y {
			if !interactiveLeafRoles[element.Role(info.Role())] {
				return false
			}
		}
	}

	if opts.filterFunc != nil && !opts.filterFunc(info) {
		return false
	}

	return true
}

// FindClickableElements returns every clickable node in the tree. BuildTree
// already filled search text.
func (n *TreeNode) FindClickableElements(
	allowedRoles map[string]struct{},
	settingsSource ax.SettingsSource,
	ignoreClickableCheck bool,
) []*TreeNode {
	var result []*TreeNode
	n.walkTree(func(node *TreeNode) bool {
		if !node.element.IsClickable(
			node.info,
			allowedRoles,
			settingsSource,
			ignoreClickableCheck,
		) {
			return true
		}

		rect := rectFromInfo(node.info)
		if rect.Dx() == 0 || rect.Dy() == 0 {
			return true
		}

		result = append(result, node)

		return true
	})

	return result
}

func appendSearchText(builder *strings.Builder, seen map[string]struct{}, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if _, ok := seen[text]; ok {
		return
	}

	if builder.Len() > 0 {
		builder.WriteByte(' ')
	}
	builder.WriteString(text)
	seen[text] = struct{}{}
}

// accumulateSearchText collects each node's subtree text in one post order
// walk.
func accumulateSearchText(root *TreeNode) {
	root.walkTreePostOrder(func(node *TreeNode) {
		if node.info == nil {
			return
		}

		hasAny := false
		if strings.TrimSpace(node.info.Title()) != "" ||
			strings.TrimSpace(node.info.Description()) != "" ||
			strings.TrimSpace(node.info.Value()) != "" {
			hasAny = true
		} else {
			for _, child := range node.children {
				if child.info != nil && child.info.searchText != "" {
					hasAny = true

					break
				}
			}
		}
		if !hasAny {
			node.info.searchText = ""

			return
		}

		var builder strings.Builder
		seen := make(map[string]struct{})

		appendSearchText(&builder, seen, node.info.Title())
		appendSearchText(&builder, seen, node.info.Description())
		appendSearchText(&builder, seen, node.info.Value())

		// Children are already done.
		for _, child := range node.children {
			if child.info != nil && child.info.searchText != "" {
				appendSearchText(&builder, seen, child.info.searchText)
			}
		}

		node.info.searchText = builder.String()
	})
}

// Release releases every node's AXUIElementRef except those in keep and the
// caller owned root. Other nodes go back to treeNodePool. Kept nodes and the
// root only lose their tree pointers. Post order, since putTreeNode clears
// children.
func (n *TreeNode) Release(keep map[*Element]struct{}) {
	n.walkTreePostOrder(func(node *TreeNode) {
		if node == n {
			// The root belongs to the caller, which may still read it. Don't pool it.
			node.children = nil
			node.parent = nil

			return
		}
		if node.element == nil {
			putTreeNode(node)

			return
		}
		if _, kept := keep[node.element]; kept {
			// Drop pointers to recycled nodes. The client's conversion needs
			// only Element() and Info().
			node.children = nil
			node.parent = nil

			return
		}
		node.element.Release()

		putTreeNode(node)
	})
}

// walkTree visits each node in pre order.
func (n *TreeNode) walkTree(visit func(*TreeNode) bool) {
	if !visit(n) {
		return
	}

	for _, child := range n.children {
		child.walkTree(visit)
	}
}

// walkTreePostOrder visits children before their parent, so visit may recycle
// the node.
func (n *TreeNode) walkTreePostOrder(visit func(*TreeNode)) {
	for _, child := range n.children {
		child.walkTreePostOrder(visit)
	}
	visit(n)
}

// ReleaseTreeExcept releases every AXUIElementRef in tree except keep, so refs
// never returned don't leak.
func ReleaseTreeExcept(tree *TreeNode, keep []*TreeNode) {
	keepSet := make(map[*Element]struct{}, len(keep))
	for _, node := range keep {
		if node.Element() != nil {
			keepSet[node.Element()] = struct{}{}
		}
	}

	tree.Release(keepSet)
}
