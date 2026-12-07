package ax

// Settings is the config the accessibility backends read during a tree walk.
// The live *config.Config satisfies it, so reads allocate nothing per element.
type Settings interface {
	HintsMaxDepth() int
	ShouldIgnoreClickableCheckForApp(bundleID string) bool
	ShouldEnableVisibleCheckForApp(bundleID string) bool
}

// SettingsSource returns the current Settings, or an untyped nil when no config
// is loaded. Each reload must return a new comparable value (a pointer). The
// darwin backend clears its visible-check cache when the value changes.
type SettingsSource func() Settings
