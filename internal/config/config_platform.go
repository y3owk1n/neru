package config

// DefaultConfig returns the default configuration for the current platform,
// with the derived values resolved.
func DefaultConfig() *Config {
	cfg := newDefaultConfig()
	applyPlatformDefaults(cfg)
	cfg.ResolveDerived()

	return cfg
}

// DefaultConfigForDecoding returns the platform defaults used as the TOML
// decode target, with no derived values. Resolved grid labels here would look
// user-written and survive a decoded grid.characters.
func DefaultConfigForDecoding() *Config {
	cfg := newDefaultConfig()
	applyPlatformDefaults(cfg)

	return cfg
}

// PlatformDefaultConfig returns the platform defaults with theme colors
// unresolved. The loader merges the user's file on top and resolves themes
// after.
func PlatformDefaultConfig() *Config {
	cfg := newDefaultConfig()
	applyPlatformDefaults(cfg)

	return cfg
}
