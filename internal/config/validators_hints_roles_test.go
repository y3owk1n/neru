package config_test

import (
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
)

func TestValidateWithWarnings_SupportedRoles(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.Hints.ClickableRoles = []string{TestRoleButton, TestRoleLink}
	cfg.Hints.AppConfigs = []config.AppConfig{{
		BundleID:            bundleExample,
		AdditionalClickable: []string{TestRoleTextField},
	}}

	warnings := &config.Warnings{}

	err := cfg.ValidateWithWarnings(warnings, config.WrittenConfig{})
	if err != nil {
		t.Fatalf("ValidateWithWarnings() refused a resolvable configuration: %v", err)
	}

	if got := warnings.Messages(); len(got) > 0 {
		t.Errorf("warnings = %q, want none", got)
	}
}

func TestValidateWithWarnings_UnknownRole(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.Hints.ClickableRoles = []string{TestRoleButton, "AXButton"}

	warnings := &config.Warnings{}

	err := cfg.ValidateWithWarnings(warnings, config.WrittenConfig{})
	if err == nil {
		t.Fatal("ValidateWithWarnings() accepted a role name nothing recognizes")
	}

	if got := err.Error(); !strings.Contains(got, `unknown role "AXButton"`) {
		t.Errorf("error = %q, want it to name the unknown role", got)
	}

	if got := warnings.Messages(); len(got) > 0 {
		t.Errorf("warnings = %q, want none alongside a refusal", got)
	}
}

func TestValidateWithWarnings_UnknownAppRole(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.Hints.AppConfigs = []config.AppConfig{
		{
			BundleID:            bundleExample,
			AdditionalClickable: []string{TestRoleTextField},
		},
		{
			BundleID:            bundleOther,
			AdditionalClickable: []string{"AXButton"},
		},
	}

	err := cfg.ValidateWithWarnings(&config.Warnings{}, config.WrittenConfig{})
	if err == nil {
		t.Fatal("ValidateWithWarnings() accepted a role name nothing recognizes")
	}

	want := `hints.app_configs[1].additional_clickable_roles: unknown role "AXButton"`
	if got := err.Error(); !strings.Contains(got, want) {
		t.Errorf("error = %q, want it to contain %q", got, want)
	}
}
