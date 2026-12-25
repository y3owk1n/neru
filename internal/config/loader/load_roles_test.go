package loader_test

import (
	"runtime"
	"slices"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// #1376. Skips on macOS, where every role has an AX name.
func TestLoadWithValidation_UnsupportedRole(t *testing.T) {
	role, exists := roleWithNoNativeEquivalentHere()
	if !exists {
		t.Skipf("every semantic role resolves on %s", runtime.GOOS)
	}

	result, _ := loadWithObservedLogger(t, `
[hints]
clickable_roles = ["button", "`+role+`"]
`, "")

	if result.ValidationError != nil {
		t.Fatalf("a role that only fails to apply was refused: %v", result.ValidationError)
	}

	want := `hints.clickable_roles: "` + role + `" has no equivalent on ` +
		runtime.GOOS + " and is ignored"
	if !slices.Contains(result.Warnings, want) {
		t.Errorf("result.Warnings = %q, want it to contain %q", result.Warnings, want)
	}

	// A warning doesn't undo the entry.
	if !slices.Contains(result.Config.Hints.ClickableRoles, role) {
		t.Errorf("hints.clickable_roles = %q, want it left as written",
			result.Config.Hints.ClickableRoles)
	}
}

func TestLoadWithValidation_ShippedRoles(t *testing.T) {
	result, _ := loadWithObservedLogger(t, `
[hints.ui]
font_size = 21
`, "")

	if result.ValidationError != nil {
		t.Fatalf("a configuration on the shipped roles was refused: %v", result.ValidationError)
	}

	if len(result.Warnings) > 0 {
		t.Errorf("result.Warnings = %q, want none for the roles neru ships", result.Warnings)
	}
}

// roleWithNoNativeEquivalentHere returns the first semantic role with no native
// name on the host, or false if all resolve.
func roleWithNoNativeEquivalentHere() (string, bool) {
	for _, mapping := range element.RoleVocabulary {
		entry := string(mapping.Semantic)
		if len(element.ResolveRolesForCurrentPlatform([]string{entry}).Native) == 0 {
			return entry, true
		}
	}

	return "", false
}
