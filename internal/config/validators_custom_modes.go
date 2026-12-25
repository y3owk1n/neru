package config

import (
	"maps"
	"slices"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// customModeField is the TOML path a declared mode is reported under.
func customModeField(name string) string {
	return "modes." + name
}

// ValidateCustomModes checks every [modes.<name>] declaration. The name must be
// valid for a mode command and not a built in mode's, and its per app
// overrides are checked like grid's, which has no mode fields.
//
// ValidateHotkeys checks the hotkey tables and the binding walks check their
// steps.
func (c *Config) ValidateCustomModes() error {
	for _, name := range slices.Sorted(maps.Keys(c.Modes)) {
		if !modecmd.ValidModeName(name) {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s: a mode name starts with a letter and continues with letters, digits, _ or -",
				customModeField(name),
			)
		}

		// Lookup resolves a built in name (and "idle" and "mode") first, so a
		// mode declared under it could never be entered.
		if _, builtIn := modecmd.LookupMode(name); builtIn {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s: %q is a built-in mode command and cannot be declared",
				customModeField(name),
				name,
			)
		}

		err := validateAppConfigsWithCallback(
			customModeField(name),
			c.Modes[name].AppConfigs,
			rejectModeSpecificFields(customModeField(name)),
		)
		if err != nil {
			return err
		}
	}

	return nil
}
