//go:build windows

package windows

import (
	"context"
	"image"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/ax"
	winplatform "github.com/y3owk1n/neru/v2/internal/adapter/platform/windows"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// TreeNode is a node in the accessibility tree. On Windows it's flat: a window
// root whose children are every clickable control from one cached UIA query.
// Each node has a distinct *Element, so the pointer works as an element ID.
type TreeNode struct {
	element  *Element
	info     *ElementInfo
	children []*TreeNode
}

// Element returns the node's element.
func (n *TreeNode) Element() *Element {
	if n == nil {
		return nil
	}

	return n.element
}

// Info returns the node's info.
func (n *TreeNode) Info() *ElementInfo {
	if n == nil {
		return nil
	}

	return n.info
}

// Children returns the node's children.
func (n *TreeNode) Children() []*TreeNode {
	if n == nil {
		return nil
	}

	return n.children
}

// Parent returns the node's parent. The Windows tree is not back-linked.
func (n *TreeNode) Parent() *TreeNode { return nil }

// FindClickableElements returns the clickable descendant nodes. When keptRoles
// is non-empty, only nodes whose role is in the set are returned.
func (n *TreeNode) FindClickableElements(
	keptRoles map[string]struct{},
	_ ax.SettingsSource,
	_ bool,
) []*TreeNode {
	if n == nil {
		return nil
	}

	var out []*TreeNode

	var walk func(node *TreeNode)

	walk = func(node *TreeNode) {
		if node == nil {
			return
		}

		if node.info != nil && node.info.clickable {
			if _, ok := keptRoles[node.info.role]; ok || len(keptRoles) == 0 {
				out = append(out, node)
			}
		}

		for _, child := range node.children {
			walk(child)
		}
	}

	for _, child := range n.children {
		walk(child)
	}

	return out
}

// Release is a no-op, since Windows nodes hold no live COM references.
func (n *TreeNode) Release(_ map[*Element]struct{}) {}

// TreeOptions defines options for tree building.
type TreeOptions struct {
	MaxDepth int
	Bounds   image.Rectangle
	logger   *zap.Logger
	// settingsSource has the per-app visible check setting. nil means off.
	settingsSource ax.SettingsSource
	// Roles is the UIA control type names to enumerate, defaults when empty.
	// Applied during enumeration, before properties are read.
	Roles map[string]struct{}
	// readState reads each control's identifier and focused state, for
	// `neru query hints`.
	readState bool
}

// DefaultTreeOptions returns the default tree options.
func DefaultTreeOptions(logger *zap.Logger) TreeOptions {
	if logger == nil {
		logger = zap.NewNop()
	}

	return TreeOptions{logger: logger}
}

// SetMaxDepth sets the deepest control view level read, 0 for unlimited.
func (o *TreeOptions) SetMaxDepth(depth int) { o.MaxDepth = depth }

// SetSettingsSource records the config source the visible check reads.
func (o *TreeOptions) SetSettingsSource(provider ax.SettingsSource) { o.settingsSource = provider }

// SetFilterFunc is a no-op on Windows.
func (o *TreeOptions) SetFilterFunc(_ func(*ElementInfo) bool) {}

// SetRoles records the UIA control type names to enumerate.
func (o *TreeOptions) SetRoles(roles map[string]struct{}) { o.Roles = roles }

// SetReadState records whether to read each control's identifier and focused
// state.
func (o *TreeOptions) SetReadState(readState bool) { o.readState = readState }

// ignoreClickableCheckFor resolves hints.ignore_clickable_check for bundleID,
// per app override first.
func (o *TreeOptions) ignoreClickableCheckFor(bundleID string) bool {
	if o.settingsSource == nil {
		return false
	}

	cfg := o.settingsSource()

	return cfg != nil && cfg.ShouldIgnoreClickableCheckForApp(bundleID)
}

// visibleCheckFor resolves hints.visible_check_enabled for bundleID, per app
// override first.
func (o *TreeOptions) visibleCheckFor(bundleID string) bool {
	if o.settingsSource == nil {
		return false
	}

	cfg := o.settingsSource()
	if cfg == nil {
		return false
	}

	return cfg.ShouldEnableVisibleCheckForApp(bundleID)
}

// BuildTree enumerates the clickable controls under root via UI Automation,
// one child per control. An element with no HWND gets an empty root.
//
// The default UIA query is one blocking COM call, so ctx is checked before and
// after it, and a late result is discarded. The depth limited walk also checks
// ctx between calls.
func BuildTree(ctx context.Context, root *Element, opts TreeOptions) (*TreeNode, error) {
	if root == nil {
		return &TreeNode{}, nil
	}

	rootInfo, _ := root.Info()

	rootNode := &TreeNode{
		element: root,
		info:    rootInfo,
	}

	if root.hwnd == 0 {
		return rootNode, nil
	}

	if ctx.Err() != nil {
		return nil, derrors.WrapContextCanceled(ctx, "UIA tree build")
	}

	started := time.Now()

	controls := enumerateClickableElements(ctx, root.hwnd, enumerateOptions{
		frame:        winplatform.WindowFrame(root.hwnd),
		roles:        opts.Roles,
		maxDepth:     opts.MaxDepth,
		anyState:     opts.ignoreClickableCheckFor(root.bundleIdentifier),
		visibleCheck: opts.visibleCheckFor(root.bundleIdentifier),
		readState:    opts.readState,
	})

	if ctx.Err() != nil {
		return nil, derrors.WrapContextCanceled(ctx, "UIA tree build")
	}

	opts.logger.Debug("Built UIA tree",
		zap.Int("count", len(controls)),
		zap.Duration("duration", time.Since(started)))

	children := make([]*TreeNode, 0, len(controls))

	for _, control := range controls {
		info := &ElementInfo{
			position:    control.bounds.Min,
			size:        image.Pt(control.bounds.Dx(), control.bounds.Dy()),
			title:       control.name,
			description: control.description,
			value:       control.value,
			identifier:  control.identifier,
			role:        control.role,
			isEnabled:   control.enabled,
			isFocused:   control.focused,
			clickable:   true,
		}

		children = append(children, &TreeNode{
			element: &Element{info: info},
			info:    info,
		})
	}

	rootNode.children = children

	return rootNode, nil
}

// ProcessClickableNodes returns the clickable nodes in the tree.
func ProcessClickableNodes(root *TreeNode) []*TreeNode {
	if root == nil {
		return nil
	}

	return root.FindClickableElements(nil, nil, false)
}

// ReleaseTreeExcept releases the tree except keep. Windows nodes hold no COM
// references, so nothing is freed.
func ReleaseTreeExcept(tree *TreeNode, keep []*TreeNode) {
	keepSet := make(map[*Element]struct{}, len(keep))
	for _, node := range keep {
		if node.Element() != nil {
			keepSet[node.Element()] = struct{}{}
		}
	}

	tree.Release(keepSet)
}
