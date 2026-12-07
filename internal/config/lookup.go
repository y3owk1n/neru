package config

import (
	"errors"
	"math/bits"
	"strings"
)

// errModeBound stops BindsMode's walk at the first binding it finds.
var errModeBound = errors.New("mode bound")

// BindsMode reports whether any dispatchable action opens modeName: a global
// or per-mode binding, a per-app override, a hook or a macro body.
func (c *Config) BindsMode(modeName string) bool {
	err := c.eachBindingAction(func(_, actionStr string) error {
		if fields := strings.Fields(actionStr); len(fields) > 0 && fields[0] == modeName {
			return errModeBound
		}

		return nil
	})

	return errors.Is(err, errModeBound)
}

// HotkeysForModeAndApp returns a mode's hotkeys with bundleID's
// [[<mode>.app_configs]] overrides merged on top. Dispatch reads a Keymap from
// ResolveKeymap. Direct callers are validation.
func (c *Config) HotkeysForModeAndApp(
	modeName, bundleID string,
) map[string]StringOrStringArray {
	base := c.baseHotkeysForMode(modeName)
	if bundleID == "" {
		return base
	}

	appConfigs := c.Modes[modeName].AppConfigs
	if section, builtIn := c.modeSection(modeName); builtIn {
		if section.AppConfigs == nil {
			return base
		}

		appConfigs = *section.AppConfigs
	}

	appConfig := appConfigForBundleID(appConfigs, bundleID)

	if appConfig == nil || len(appConfig.Hotkeys) == 0 {
		return base
	}

	baseLen := len(base)
	appHotkeysLen := len(appConfig.Hotkeys)

	sum, carry := bits.Add(uint(baseLen), uint(appHotkeysLen), 0)
	maxInt := ^uint(0) >> 1

	size := baseLen
	if carry == 0 && sum <= maxInt {
		size = int(sum)
	}

	merged := make(map[string]StringOrStringArray, size)
	for key, actions := range base {
		copied := make(StringOrStringArray, len(actions))
		copy(copied, actions)
		merged[key] = copied
	}

	for key, actions := range appConfig.Hotkeys {
		canonicalKey := FindNormalizedMapKey(merged, key, c.General.PrimaryModifier)
		if len(actions) == 1 && actions[0] == DisabledSentinel {
			delete(merged, canonicalKey)

			continue
		}

		delete(merged, canonicalKey)

		copied := make(StringOrStringArray, len(actions))
		copy(copied, actions)
		merged[key] = copied
	}

	return merged
}

// GlobalHotkeysForApp returns [hotkeys] with bundleID's [[app_configs]]
// hotkeys merged on top. __disabled__ removes a base binding. Without a match
// it returns the base bindings.
func (c *Config) GlobalHotkeysForApp(bundleID string) map[string][]string {
	base := c.Hotkeys.Bindings
	if bundleID == "" || !c.HasGlobalAppHotkeyOverrides() {
		return base
	}

	appConfig := appConfigForBundleID(c.AppConfigs, bundleID)
	if appConfig == nil || len(appConfig.Hotkeys) == 0 {
		return base
	}

	merged := make(map[string][]string, len(base))
	for key, actions := range base {
		copied := make([]string, len(actions))
		copy(copied, actions)
		merged[key] = copied
	}

	for key, sosa := range appConfig.Hotkeys {
		canonicalKey := FindNormalizedMapKey(merged, key, c.General.PrimaryModifier)
		if len(sosa) == 1 && sosa[0] == DisabledSentinel {
			delete(merged, canonicalKey)

			continue
		}

		delete(merged, canonicalKey)
		merged[key] = []string(sosa)
	}

	return merged
}

// HasGlobalAppHotkeyOverrides reports whether any [[app_configs]] entry binds
// a hotkey. When false, callers can skip asking which app is focused.
func (c *Config) HasGlobalAppHotkeyOverrides() bool {
	return hasAppHotkeyOverrides(c.AppConfigs)
}

// HasAppHotkeyOverrides reports whether any [[hints.app_configs]] entry binds
// a hotkey. When false, callers can skip asking which app is focused.
func (c *HintsConfig) HasAppHotkeyOverrides() bool {
	return hasAppHotkeyOverrides(c.AppConfigs)
}

// HasAppHotkeyOverrides reports whether any [[grid.app_configs]] entry has a
// non-empty Hotkeys map.
func (c *GridConfig) HasAppHotkeyOverrides() bool {
	return hasAppHotkeyOverrides(c.AppConfigs)
}

// HasAppHotkeyOverrides reports whether any [[recursive_grid.app_configs]] entry has a
// non-empty Hotkeys map.
func (c *RecursiveGridConfig) HasAppHotkeyOverrides() bool {
	return hasAppHotkeyOverrides(c.AppConfigs)
}

// HasAppHotkeyOverrides reports whether any [[scroll.app_configs]] entry has a
// non-empty Hotkeys map.
func (c *ScrollConfig) HasAppHotkeyOverrides() bool {
	return hasAppHotkeyOverrides(c.AppConfigs)
}

// CustomModeIndicators maps declared mode names to their indicator labels.
// Modes without one are left out, so the overlay draws nothing.
func (c *Config) CustomModeIndicators() map[string]string {
	labels := make(map[string]string, len(c.Modes))

	for name, mode := range c.Modes {
		if mode.Indicator != "" {
			labels[name] = mode.Indicator
		}
	}

	return labels
}

