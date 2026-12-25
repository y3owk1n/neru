package config

import (
	"math/bits"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

// IsAppExcluded checks if the given bundle ID is in the excluded apps list.
func (c *Config) IsAppExcluded(bundleID string) bool {
	if bundleID == "" {
		return false
	}

	// Case-insensitive match.
	bundleID = strings.ToLower(strings.TrimSpace(bundleID))

	for _, excludedApp := range c.General.ExcludedApps {
		excludedApp = strings.ToLower(strings.TrimSpace(excludedApp))
		if excludedApp == bundleID {
			return true
		}
	}

	return false
}

// MergedForApp returns a copy of the HintsConfig with the app's
// [[hints.app_configs]] entry merged on top. Unset fields inherit from
// [hints]. Hotkeys merge per key in HotkeysForModeAndApp.
func (c *HintsConfig) MergedForApp(bundleID string) HintsConfig {
	appConfig := c.AppConfigForBundleID(bundleID)

	merged := *c // shallow copy

	if appConfig == nil {
		// No app config: still filter empty roles from the base.
		if hasEmptyRoles(merged.ClickableRoles) {
			merged.ClickableRoles = mergeClickableRoles(merged.ClickableRoles, nil)
		}

		return merged
	}

	if appConfig.Strategy != "" {
		merged.Strategy = appConfig.Strategy
	}

	if appConfig.CaptureScope != "" {
		merged.CaptureScope = appConfig.CaptureScope
	}

	if appConfig.LabelDirection != "" {
		merged.LabelDirection = appConfig.LabelDirection
	}

	if appConfig.IgnoreClickableCheck != nil {
		merged.IgnoreClickableCheck = *appConfig.IgnoreClickableCheck
	}

	if appConfig.VisibleCheckEnabled != nil {
		merged.VisibleCheckEnabled = *appConfig.VisibleCheckEnabled
	}

	// Always rebuild, dropping blank entries and duplicates.
	merged.ClickableRoles = mergeClickableRoles(
		merged.ClickableRoles,
		appConfig.AdditionalClickable,
	)

	return merged
}

// ClickableRolesForApp returns the clickable roles for a specific app bundle ID.
func (c *Config) ClickableRolesForApp(bundleID string) []string {
	return c.Hints.ClickableRolesForApp(bundleID)
}

// ShouldIgnoreClickableCheckForApp reports whether the clickable check is
// skipped for bundleID, after app overrides.
func (c *Config) ShouldIgnoreClickableCheckForApp(bundleID string) bool {
	return c.Hints.MergedForApp(bundleID).IgnoreClickableCheck
}

// ShouldEnableVisibleCheckForApp reports whether the visibility hit test runs
// for bundleID, after app overrides.
func (c *Config) ShouldEnableVisibleCheckForApp(bundleID string) bool {
	return c.Hints.MergedForApp(bundleID).VisibleCheckEnabled
}

// HintsMaxDepth returns hints.max_depth, the default accessibility walk depth.
func (c *Config) HintsMaxDepth() int {
	return c.Hints.MaxDepth
}

// hasEmptyRoles reports whether roles has a blank entry.
func hasEmptyRoles(roles []string) bool {
	for _, role := range roles {
		if strings.TrimSpace(role) == "" {
			return true
		}
	}

	return false
}

// mergeClickableRoles returns base then additional, trimmed, without blanks
// or duplicates, in order.
func mergeClickableRoles(base, additional []string) []string {
	baseLen := len(base)
	additionalLen := len(additional)

	sum, carry := bits.Add(uint(baseLen), uint(additionalLen), 0)
	maxInt := ^uint(0) >> 1

	size := baseLen
	if carry == 0 && sum <= maxInt {
		size = int(sum)
	}

	seen := make(map[string]struct{}, size)
	result := make([]string, 0, size)

	for _, role := range base {
		trimmed := strings.TrimSpace(role)
		if trimmed == "" {
			continue
		}

		if _, exists := seen[trimmed]; !exists {
			seen[trimmed] = struct{}{}
			result = append(result, trimmed)
		}
	}

	for _, role := range additional {
		trimmed := strings.TrimSpace(role)
		if trimmed == "" {
			continue
		}

		if _, exists := seen[trimmed]; !exists {
			seen[trimmed] = struct{}{}
			result = append(result, trimmed)
		}
	}

	return result
}

// ClickableRolesForApp returns the native role names to hint for bundleID.
// It merges app overrides, adds menu bar and dock roles when enabled, then
// resolves the list for the current platform.
func (c *HintsConfig) ClickableRolesForApp(bundleID string) []string {
	merged := c.MergedForApp(bundleID)

	if merged.IncludeMenubarHints {
		merged.ClickableRoles = append(merged.ClickableRoles, RoleMenuBarItem)
	}

	if merged.IncludeDockHints {
		merged.ClickableRoles = append(merged.ClickableRoles, RoleDockItem)
	}

	return element.ResolveRolesForCurrentPlatform(merged.ClickableRoles).Native
}

// ResolvedClickableRoles returns the native accessibility role names for the
// root hints config, without app-specific overrides.
func (c *HintsConfig) ResolvedClickableRoles() []string {
	return element.ResolveRolesForCurrentPlatform(c.ClickableRoles).Native
}

// StrategyForApp returns the element detection strategy for bundleID, after
// app overrides.
func (c *HintsConfig) StrategyForApp(bundleID string) string {
	return c.MergedForApp(bundleID).Strategy
}

// CaptureScopeForApp returns the region capture strategies scan for
// bundleID, after app overrides.
func (c *HintsConfig) CaptureScopeForApp(bundleID string) string {
	return c.MergedForApp(bundleID).CaptureScope
}
