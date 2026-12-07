package config

import (
	"slices"
	"testing"
)

// These call the unexported form that takes a platform, to run each
// platform's rules on any host. On macOS each semantic role has an AX name.
const (
	goosDarwin  = "darwin"
	goosLinux   = "linux"
	goosWindows = "windows"
)

// testRoleButton resolves on every platform.
const testRoleButton = "button"

func TestConfig_UnresolvableRoles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		goos  string
		roles []string
		want  []string
	}{
		{
			// AT-SPI has no disclosure triangle, and the other two resolve.
			name:  "a role AT-SPI cannot express",
			goos:  goosLinux,
			roles: []string{testRoleButton, "disclosure", "link"},
			want: []string{
				`hints.clickable_roles: "disclosure" has no equivalent on linux and is ignored`,
			},
		},
		{
			// UI Automation has neither. Each is reported separately.
			name:  "two roles UI Automation cannot express",
			goos:  goosWindows,
			roles: []string{"menu_button", testRoleButton, "switch"},
			want: []string{
				`hints.clickable_roles: "menu_button" has no equivalent on windows and is ignored`,
				`hints.clickable_roles: "switch" has no equivalent on windows and is ignored`,
			},
		},
		{
			name:  "roles this platform can express",
			goos:  goosLinux,
			roles: []string{testRoleButton, "link", "text_field"},
			want:  nil,
		},
		{
			// Native entries for another platform let one config serve
			// several machines, so they stay silent.
			name:  "a native entry belonging to another platform",
			goos:  goosDarwin,
			roles: []string{testRoleButton, "atspi:push button", "uia:Button"},
			want:  nil,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfg := DefaultConfig()
			cfg.Hints.ClickableRoles = testCase.roles

			warnings := &Warnings{}
			cfg.warnUnresolvableClickableRoles(warnings, testCase.goos)

			if got := warnings.Messages(); !slices.Equal(got, testCase.want) {
				t.Errorf("warnings = %q, want %q", got, testCase.want)
			}
		})
	}
}

// TestConfig_UnresolvableRolesDefaults is needed because some shipped roles
// resolve to nothing on Linux and Windows.
func TestConfig_UnresolvableRolesDefaults(t *testing.T) {
	t.Parallel()

	for _, goos := range []string{goosDarwin, goosLinux, goosWindows} {
		t.Run(goos, func(t *testing.T) {
			t.Parallel()

			warnings := &Warnings{}
			DefaultConfig().warnUnresolvableClickableRoles(warnings, goos)

			if got := warnings.Messages(); len(got) > 0 {
				t.Errorf("warnings = %q, want none for the shipped roles", got)
			}
		})
	}
}

func TestConfig_UnresolvableAppRoles(t *testing.T) {
	t.Parallel()

	cfg := DefaultConfig()
	cfg.Hints.AppConfigs = []AppConfig{
		{
			BundleID:            "com.apple.Safari",
			AdditionalClickable: []string{testRoleButton, "toolbar_button"},
		},
		{
			BundleID:            "com.apple.Terminal",
			AdditionalClickable: []string{"disclosure"},
		},
	}

	warnings := &Warnings{}
	cfg.warnUnresolvableClickableRoles(warnings, goosLinux)

	want := []string{
		`hints.app_configs[0].additional_clickable_roles: ` +
			`"toolbar_button" has no equivalent on linux and is ignored`,
		`hints.app_configs[1].additional_clickable_roles: ` +
			`"disclosure" has no equivalent on linux and is ignored`,
	}
	if got := warnings.Messages(); !slices.Equal(got, want) {
		t.Errorf("warnings = %q, want %q", got, want)
	}
}
