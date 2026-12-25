package modeindicator

import "github.com/y3owk1n/neru/v2/internal/config"

// customModeConfig returns the indicator config of a declared mode, or nil if
// no declaration gave mode a label. Declared modes have no
// [mode_indicator.<name>] section, so colors stay zero and fall back to
// [mode_indicator.ui]. Enabled is always true for a declared label.
func customModeConfig(customLabels map[string]string, mode string) *config.ModeIndicatorModeConfig {
	label, declared := customLabels[mode]
	if !declared {
		return nil
	}

	return &config.ModeIndicatorModeConfig{Enabled: true, Text: label}
}
