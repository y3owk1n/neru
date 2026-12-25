package config

import (
	"strings"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// ValidateModeCommands parses every mode command with the runtime grammar, so
// a bad flag fails at load. It refuses bindings that could never run (unknown
// flag, bad value) and warns about ones that run minus a flag (ADR 0002).
//
// Nested steps (--on-exit, "run") get only their command checked, by
// validateHotkeyActionString. The runtime parses their flags.
func (c *Config) ValidateModeCommands(warnings *Warnings) error {
	return c.eachBindingAction(func(field, actionStr string) error {
		mode, args, isModeCommand := parseModeCommand(actionStr)
		if !isModeCommand {
			return nil
		}

		activation, reported, err := modecmd.Diagnose(mode, args)
		if err != nil {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s: %s",
				field,
				derrors.Message(err),
			)
		}

		err = c.refuseUndeclared(field, activation)
		if err != nil {
			return err
		}

		for _, warning := range reported {
			warnings.Addf("%s: %s", field, derrors.Message(warning))
		}

		return nil
	})
}

// checkDeclaredMode refuses a nested step that enters an undeclared mode.
// ValidateModeCommands checks top level steps.
func (c *Config) checkDeclaredMode(field, step string) error {
	mode, args, isModeCommand := parseModeCommand(step)
	if !isModeCommand || mode != domain.ModeCustom {
		return nil
	}

	activation, _, err := modecmd.Diagnose(mode, args)
	if err != nil {
		return derrors.Newf(derrors.CodeInvalidConfig, "%s: %s", field, derrors.Message(err))
	}

	return c.refuseUndeclared(field, activation)
}

// refuseUndeclared refuses a custom activation naming a mode the config
// doesn't declare.
func (c *Config) refuseUndeclared(field string, activation modecmd.Activation) error {
	if activation.Mode != domain.ModeCustom {
		return nil
	}

	if _, declared := c.Modes[activation.Name]; declared {
		return nil
	}

	return derrors.Newf(
		derrors.CodeInvalidConfig,
		"%s: %s",
		field,
		derrors.Message(modecmd.NotDeclared(activation.Name)),
	)
}

// parseModeCommand splits a step into its mode and arguments, using
// SplitStepArgs like the daemon. It returns false for a step that isn't a mode
// command.
func parseModeCommand(actionStr string) (domain.Mode, []string, bool) {
	step := strings.TrimSpace(actionStr)

	// A step with a macro placeholder is checked once expanded.
	if hasPlaceholder(step) {
		return domain.ModeIdle, nil, false
	}

	tokens := SplitStepArgs(step)
	if len(tokens) == 0 {
		return domain.ModeIdle, nil, false
	}

	mode, isMode := modecmd.LookupMode(tokens[0])
	if !isMode {
		return domain.ModeIdle, nil, false
	}

	return mode, tokens[1:], true
}

// hasPlaceholder reports whether a step is written with a macro argument in it.
func hasPlaceholder(step string) bool {
	found := false

	eachPlaceholder(step, func(_, _, _ int) { found = true })

	return found
}
