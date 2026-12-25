package modecmd

import "github.com/y3owk1n/neru/v2/internal/domain"

// Diagnose reads a mode command like [Parse] for config loading. The error
// means the command can't run (unknown flag, bad value) and fails the load.
// Warnings mean it runs but ignores something, and the config still loads
// (ADR 0002). Messages match [Parse].
//
// The activation is returned so config can check that a custom activation's
// declared mode exists.
func Diagnose(mode domain.Mode, args []string) (Activation, []error, error) {
	activation, unsupported, err := read(mode, args)
	if err != nil {
		return Activation{}, nil, err
	}

	// A bad value wins over an inert flag.
	valueErr := validateValues(activation)
	if valueErr != nil {
		return Activation{}, nil, valueErr
	}

	warnings := make([]error, 0, len(unsupported))

	for _, name := range unsupported {
		warnings = append(warnings, notAccepted(mode, name))
	}

	return activation, append(warnings, unmetDependencies(activation)...), nil
}
