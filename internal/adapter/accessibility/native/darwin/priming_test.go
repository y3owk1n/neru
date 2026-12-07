//go:build darwin

package darwin

import "testing"

// Reading a menu bar item's children makes AppKit open its menu. The priming
// walk starts at the application, so these test the check that stops it at
// the menu bar.

func TestMenuRolesStatusItemPath(t *testing.T) {
	for _, role := range []string{"AXMenuBar", "AXMenuBarItem", "AXMenu", "AXMenuItem"} {
		if _, ok := menuRoles[role]; !ok {
			t.Errorf("menuRoles is missing %q, so the priming walk would descend into it", role)
		}
	}
}

func TestMenuRolesDisjointFromReady(t *testing.T) {
	for role := range menuRoles {
		if _, ready := readyRoles[role]; ready {
			t.Errorf(
				"%q is both a menu role and a ready role, so the guard hides a primed tree",
				role,
			)
		}
	}
}
