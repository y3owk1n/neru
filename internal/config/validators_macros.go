package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/event"
)

// ValidateMacros checks the [macros] table and every macro call. Calls are
// checked at load since a bad name at runtime only logs. Definitions go first
// so a broken definition is reported as such, not as an arity mismatch.
func (c *Config) ValidateMacros() error {
	for name, steps := range c.Macros {
		err := validateMacroDefinition(name, steps)
		if err != nil {
			return err
		}
	}

	return c.eachBindingAction(func(field, actionStr string) error {
		return c.validateMacroCall(field, actionStr)
	})
}

// validateMacroDefinition checks one entry of the [macros] table.
func validateMacroDefinition(name string, steps []string) error {
	if !IsValidMacroName(name) {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"macros.%s is not a valid macro name: use letters, digits, '_' and '-', starting with a letter",
			name,
		)
	}

	if len(steps) == 0 {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"macros.%s must have at least one step",
			name,
		)
	}

	for idx, step := range steps {
		field := fmt.Sprintf("macros.%s[%d]", name, idx)

		if strings.TrimSpace(step) == "" {
			return derrors.Newf(derrors.CodeInvalidConfig, "%s must not be empty", field)
		}

		// Placeholders stay in. They only appear in flag values, which this
		// check skips.
		err := validateHotkeyActionString(step)
		if err != nil {
			return derrors.Wrapf(err, derrors.CodeInvalidConfig, "%s", field)
		}
	}

	return nil
}

// maxValidatedNesting matches the runtime nesting limit. Deeper sequences are
// refused when they run.
const maxValidatedNesting = 5

// validateMacroCall checks one action string and the steps nested in it, the
// steps of a "run" and of a mode command's --on-exit.
func (c *Config) validateMacroCall(field, actionStr string) error {
	return c.validateActionStep(field, actionStr, 0)
}

// validateActionStep checks one step and the steps nested in it.
func (c *Config) validateActionStep(field, step string, depth int) error {
	if depth >= maxValidatedNesting {
		return nil
	}

	if stepCommand(step) == CmdRun {
		for _, nested := range SplitStepArgs(strings.TrimSpace(step))[1:] {
			err := c.validateActionStep(field, nested, depth+1)
			if err != nil {
				return err
			}
		}

		return nil
	}

	for _, nested := range onExitSteps(step) {
		err := c.validateActionStep(field, nested, depth+1)
		if err != nil {
			return err
		}
	}

	// Nested steps are only reached by this walk, so check their command and
	// any declared mode here. ValidateModeCommands checks top level ones.
	if depth > 0 {
		err := validateHotkeyActionString(step)
		if err != nil {
			return derrors.Wrapf(err, derrors.CodeInvalidConfig, "%s", field)
		}

		err = c.checkDeclaredMode(field, step)
		if err != nil {
			return err
		}
	}

	return c.checkMacroCall(field, step)
}

// stepCommand returns the command word of a step, ignoring its arguments.
func stepCommand(step string) string {
	fields := strings.Fields(strings.TrimSpace(step))
	if len(fields) == 0 {
		return ""
	}

	return fields[0]
}

// onExitSteps returns the steps in a mode command's --on-exit flags, spaced or
// "=" form. The flag repeats.
func onExitSteps(step string) []string {
	if !strings.Contains(step, OnExitFlag) {
		return nil
	}

	tokens := SplitStepArgs(strings.TrimSpace(step))

	var steps []string

	for idx := 0; idx < len(tokens); idx++ {
		switch {
		case tokens[idx] == OnExitFlag && idx+1 < len(tokens):
			idx++

			steps = append(steps, tokens[idx])
		case strings.HasPrefix(tokens[idx], OnExitFlag+"="):
			steps = append(steps, strings.TrimPrefix(tokens[idx], OnExitFlag+"="))
		}
	}

	return steps
}

// checkMacroCall checks one macro call step. Other steps pass.
func (c *Config) checkMacroCall(field, actionStr string) error {
	name, args, isCall := ParseMacroCall(actionStr)
	if !isCall {
		return nil
	}

	if name == "" {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"%s: macro requires a name (e.g. \"macro window_click 100 70\")",
			field,
		)
	}

	steps, defined := c.Macros[name]
	if !defined {
		return derrors.Newf(derrors.CodeInvalidConfig, "%s: no macro named %q", field, name)
	}

	arity := MacroArity(steps)
	if len(args) != arity {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"%s: macro %q takes %d argument(s), got %d",
			field,
			name,
			arity,
			len(args),
		)
	}

	return nil
}

