//go:build darwin

package darwin

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#include "../../../platform/darwin/accessibility.h"
*/
import "C"

import (
	"context"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

const (
	// windowManagerBundleID is the process that draws Mission Control.
	windowManagerBundleID = "com.apple.WindowManager"
	// spacesBarIdentifier is the identifier of the group holding the Spaces
	// bar's desktops and its add desktop button.
	spacesBarIdentifier = "mc.spaces"
)

// WindowOnScreen reports whether the element refers to a window (as a Mission
// Control thumbnail does), and whether that window is on screen.
func (e *Element) WindowOnScreen() (bool, bool) {
	if e.ref == nil {
		return false, false
	}

	var cHasWindow C.bool

	result := C.NeruIsElementWindowOnScreen(e.ref, &cHasWindow)

	return bool(cHasWindow), bool(result)
}

// MissionControlClickableElements returns the hintable nodes Mission Control
// shows: the current desktop's windows, and the Spaces bar while expanded.
//
// WindowManager lists every desktop's windows, so only on screen ones are
// kept. Spaces bar buttons report their center as position, so it's shifted
// by half the size before the clickable check hit tests the center. A
// collapsed bar puts those centers above the screen, so its buttons are
// dropped.
func MissionControlClickableElements(
	ctx context.Context,
	logger *zap.Logger,
	settingsSource ax.SettingsSource,
	maxDepth int,
) ([]*TreeNode, error) {
	app := ApplicationByBundleID(windowManagerBundleID)
	if app == nil {
		logger.Debug("Application not found for bundle ID",
			zap.String("bundle_id", windowManagerBundleID))

		return []*TreeNode{}, nil
	}
	defer app.Release()

	opts := DefaultTreeOptions(logger)
	opts.SetSettingsSource(settingsSource)
	opts.SetMaxDepth(maxDepth)

	tree, err := BuildTree(ctx, app, opts)
	if err != nil {
		return nil, err
	}

	if tree == nil {
		return []*TreeNode{}, nil
	}

	screenTop := PlatformActiveScreenBounds().Min.Y
	barCollapsed := false

	tree.walkTree(func(node *TreeNode) bool {
		info := node.Info()
		if info.Role() != string(element.RoleButton) || !inSpacesBar(node) {
			return true
		}

		if info.position.Y < screenTop {
			barCollapsed = true
		}

		info.position = info.position.Sub(info.size.Div(2)) //nolint:mnd // half the button

		return true
	})

	allowedRoles := make(map[string]struct{})
	for _, role := range ClickableRoles() {
		allowedRoles[role] = struct{}{}
	}

	candidates := tree.FindClickableElements(allowedRoles, settingsSource, false)

	kept := make([]*TreeNode, 0, len(candidates))

	for _, node := range candidates {
		if inSpacesBar(node) {
			if !barCollapsed {
				kept = append(kept, node)
			}

			continue
		}

		if hasWindow, onScreen := node.Element().WindowOnScreen(); hasWindow && !onScreen {
			continue
		}

		kept = append(kept, node)
	}

	ReleaseTreeExcept(tree, kept)

	return kept, nil
}

// inSpacesBar reports whether node sits in Mission Control's Spaces bar.
func inSpacesBar(node *TreeNode) bool {
	for ancestor := node.Parent(); ancestor != nil; ancestor = ancestor.Parent() {
		if ancestor.Info().Identifier() == spacesBarIdentifier {
			return true
		}
	}

	return false
}