// HasAppHotkeyOverrides reports whether any [[modes.<name>.app_configs]] entry
// binds a hotkey. When false, the keymap can skip asking which app is focused.
func (m CustomModeConfig) HasAppHotkeyOverrides() bool {
	return hasAppHotkeyOverrides(m.AppConfigs)
}

// AppConfigForBundleID returns the declared mode's app config for bundleID,
// or nil.
func (m CustomModeConfig) AppConfigForBundleID(bundleID string) *AppConfig {
	return appConfigForBundleID(m.AppConfigs, bundleID)
}

// AppConfigForBundleID returns the hints app config for bundleID, or nil.
func (c *HintsConfig) AppConfigForBundleID(bundleID string) *AppConfig {
	return appConfigForBundleID(c.AppConfigs, bundleID)
}

// AppConfigForBundleID returns the grid app config for bundleID, or nil.
func (c *GridConfig) AppConfigForBundleID(bundleID string) *AppConfig {
	return appConfigForBundleID(c.AppConfigs, bundleID)
}

// HasAppHotkeyOverrides reports whether any [[bisect.app_configs]] entry has a
// non-empty Hotkeys map.
func (c *BisectConfig) HasAppHotkeyOverrides() bool {
	return hasAppHotkeyOverrides(c.AppConfigs)
}

// HasAppCaptureScopeOverrides reports whether any [[bisect.app_configs]]
// entry sets a capture scope. When false, activation can skip asking which
// app is focused.
func (c *BisectConfig) HasAppCaptureScopeOverrides() bool {
	return hasAppCaptureScopeOverrides(c.AppConfigs)
}

// CaptureScopeForApp returns the region bisect starts from for bundleID: the
// app's capture_scope if set, else the section's.
func (c *BisectConfig) CaptureScopeForApp(bundleID string) string {
	return captureScopeForApp(c.AppConfigForBundleID(bundleID), c.CaptureScope)
}

// HasAppCaptureScopeOverrides reports whether any [[grid.app_configs]] entry
// sets a capture scope.
func (c *GridConfig) HasAppCaptureScopeOverrides() bool {
	return hasAppCaptureScopeOverrides(c.AppConfigs)
}

// CaptureScopeForApp returns the region the grid covers for bundleID: the
// app's capture_scope if set, else the section's.
func (c *GridConfig) CaptureScopeForApp(bundleID string) string {
	return captureScopeForApp(c.AppConfigForBundleID(bundleID), c.CaptureScope)
}

// HasAppCaptureScopeOverrides reports whether any
// [[recursive_grid.app_configs]] entry sets a capture scope.
func (c *RecursiveGridConfig) HasAppCaptureScopeOverrides() bool {
	return hasAppCaptureScopeOverrides(c.AppConfigs)
}

// CaptureScopeForApp returns the region the first recursive grid level covers
// for bundleID: the app's capture_scope if set, else the section's.
func (c *RecursiveGridConfig) CaptureScopeForApp(bundleID string) string {
	return captureScopeForApp(c.AppConfigForBundleID(bundleID), c.CaptureScope)
}

// hasAppCaptureScopeOverrides reports whether any entry sets a capture scope.
func hasAppCaptureScopeOverrides(appConfigs []AppConfig) bool {
	for idx := range appConfigs {
		if appConfigs[idx].CaptureScope != "" {
			return true
		}
	}

	return false
}

// captureScopeForApp returns the app's capture scope if set, else
// sectionScope.
func captureScopeForApp(appConfig *AppConfig, sectionScope string) string {
	if appConfig != nil && appConfig.CaptureScope != "" {
		return appConfig.CaptureScope
	}

	return sectionScope
}

// AppConfigForBundleID returns the bisect app config for bundleID, or nil.
func (c *BisectConfig) AppConfigForBundleID(bundleID string) *AppConfig {
	return appConfigForBundleID(c.AppConfigs, bundleID)
}

// AppConfigForBundleID returns the recursive grid app config for bundleID,
// or nil.
func (c *RecursiveGridConfig) AppConfigForBundleID(bundleID string) *AppConfig {
	return appConfigForBundleID(c.AppConfigs, bundleID)
}

// AppConfigForBundleID returns the scroll app config for bundleID, or nil.
func (c *ScrollConfig) AppConfigForBundleID(bundleID string) *AppConfig {
	return appConfigForBundleID(c.AppConfigs, bundleID)
}

// HasAppHotkeyOverrides reports whether any [[vim.app_configs]] entry binds a
// hotkey.
func (c *VimConfig) HasAppHotkeyOverrides() bool {
	return hasAppHotkeyOverrides(c.AppConfigs)
}

// HasAppCaptureScopeOverrides reports whether any [[vim.app_configs]] entry
// sets a capture scope. When false, activation can skip asking which app is
// focused.
func (c *VimConfig) HasAppCaptureScopeOverrides() bool {
	return hasAppCaptureScopeOverrides(c.AppConfigs)
}

// CaptureScopeForApp returns what vim mode reads for bundleID: the app's
// capture_scope if set, else the section's.
func (c *VimConfig) CaptureScopeForApp(bundleID string) string {
	return captureScopeForApp(c.AppConfigForBundleID(bundleID), c.CaptureScope)
}

// AppConfigForBundleID returns the vim app config for bundleID, or nil.
func (c *VimConfig) AppConfigForBundleID(bundleID string) *AppConfig {
	return appConfigForBundleID(c.AppConfigs, bundleID)
}
