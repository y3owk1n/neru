package config

// WrittenConfig is the config as the user wrote it, before derivation. A
// warning about a derived field uses it to tell a value the user typed from one
// [Config.ResolveDerived] filled in, so it can name the line to fix.
//
// It holds the defaults, platform layer, config file and override file. A
// field counts as written when it is not blank. That holds only while derived
// options default to blank (internal/config/AGENTS.md,
// TestConfigDefaults_GridLabelsBlank). Only the load builds
// one, on [LoadResult.Written].
//
// The zero value knows nothing. [Config.Validate] and callers that never loaded
// a file pass it, and the warnings fall back to comparing resolved against
// inferred values.
type WrittenConfig struct {
	cfg *Config
}

// AsWritten wraps cfg as the config the user wrote. A nil cfg gives the zero
// value.
func AsWritten(cfg *Config) WrittenConfig {
	return WrittenConfig{cfg: cfg}
}

// wroteDerived reports whether the user wrote the derived field read selects.
// For a derived field a blank value means "infer". With nothing written to
// consult it guesses from resolved != inferred (#1281).
//
// Blank means `== ""` with no trim, matching domain/grid.settleLabels. A label
// of one space counts as written and gets its own untypeable warning.
func (w WrittenConfig) wroteDerived(read func(*Config) string, resolved, inferred string) bool {
	if w.cfg == nil {
		return resolved != inferred
	}

	return read(w.cfg) != ""
}
