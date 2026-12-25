package native

import (
	"context"
	"image"
	"slices"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// MenuBarClickableElements returns the clickable elements in the focused app's
// menu bar. A maxDepth above 0 overrides the configured depth.
func MenuBarClickableElements(
	ctx context.Context,
	logger *zap.Logger,
	settingsSource ax.SettingsSource,
	maxDepth int,
) ([]*TreeNode, error) {
	app := FocusedApplication()
	if app == nil {
		logger.Debug("No focused application found")

		return []*TreeNode{}, nil
	}
	defer app.Release()

	menubar := app.MenuBar()
	if menubar == nil {
		logger.Debug("No menu bar found")

		return []*TreeNode{}, nil
	}
	defer menubar.Release()

	opts := DefaultTreeOptions(logger)
	opts.SetSettingsSource(settingsSource)

	if cfg := currentSettings(settingsSource); cfg != nil {
		depth := cfg.HintsMaxDepth()
		if maxDepth > 0 {
			depth = maxDepth
		}

		opts.SetMaxDepth(depth)
	}

	tree, err := BuildTree(ctx, menubar, opts)
	if err != nil {
		return nil, err
	}

	if tree == nil {
		logger.Debug("No tree built for menu bar")

		return []*TreeNode{}, nil
	}

	// The clickable roles plus AXMenuBarItem.
	allowedRoles := make(map[string]struct{})
	for _, role := range ClickableRoles() {
		allowedRoles[role] = struct{}{}
	}

	allowedRoles[string(element.RoleMenuBarItem)] = struct{}{}

	ignoreClickableCheck := false
	if cfg := currentSettings(settingsSource); cfg != nil {
		focusedBundleID := app.BundleIdentifier()
		ignoreClickableCheck = cfg.ShouldIgnoreClickableCheckForApp(focusedBundleID)
	}

	elements := tree.FindClickableElements(
		allowedRoles,
		settingsSource,
		ignoreClickableCheck,
	)

	// Release the nodes not returned, or their retained AXUIElementRefs leak.
	ReleaseTreeExcept(tree, elements)

	return elements, nil
}

// ClickableElementsFromBundleID returns the clickable elements of the app with
// bundleID. A maxDepth above 0 overrides the configured depth.
func ClickableElementsFromBundleID(
	ctx context.Context,
	bundleID string,
	roles []string,
	logger *zap.Logger,
	settingsSource ax.SettingsSource,
	maxDepth int,
) ([]*TreeNode, error) {
	app := ApplicationByBundleID(bundleID)
	if app == nil {
		logger.Debug("Application not found for bundle ID", zap.String("bundle_id", bundleID))

		return []*TreeNode{}, nil
	}
	defer app.Release()

	opts := DefaultTreeOptions(logger)
	opts.SetSettingsSource(settingsSource)

	if slices.Contains(roles, string(element.RoleMenuBarItem)) {
		opts.SetFilterFunc(isAdditionalMenuBarElement)
	}

	if cfg := currentSettings(settingsSource); cfg != nil {
		depth := cfg.HintsMaxDepth()
		if maxDepth > 0 {
			depth = maxDepth
		}

		opts.SetMaxDepth(depth)
	}

	tree, err := BuildTree(ctx, app, opts)
	if err != nil {
		return nil, err
	}

	if tree == nil {
		logger.Debug("No tree built for application", zap.String("bundle_id", bundleID))

		return []*TreeNode{}, nil
	}

	var allowedRoles map[string]struct{}
	if len(roles) > 0 {
		allowedRoles = make(map[string]struct{}, len(roles))
		for _, role := range roles {
			allowedRoles[role] = struct{}{}
		}
	}

	ignoreClickableCheck := false
	if cfg := currentSettings(settingsSource); cfg != nil {
		ignoreClickableCheck = cfg.ShouldIgnoreClickableCheckForApp(bundleID)
	}

	elements := tree.FindClickableElements(
		allowedRoles,
		settingsSource,
		ignoreClickableCheck,
	)
	elements = firstOfEachPlacement(elements, (*TreeNode).Info)

	// Release the nodes not returned, or their retained AXUIElementRefs leak.
	ReleaseTreeExcept(tree, elements)

	return elements, nil
}

// firstOfEachPlacement keeps the first item per role, frame and label. macOS 27
// MenuBarAgent repeats every menu extra in one menu bar window per desktop.
func firstOfEachPlacement[T any](items []T, infoOf func(T) *ElementInfo) []T {
	type placement struct {
		role, title, description string
		position, size           image.Point
	}

	seen := make(map[placement]struct{}, len(items))
	kept := items[:0]

	for _, item := range items {
		info := infoOf(item)
		if info == nil {
			kept = append(kept, item)

			continue
		}

		key := placement{
			role:        info.Role(),
			title:       info.Title(),
			description: info.Description(),
			position:    info.Position(),
			size:        info.Size(),
		}
		if _, repeated := seen[key]; repeated {
			continue
		}

		seen[key] = struct{}{}

		kept = append(kept, item)
	}

	return kept
}

// isAdditionalMenuBarElement filters the walk of an extra menu bar target. It
// keeps windows and groups because macOS 27 MenuBarAgent nests each menu extra
// in an AXWindow and two AXGroups, with no AXMenuBar above.
func isAdditionalMenuBarElement(info *ElementInfo) bool {
	//nolint:exhaustive
	switch element.Role(info.Role()) {
	case element.RoleMenuBar, element.RoleMenu, element.RoleMenuItem,
		element.RoleWindow, element.RoleGroup:
		return true
	case element.RoleMenuBarItem:
		return info.Subrole() == string(element.SubroleMenuExtra)
	default:
		return false
	}
}
