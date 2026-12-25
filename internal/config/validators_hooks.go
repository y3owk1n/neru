package config

import (
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/event"
)

// HookField is the configuration path of the hook for name.
func HookField(name event.Name) string {
	return "hooks.on_" + string(name)
}

// ValidateHooks checks every hook's steps. It warns when a Mission Control or
// sticky modifier hook is set but its feature is off, and when a quit hook has
// a non exec step.
func (c *Config) ValidateHooks(warnings *Warnings) error {
	for _, name := range event.All() {
		err := validateHookSteps(HookField(name), c.Hooks.Steps(name))
		if err != nil {
			return err
		}
	}

	if (len(c.Hooks.OnMissionControlActivated) > 0 ||
		len(c.Hooks.OnMissionControlDeactivated) > 0) &&
		!c.Hints.DetectMissionControl {
		warnings.Addf(
			"hooks.on_mission_control_activated/deactivated never run while " +
				"hints.detect_mission_control is false",
		)
	}

	for index, step := range c.Hooks.OnQuit {
		if !action.IsExecStep(step) {
			warnings.Addf("hooks.on_quit step %d never runs: only exec steps run on quit", index+1)
		}
	}

	if len(c.Hooks.OnStickyModifiers) > 0 && !c.StickyModifiers.Enabled {
		warnings.Addf(
			"hooks.on_sticky_modifiers never runs while sticky_modifiers.enabled is false",
		)
	}

	return nil
}
