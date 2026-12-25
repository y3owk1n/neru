//go:build integration && darwin

package darwin

import (
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

func TestTreeNode_FindClickableElements(t *testing.T) {
	if !CheckAccessibilityPermissions() {
		t.Skip("Accessibility permission not granted")
	}

	// Finder's menu bar is readable whether or not Finder is in front.
	finder := ApplicationByBundleID("com.apple.finder")
	if finder == nil {
		t.Skip("Finder is not running")
	}

	t.Cleanup(finder.Release)

	menuBar := finder.MenuBar()
	if menuBar == nil {
		t.Skip("Finder has no menu bar to read")
	}

	t.Cleanup(menuBar.Release)

	previous := ClickableRoles()

	SetClickableRoles([]string{string(element.RoleMenuBarItem)}, nil)
	t.Cleanup(func() { SetClickableRoles(previous, nil) })

	tree, err := BuildTree(t.Context(), menuBar, DefaultTreeOptions(zap.NewNop()))
	if err != nil {
		t.Fatalf("BuildTree: %v", err)
	}

	t.Cleanup(func() { ReleaseTreeExcept(tree, nil) })

	// The flag skips the press action, hidden and hit tests, never the role
	// filter, as on Linux and Windows.
	t.Run("ignore clickable check keeps the role filter", func(t *testing.T) {
		nodes := tree.FindClickableElements(nil, nil, true)
		if len(nodes) == 0 {
			t.Fatal("found no menu bar items")
		}

		for _, node := range nodes {
			if role := node.Info().Role(); role != string(element.RoleMenuBarItem) {
				t.Errorf("found a %s with only AXMenuBarItem allowed", role)
			}
		}
	})
}
