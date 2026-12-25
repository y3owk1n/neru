//go:build darwin

package darwin

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// AppKit reports some vocabulary names as subroles (element.AXSubroleNames).
// These test IsClickable's role filter through the ElementInfo the bridge fills.

func TestElementInfo_SubroleFilter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		role    string
		subrole string
		allowed []string
		want    bool
	}{
		{
			name:    "search_field alone matches an AppKit search field by subrole",
			role:    string(element.RoleTextField),
			subrole: string(element.RoleSearchField),
			allowed: []string{string(element.RoleSearchField)},
			want:    true,
		},
		{
			name:    "switch alone matches a SwiftUI toggle by subrole",
			role:    string(element.RoleCheckBox),
			subrole: string(element.RoleSwitch),
			allowed: []string{string(element.RoleSwitch)},
			want:    true,
		},
		{
			name:    "toolbar_button matches a toolbar button by subrole",
			role:    string(element.RoleButton),
			subrole: string(element.RoleToolbarButton),
			allowed: []string{string(element.RoleToolbarButton)},
			want:    true,
		},
		{
			name:    "tab matches an AppKit tab button by subrole",
			role:    string(element.RoleRadioButton),
			subrole: string(element.RoleTabButton),
			allowed: []string{string(element.RoleTabButton)},
			want:    true,
		},
		{
			name:    "role matching still works without a subrole",
			role:    string(element.RoleButton),
			subrole: "",
			allowed: []string{string(element.RoleButton)},
			want:    true,
		},
		{
			name:    "plain text field does not match search_field",
			role:    string(element.RoleTextField),
			subrole: "",
			allowed: []string{string(element.RoleSearchField)},
			want:    false,
		},
		{
			name:    "unrelated subrole does not match",
			role:    string(element.RoleTextField),
			subrole: "AXSecureTextField",
			allowed: []string{string(element.RoleSearchField)},
			want:    false,
		},
		{
			// The filter is one yes or no per element, so a search field stays one hint
			// target with text_field and search_field both configured.
			name:    "text_field and search_field together still yield one match",
			role:    string(element.RoleTextField),
			subrole: string(element.RoleSearchField),
			allowed: []string{string(element.RoleTextField), string(element.RoleSearchField)},
			want:    true,
		},
		{
			name:    "empty filter matches nothing",
			role:    string(element.RoleTextField),
			subrole: string(element.RoleSearchField),
			allowed: nil,
			want:    false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			allowed := make(map[string]struct{}, len(testCase.allowed))
			for _, name := range testCase.allowed {
				allowed[name] = struct{}{}
			}

			info := NewElementInfo(testCase.role, testCase.subrole, "", image.Rectangle{})

			if got := info.matchesRoleFilter(allowed); got != testCase.want {
				t.Errorf(
					"matchesRoleFilter(role=%q, subrole=%q, allowed=%v) = %v, want %v",
					testCase.role, testCase.subrole, testCase.allowed, got, testCase.want,
				)
			}
		})
	}
}