// eachBindingAction calls visit for every action string the config can
// dispatch: global and mode bindings, their per app overrides, hooks and macro
// bodies.
func (c *Config) eachBindingAction(visit func(field, actionStr string) error) error {
	for key, actions := range c.Hotkeys.Bindings {
		err := visitActions("hotkeys."+key, actions, visit)
		if err != nil {
			return err
		}
	}

	for idx, appConfig := range c.AppConfigs {
		field := fmt.Sprintf("app_configs[%d].hotkeys", idx)

		err := visitTable(field, appConfig.Hotkeys, visit)
		if err != nil {
			return err
		}
	}

	for _, mode := range c.modeBindingTables() {
		err := visitTable(mode.field, mode.table, visit)
		if err != nil {
			return err
		}
	}

	// The deprecated [hints] Mission Control hooks run like any binding.
	hooks := []struct {
		steps []string
		field string
	}{
		{field: "hints.on_mission_control_activated", steps: c.Hints.OnMissionControlActivated},
		{field: "hints.on_mission_control_deactivated", steps: c.Hints.OnMissionControlDeactivated},
	}

	for _, hook := range hooks {
		err := visitActions(hook.field, hook.steps, visit)
		if err != nil {
			return err
		}
	}

	for _, name := range event.All() {
		err := visitActions(HookField(name), c.Hooks.Steps(name), visit)
		if err != nil {
			return err
		}
	}

	for name, steps := range c.Macros {
		err := visitActions("macros."+name, steps, visit)
		if err != nil {
			return err
		}
	}

	return nil
}

// modeBindingTable names one table of bindings for reporting.
type modeBindingTable struct {
	table map[string]StringOrStringArray
	field string
}

// modeBindingTables lists every per mode binding table, per app overrides
// included.
func (c *Config) modeBindingTables() []modeBindingTable {
	type appTable struct {
		configs  []AppConfig
		modeName string
	}

	sections := c.ModeSections()
	tables := make([]modeBindingTable, 0, len(sections))
	appTables := make([]appTable, 0, len(sections))

	for _, section := range sections {
		tables = append(
			tables,
			modeBindingTable{field: section.Name + ".hotkeys", table: *section.Hotkeys},
		)

		if section.AppConfigs != nil {
			appTables = append(
				appTables,
				appTable{configs: *section.AppConfigs, modeName: section.Name},
			)
		}
	}

	appTables = slices.Grow(appTables, len(c.Modes))

	// Name order, so the same fault is reported on every load.
	for _, name := range slices.Sorted(maps.Keys(c.Modes)) {
		tables = append(tables, modeBindingTable{
			field: customModeField(name) + ".hotkeys",
			table: c.Modes[name].Hotkeys,
		})
		appTables = append(appTables, appTable{
			configs:  c.Modes[name].AppConfigs,
			modeName: customModeField(name),
		})
	}

	for _, mode := range appTables {
		for idx, appConfig := range mode.configs {
			tables = append(tables, modeBindingTable{
				field: fmt.Sprintf("%s.app_configs[%d].hotkeys", mode.modeName, idx),
				table: appConfig.Hotkeys,
			})
		}
	}

	// select_with steps run like bindings.
	tables = append(tables, modeBindingTable{
		field: ModeNameHints + ".select_with",
		table: c.Hints.SelectWith,
	})

	for idx, appConfig := range c.Hints.AppConfigs {
		tables = append(tables, modeBindingTable{
			field: fmt.Sprintf("%s.app_configs[%d].select_with", ModeNameHints, idx),
			table: appConfig.SelectWith,
		})
	}

	return tables
}

// visitTable applies visit to every action in a binding table.
func visitTable(
	field string,
	table map[string]StringOrStringArray,
	visit func(field, actionStr string) error,
) error {
	for key, actions := range table {
		err := visitActions(field+"."+key, actions, visit)
		if err != nil {
			return err
		}
	}

	return nil
}

// visitActions applies visit to every non blank action in one binding.
func visitActions(field string, actions []string, visit func(field, actionStr string) error) error {
	for _, actionStr := range actions {
		if strings.TrimSpace(actionStr) == "" {
			continue
		}

		err := visit(field, actionStr)
		if err != nil {
			return err
		}
	}

	return nil
}
