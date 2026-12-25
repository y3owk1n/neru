package native

import (
	"context"
	"fmt"
	"image"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// Client implements ax.Client using the infrastructure layer.
type Client struct {
	logger         *zap.Logger
	settingsSource ax.SettingsSource
}

// New creates the native accessibility client for the host platform.
func New(
	logger *zap.Logger,
	settingsSource ax.SettingsSource,
) *Client {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &Client{
		logger:         logger.Named("accessibility.client"),
		settingsSource: settingsSource,
	}
}

// FrontmostWindow returns the frontmost window.
func (c *Client) FrontmostWindow(_ context.Context) (ax.Window, error) {
	window := FrontmostWindow()
	if window == nil {
		return nil, derrors.New(derrors.CodeAccessibilityFailed, "failed to get frontmost window")
	}

	return &InfraWindow{element: window}, nil
}

// FrontmostAndPopoverWindows returns the frontmost window plus popovers.
func (c *Client) FrontmostAndPopoverWindows(_ context.Context) ([]ax.Window, error) {
	windows, err := FrontmostAndPopoverWindows()
	if err != nil {
		return nil, err
	}

	result := make([]ax.Window, len(windows))
	for i, w := range windows {
		result[i] = &InfraWindow{element: w}
	}

	return result, nil
}

// FocusedApplication returns the focused application.
func (c *Client) FocusedApplication(_ context.Context) (ax.App, error) {
	app := FocusedApplication()
	if app == nil {
		return nil, derrors.New(derrors.CodeAccessibilityFailed, "failed to get focused app")
	}

	return &InfraApp{element: app}, nil
}

// ClickableNodes returns the clickable nodes under root. A maxDepth above 0
// overrides the configured depth. readState also reads each node's identifier
// and focused state.
func (c *Client) ClickableNodes(
	ctx context.Context,
	root ax.Element,
	roles []string,
	maxDepth int,
	readState bool,
) ([]*element.Element, error) {
	element, extractErr := c.extractElement(root)
	if extractErr != nil {
		return nil, extractErr
	}

	opts, allowedRoles, ignoreClickableCheck := c.buildClickableOpts(element, roles, maxDepth)
	opts.SetReadState(readState)

	tree, treeErr := BuildTree(ctx, element, opts)
	if treeErr != nil {
		return nil, derrors.Wrap(
			treeErr,
			derrors.CodeAccessibilityFailed,
			"failed to build accessibility tree",
		)
	}

	clickableNodes := tree.FindClickableElements(
		allowedRoles,
		c.settingsSource,
		ignoreClickableCheck,
	)

	// Release the nodes not returned, or their retained AXUIElementRefs leak.
	ReleaseTreeExcept(tree, clickableNodes)

	return c.elementsFrom(clickableNodes), nil
}

// ApplicationByBundleID returns the application with the given bundle ID.
func (c *Client) ApplicationByBundleID(_ context.Context, bundleID string) (ax.App, error) {
	app := ApplicationByBundleID(bundleID)
	if app == nil {
		return nil, derrors.New(derrors.CodeAccessibilityFailed, "application not found")
	}

	return &InfraApp{element: app}, nil
}

// MenuBarClickableElements returns clickable elements in the menu bar. A
// maxDepth above 0 overrides the configured depth.
func (c *Client) MenuBarClickableElements(
	ctx context.Context,
	maxDepth int,
) ([]*element.Element, error) {
	nodes, nodesErr := MenuBarClickableElements(
		ctx,
		c.logger,
		c.settingsSource,
		maxDepth,
	)
	if nodesErr != nil {
		return nil, derrors.Wrap(
			nodesErr,
			derrors.CodeAccessibilityFailed,
			"failed to get menu bar elements",
		)
	}

	return c.elementsFrom(nodes), nil
}

// MissionControlClickableNodes returns the clickable elements Mission Control
// shows. macOS only.
func (c *Client) MissionControlClickableNodes(
	ctx context.Context,
	maxDepth int,
) ([]*element.Element, error) {
	nodes, nodesErr := MissionControlClickableElements(ctx, c.logger, c.settingsSource, maxDepth)
	if nodesErr != nil {
		if derrors.IsNotSupported(nodesErr) {
			return nil, nodesErr
		}

		return nil, derrors.Wrap(
			nodesErr,
			derrors.CodeAccessibilityFailed,
			"failed to get Mission Control elements",
		)
	}

	return c.elementsFrom(nodes), nil
}

// ClickableElementsFromBundleID returns clickable elements of the app with
// bundleID. A maxDepth above 0 overrides the configured depth.
func (c *Client) ClickableElementsFromBundleID(
	ctx context.Context,
	bundleID string,
	roles []string,
	maxDepth int,
) ([]*element.Element, error) {
	nodes, nodesErr := ClickableElementsFromBundleID(
		ctx,
		bundleID,
		roles,
		c.logger,
		c.settingsSource,
		maxDepth,
	)
	if nodesErr != nil {
		return nil, derrors.Wrap(
			nodesErr,
			derrors.CodeAccessibilityFailed,
			"failed to get elements from bundle ID",
		)
	}

	return c.elementsFrom(nodes), nil
}

// CheckPermissions checks if accessibility permissions are granted.
func (c *Client) CheckPermissions() bool {
	return CheckAccessibilityPermissions()
}

// SetClickableRoles sets the roles that are considered clickable.
func (c *Client) SetClickableRoles(roles []string) {
	SetClickableRoles(roles, c.logger)
}

// ClickableRoles returns the roles that are considered clickable.
func (c *Client) ClickableRoles() []string {
	return ClickableRoles()
}

// IsMissionControlActive checks if Mission Control is currently active.
func (c *Client) IsMissionControlActive() bool {
	return IsMissionControlActive()
}

// SupportsSupplementaryElements reports whether the macOS surfaces (Dock, menu
// bar, etc.) exist. True on macOS only.
func (c *Client) SupportsSupplementaryElements() bool {
	return supportsSupplementaryElements()
}

// Close does nothing. The native client holds nothing that needs teardown.
func (c *Client) Close() error { return nil }

// extractElement returns the raw *Element from an ax.Element wrapper.
func (c *Client) extractElement(root ax.Element) (*Element, error) {
	switch elementType := root.(type) {
	case *InfraWindow:
		if elementType.element == nil {
			return nil, derrors.New(derrors.CodeInvalidInput, "element is nil")
		}

		return elementType.element, nil
	case *InfraApp:
		if elementType.element == nil {
			return nil, derrors.New(derrors.CodeInvalidInput, "element is nil")
		}

		return elementType.element, nil
	default:
		return nil, derrors.New(derrors.CodeInvalidInput, "invalid element type")
	}
}

// buildClickableOpts returns the tree options, allowed roles and ignore
// clickable flag for element and roles.
func (c *Client) buildClickableOpts(
	element *Element,
	roles []string,
	maxDepth int,
) (TreeOptions, map[string]struct{}, bool) {
	opts := DefaultTreeOptions(c.logger)
	opts.SetSettingsSource(c.settingsSource)

	if cfg := currentSettings(c.settingsSource); cfg != nil {
		depth := cfg.HintsMaxDepth()
		if maxDepth > 0 {
			depth = maxDepth
		}

		opts.SetMaxDepth(depth)
	}

	var allowedRoles map[string]struct{}
	if len(roles) > 0 {
		allowedRoles = make(map[string]struct{}, len(roles))
		for _, role := range roles {
			allowedRoles[role] = struct{}{}
		}
	}

	// Enumerating backends prune by role before reading properties. Elsewhere
	// it does nothing and FindClickableElements filters.
	opts.SetRoles(allowedRoles)

	ignoreClickableCheck := false
	if cfg := currentSettings(c.settingsSource); cfg != nil {
		ignoreClickableCheck = cfg.ShouldIgnoreClickableCheckForApp(element.BundleIdentifier())
	}

	return opts, allowedRoles, ignoreClickableCheck
}

// InfraWindow wraps a Window.
type InfraWindow struct {
	element *Element
}

// Role returns the window role (e.g., "ax.Window", "AXPopover").
func (w *InfraWindow) Role() string {
	if w.element != nil {
		info, err := w.element.Info()
		if err == nil && info != nil {
			return info.Role()
		}
	}

	return ""
}

// Release releases the Window.
func (w *InfraWindow) Release() {
	if w.element != nil {
		w.element.Release()
	}
}

// InfraApp wraps an Element.
type InfraApp struct {
	element *Element
}

// Release releases the Element.
func (a *InfraApp) Release() {
	if a.element != nil {
		a.element.Release()
	}
}

// BundleIdentifier returns the bundle identifier.
func (a *InfraApp) BundleIdentifier() string {
	if a.element != nil {
		return a.element.BundleIdentifier()
	}

	return ""
}

// Info returns the app info.
func (a *InfraApp) Info() (*ax.AppInfo, error) {
	if a.element == nil {
		return nil, derrors.New(derrors.CodeInvalidInput, "element is nil")
	}

	info, infoErr := a.element.Info()
	if infoErr != nil {
		return nil, infoErr
	}

	return &ax.AppInfo{
		Role:  info.Role(),
		Title: info.Title(),
	}, nil
}

// elementsFrom converts tree nodes and releases each native handle. Nodes with
// no area or no attributes are dropped.
func (c *Client) elementsFrom(nodes []*TreeNode) []*element.Element {
	elements := make([]*element.Element, 0, len(nodes))

	for _, node := range nodes {
		converted, err := elementFrom(node)

		if handle := node.Element(); handle != nil {
			handle.Release()
		}

		if err == nil {
			elements = append(elements, converted)
		}
	}

	if dropped := len(nodes) - len(elements); dropped > 0 {
		c.logger.Debug("Dropped clickable elements with no area or attributes",
			zap.Int("dropped", dropped), zap.Int("node_count", len(nodes)))
	}

	return elements
}

// elementFrom builds the domain element for one clickable tree node.
func elementFrom(node *TreeNode) (*element.Element, error) {
	info := node.Info()
	if info == nil {
		return nil, derrors.New(derrors.CodeInvalidInput, "node has no attributes")
	}

	pos := info.Position()
	size := info.Size()

	return element.NewElement(
		element.ID(fmt.Sprintf("elem_%p", node.Element())),
		image.Rect(pos.X, pos.Y, pos.X+size.X, pos.Y+size.Y),
		element.Role(info.Role()),
		element.WithSubrole(element.Subrole(info.Subrole())),
		element.WithClickable(true),
		element.WithTitle(info.Title()),
		element.WithDescription(info.Description()),
		element.WithValue(info.Value()),
		element.WithSearchText(info.SearchText()),
		element.WithFocused(info.IsFocused()),
		element.WithIdentifier(info.Identifier()),
	)
}
