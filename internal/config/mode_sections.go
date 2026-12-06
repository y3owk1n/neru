package config

import "strings"

// ModeSection holds the parts of a built-in mode's section that code reading
// across modes uses: its name, enabled switch, hotkey table and per-app
// entries. The fields point into the Config, so writing through one writes the
// section.
type ModeSection struct {
	Name string
	// Enabled is nil for a mode with no switch, which is always enabled.
	Enabled *bool
	Hotkeys *map[string]StringOrStringArray
	// AppConfigs is nil for a mode that takes no per-app entries.
	AppConfigs *[]AppConfig
}

// ModeSections lists every built-in mode's section, in the order validation
// reports them. Declared modes live in Modes and are not listed.
func (c *Config) ModeSections() []ModeSection {
	return []ModeSection{
		{ModeNameHints, &c.Hints.Enabled, &c.Hints.Hotkeys, &c.Hints.AppConfigs},
		{ModeNameGrid, &c.Grid.Enabled, &c.Grid.Hotkeys, &c.Grid.AppConfigs},
		{
			ModeNameRecursiveGrid,
			&c.RecursiveGrid.Enabled,
			&c.RecursiveGrid.Hotkeys,
			&c.RecursiveGrid.AppConfigs,
		},
		{ModeNameBisect, &c.Bisect.Enabled, &c.Bisect.Hotkeys, &c.Bisect.AppConfigs},
		{ModeNameScroll, nil, &c.Scroll.Hotkeys, &c.Scroll.AppConfigs},
		{ModeNameMonitorSelect, &c.MonitorSelect.Enabled, &c.MonitorSelect.Hotkeys, nil},
		{ModeNameVim, &c.Vim.Enabled, &c.Vim.Hotkeys, &c.Vim.AppConfigs},
	}
}

// modeSection is the built-in section named name, if there is one.
func (c *Config) modeSection(name string) (ModeSection, bool) {
	for _, section := range c.ModeSections() {
		if section.Name == name {
			return section, true
		}
	}

	return ModeSection{}, false
}

// appConfigForBundleID is the entry for bundleID, nil when none matches.
// Bundle IDs match case-insensitively after trimming whitespace, for every
// section.
func appConfigForBundleID(appConfigs []AppConfig, bundleID string) *AppConfig {
	lowerBundleID := strings.ToLower(strings.TrimSpace(bundleID))

	for idx := range appConfigs {
		if strings.ToLower(strings.TrimSpace(appConfigs[idx].BundleID)) == lowerBundleID {
			return &appConfigs[idx]
		}
	}

	return nil
}

// hasAppHotkeyOverrides reports whether any entry binds a hotkey.
func hasAppHotkeyOverrides(appConfigs []AppConfig) bool {
	for idx := range appConfigs {
		if len(appConfigs[idx].Hotkeys) > 0 {
			return true
		}
	}

	return false
}
