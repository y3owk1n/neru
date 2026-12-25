package modecmd

import (
	"strings"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// The message each cross flag rule gives, the same from every entry point.
const (
	msgRepeatRequiresAction            = "--repeat requires --action"
	msgOnExitRequiresAction            = "--on-exit requires --action (it runs only when the action is fulfilled)"
	msgOnExitWithRepeat                = "--on-exit cannot be combined with --repeat, because a repeating mode closes only when canceled, and a cancel skips the steps"
	msgModifierRequiresAction          = "--modifier requires --action"
	msgModifierWithMoveMouse           = "--modifier needs a mouse button action, because move_mouse presses nothing for it to hold"
	msgModifierWithCopyText            = "--modifier needs a mouse button action, because copy_text presses nothing for it to hold"
	msgHideOnEmptySearchRequiresSearch = "--hide-on-empty-search requires --search"
	msgTwoCycles                       = "only one flag per command can take a cycle list, because two lists advance together and never mix, so give --strategy or --capture-scope a single value"
	msgSplitWordWithCycle              = "--split-word cannot be combined with a --strategy cycle list, because word splitting needs the vision strategy on every step"
	msgTargetsWithCollection           = "--targets cannot be combined with --role, --text, --strategy, --capture-scope or --split-word, because the targets replace the scan, so filter them before sending them"
	msgTargetsWithRepeat               = "--targets cannot be combined with --repeat, because the targets go stale once the action runs"
	msgModifierEmpty                   = "modifier values cannot be empty"
	msgNameRequired                    = "mode requires the name of a declared mode: mode <name>"
	msgNameInvalid                     = "a mode name starts with a letter and continues with letters, digits, _ or -"
	msgNameNotAccepted                 = " does not take a mode name, only mode <name> does"
)

// Validate applies the rules that span flags: which flags the mode accepts,
// flags that need another flag, and action names. [Parse] calls it. The CLI
// calls it directly on an activation built from typed flags.
func Validate(activation Activation) error {
	acceptanceErr := validateAcceptance(activation)
	if acceptanceErr != nil {
		return acceptanceErr
	}

	unmet := unmetDependencies(activation)
	if len(unmet) > 0 {
		return unmet[0]
	}

	return validateValues(activation)
}

// validateAcceptance refuses a flag the mode doesn't accept. A flag that
// renders nothing counts as absent (a presence flag set false, for one).
func validateAcceptance(activation Activation) error {
	for _, descriptor := range descriptors {
		if len(descriptor.render(activation)) == 0 {
			continue
		}

		if !descriptor.AcceptedBy(activation.Mode) {
			return notAccepted(activation.Mode, descriptor.name)
		}
	}

	return nil
}

// dependency is a cross flag rule: when it's broken, and its message.
type dependency struct {
	unmet   func(Activation) bool
	message string
}

// dependencies are the cross flag rules in report order. [Validate] stops at
// the first, [Diagnose] reports all.
var dependencies = []dependency{
	{
		unmet:   func(a Activation) bool { return isTrue(a.Repeat) && a.Action == nil },
		message: msgRepeatRequiresAction,
	},
	{
		unmet:   func(a Activation) bool { return a.OnExit != nil && a.Action == nil },
		message: msgOnExitRequiresAction,
	},
	// --repeat only exits by cancel, which skips the on exit steps.
	{
		unmet:   func(a Activation) bool { return a.OnExit != nil && isTrue(a.Repeat) },
		message: msgOnExitWithRepeat,
	},
	{
		unmet:   func(a Activation) bool { return a.Modifier != nil && movesOnly(a.Action) },
		message: msgModifierWithMoveMouse,
	},
	{
		unmet:   func(a Activation) bool { return a.Modifier != nil && copiesText(a.Action) },
		message: msgModifierWithCopyText,
	},
	{
		unmet:   func(a Activation) bool { return isTrue(a.HideOnEmptySearch) && !isTrue(a.Search) },
		message: msgHideOnEmptySearchRequiresSearch,
	},
	{
		unmet:   func(a Activation) bool { return a.Modifier != nil && a.Action == nil },
		message: msgModifierRequiresAction,
	},
	// Two lists advance together, so most combinations are never reached.
	{
		unmet: func(a Activation) bool {
			return len(a.StrategyCycle) > 0 && len(a.CaptureScopeCycle) > 0
		},
		message: msgTwoCycles,
	},
	// A --strategy list always has a step that isn't vision, and
	// --split-word needs vision.
	{
		unmet:   func(a Activation) bool { return isTrue(a.SplitWord) && len(a.StrategyCycle) > 0 },
		message: msgSplitWordWithCycle,
	},
	// Targets replace the scan, so scan flags do nothing, and a repeat would
	// label stale targets.
	{
		unmet: func(a Activation) bool {
			return a.Targets != nil && (a.FilterRoles != nil || a.FilterTextContains != nil ||
				a.Strategy != nil || a.CaptureScope != nil || isTrue(a.SplitWord))
		},
		message: msgTargetsWithCollection,
	},
	{
		unmet:   func(a Activation) bool { return a.Targets != nil && isTrue(a.Repeat) },
		message: msgTargetsWithRepeat,
	},
}

// unmetDependencies lists every broken cross flag rule. It runs after parsing
// since a flag may come before the one it depends on.
func unmetDependencies(activation Activation) []error {
	var unmet []error

	for _, rule := range dependencies {
		if rule.unmet(activation) {
			unmet = append(unmet, invalid(rule.message))
		}
	}

	return unmet
}

// validateValues refuses a flag value that can never be valid, whatever else
// the command says.
func validateValues(activation Activation) error {
	nameErr := validateName(activation)
	if nameErr != nil {
		return nameErr
	}

	modifierErr := validateModifier(activation)
	if modifierErr != nil {
		return modifierErr
	}

	return validateAction(activation)
}

// validateName requires a well formed declared name for the custom mode and
// refuses one on any other mode.
func validateName(activation Activation) error {
	if activation.Mode != domain.ModeCustom {
		if activation.Name != "" {
			return invalid(domain.ModeString(activation.Mode) + msgNameNotAccepted)
		}

		return nil
	}

	if activation.Name == "" {
		return invalid(msgNameRequired)
	}

	if !ValidModeName(activation.Name) {
		return invalid(msgNameInvalid)
	}

	return nil
}

// validateModifier refuses a --modifier value that isn't a modifier key.
func validateModifier(activation Activation) error {
	if activation.Modifier == nil {
		return nil
	}

	modifiers, err := action.ParseModifiers(*activation.Modifier)
	if err != nil {
		return err
	}

	if modifiers == 0 {
		return invalid(msgModifierEmpty)
	}

	return nil
}

// validateAction refuses an action a mode can't perform. Each comma separated
// entry must be a mouse button action or move_mouse. copy_text is allowed in
// hints mode, alone.
func validateAction(activation Activation) error {
	if activation.Action == nil {
		return nil
	}

	removedErr := action.RefuseRemoved(*activation.Action)
	if removedErr != nil {
		return removedErr
	}

	entries := strings.Split(*activation.Action, ",")

	for index, entry := range entries {
		name := strings.TrimSpace(entry)
		if name == "" {
			return derrors.Newf(
				derrors.CodeInvalidInput,
				"invalid --action at position %d: empty action in comma-separated list",
				index,
			)
		}

		if !action.IsKnownName(action.Name(name)) {
			return derrors.Newf(
				derrors.CodeInvalidInput,
				"invalid action: %s. Supported actions: %s, and copy_text in hints mode",
				name,
				action.ModeActionNamesString(),
			)
		}

		if action.Name(name) == action.NameCopyText {
			if activation.Mode != domain.ModeHints {
				return derrors.New(
					derrors.CodeInvalidInput,
					"copy_text works only in hints mode, since only a hint carries text to copy",
				)
			}

			if len(entries) > 1 {
				return derrors.New(
					derrors.CodeInvalidInput,
					"copy_text cannot be chained with other actions, so give it on its own",
				)
			}

			continue
		}

		if action.IsScrollSubAction(name) {
			return derrors.Newf(
				derrors.CodeInvalidInput,
				"scroll sub-action %q cannot be used as a mode action. Only mouse button actions and move_mouse can",
				name,
			)
		}

		actionType, err := action.Name(name).ToType()
		if err != nil || !actionType.IsModeAction() {
			return derrors.Newf(
				derrors.CodeInvalidInput,
				"%q cannot be used as a mode action. Only mouse button actions and move_mouse can",
				name,
			)
		}
	}

	return nil
}

// NotDeclared is the refusal for a custom activation naming an undeclared
// mode. Config does the check. The message lives here.
func NotDeclared(name string) error {
	return derrors.Newf(
		derrors.CodeInvalidInput,
		"mode %q is not declared. Declare it as [modes.%s]",
		name,
		name,
	)
}

// isTrue reads a presence flag, where absent and false mean the same.
func isTrue(value *bool) bool {
	return value != nil && *value
}

// copiesText reports whether an action chain is copy_text.
func copiesText(chain *string) bool {
	return chain != nil && action.Name(strings.TrimSpace(*chain)) == action.NameCopyText
}

// movesOnly reports whether every entry of an action chain is move_mouse.
func movesOnly(chain *string) bool {
	if chain == nil {
		return false
	}

	for entry := range strings.SplitSeq(*chain, ",") {
		if action.Name(strings.TrimSpace(entry)) != action.NameMoveMouse {
			return false
		}
	}

	return true
}
