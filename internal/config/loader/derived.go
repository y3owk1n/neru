package loader

import (
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// ResolveDerived turns the written config into the running one. It runs
// config.ResolveDerived, then drops launcher bindings for disabled modes, which
// is the loader's job. Other derivations belong in config.ResolveDerived where
// the guardrail sees them.
func ResolveDerived(cfg *config.Config) {
	cfg.ResolveDerived()
	removeLauncherBindingsForDisabledModes(cfg)
}

// ApplyFieldChange applies one `neru config set` and returns the running and
// written configs.
//
// The change goes on the written config, where derived fields are still blank.
// On the running config a new grid.characters would keep the old derived
// labels, and the same goes for theme derived colors.
//
// written isn't modified, since validation can still reject the change.
func ApplyFieldChange(
	written *config.Config,
	key, value string,
) (*config.Config, *config.Config, error) {
	newWritten, copyErr := DeepCopyConfig(written)
	if copyErr != nil {
		return nil, nil, derrors.Wrap(
			copyErr,
			derrors.CodeSerializationFailed,
			"copy the written configuration to change it",
		)
	}

	setErr := SetField(newWritten, key, value)
	if setErr != nil {
		return nil, nil, setErr
	}

	running, runningErr := DeepCopyConfig(newWritten)
	if runningErr != nil {
		return nil, nil, derrors.Wrap(
			runningErr,
			derrors.CodeSerializationFailed,
			"copy the written configuration to derive from it",
		)
	}

	ResolveDerived(running)

	return running, newWritten, nil
}

// derive snapshots the written config, then resolves cfg in place. The
// snapshot is a copy because resolving overwrites the fields it records.
func derive(cfg *config.Config) (*config.Config, error) {
	written, copyErr := DeepCopyConfig(cfg)
	if copyErr != nil {
		return nil, derrors.Wrap(
			copyErr,
			derrors.CodeSerializationFailed,
			"snapshot the written configuration",
		)
	}

	ResolveDerived(cfg)

	return written, nil
}
