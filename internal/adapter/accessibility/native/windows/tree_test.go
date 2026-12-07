//go:build windows

package windows

import (
	"maps"
	"slices"
	"testing"
)

func TestDefaultClickableRoles_UIANames(t *testing.T) {
	t.Parallel()

	if len(defaultClickableRoles) == 0 {
		t.Fatal("defaultClickableRoles is empty; enumeration would find nothing")
	}

	names := slices.Collect(maps.Values(controlTypeNames))

	for role := range defaultClickableRoles {
		if !slices.Contains(names, role) {
			t.Errorf("defaultClickableRoles contains %q, which is not a UIA control type", role)
		}
	}

	for _, want := range []string{uiaControlButton, uiaControlEdit, uiaControlHyperlink} {
		if _, ok := defaultClickableRoles[want]; !ok {
			t.Errorf("defaultClickableRoles missing %q", want)
		}
	}
}
