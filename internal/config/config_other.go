//go:build !darwin && !linux && !windows

package config

// applyPlatformDefaults is a no-op here. Semantic roles resolve to nothing
// without an accessibility vocabulary (see element.VocabularyForGOOS).
func applyPlatformDefaults(_ *Config) {}
