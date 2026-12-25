package modecmd

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// Flag is a mode flag's long name without the dashes, as cobra registers it
// and a binding writes it.
type Flag string

// The flags a mode command accepts.
const (
	// FlagAction is the mouse action to perform on the selection. It may also
	// be given positionally, as "hints left_click".
	FlagAction Flag = "action"

	// FlagModifier lists modifier keys to hold while the action fires.
	FlagModifier Flag = "modifier"

	// FlagOnExit is a step to run once the action is fulfilled. Repeatable.
	FlagOnExit Flag = "on-exit"

	// FlagRepeat reactivates the mode after the action, for repeated clicks.
	FlagRepeat Flag = "repeat"

	// FlagToggle exits to idle when the mode is already active.
	FlagToggle Flag = "toggle"

	// FlagSearch opens the search input as the mode activates.
	FlagSearch Flag = "search"

	// FlagHideOnEmptySearch hides every hint while the search query is empty.
	FlagHideOnEmptySearch Flag = "hide-on-empty-search"

	// FlagConfirmOnLabel confirms a search once a label typed after it leaves
	// one match.
	FlagConfirmOnLabel Flag = "confirm-on-label"

	// FlagExitOnUnmatched exits the mode when a key matches no hint.
	FlagExitOnUnmatched Flag = "exit-on-unmatched"

	// FlagRole filters elements by accessibility role.
	FlagRole Flag = "role"

	// FlagText filters elements by their text content.
	FlagText Flag = "text"

	// FlagStrategy chooses how elements are detected.
	FlagStrategy Flag = "strategy"

	// FlagCaptureScope chooses the region the capture strategies scan.
	FlagCaptureScope Flag = "capture-scope"

	// FlagLabelDirection chooses how hint labels are enumerated.
	FlagLabelDirection Flag = "label-direction"

	// FlagSplitWord splits detected text into word regions.
	FlagSplitWord Flag = "split-word"

	// FlagTargets supplies fixed targets for hints mode to label, skipping the
	// scan.
	FlagTargets Flag = "targets"

	// FlagNoSubgrid completes a grid selection as soon as a cell label is
	// typed, without the subgrid.
	FlagNoSubgrid Flag = "no-subgrid"

	// FlagZoomToDepth zooms recursive grid straight to a depth.
	FlagZoomToDepth Flag = "zoom-to-depth"

	// FlagCursorSelectionMode chooses how the real cursor behaves during
	// selection.
	FlagCursorSelectionMode Flag = "cursor-selection-mode"
)

// The message each flag gives when its value is missing or unusable. Worded to
// fit the CLI, an IPC reply and a binding diagnostic alike.
const (
	msgActionValue              = "--action requires a value"
	msgModifierValue            = "--modifier requires a value"
	msgOnExitValue              = "--on-exit requires a value"
	msgRoleValue                = "--role requires a value (use comma-separated: --role=button,link)"
	msgTextValue                = "--text requires a value (use comma-separated: --text=foo,bar)"
	msgStrategyValue            = "--strategy requires axtree, vision, contour, or segment"
	msgCaptureScopeValue        = "--capture-scope requires window or screen"
	msgLabelDirectionValue      = "--label-direction requires normal or reverse"
	msgTargetsValue             = `--targets requires JSON listing at least one target with a width and height, as {"hints":[{"x":10,"y":20,"width":80,"height":24}]}`
	msgZoomToDepthValue         = "--zoom-to-depth requires a non-negative integer"
	msgCursorSelectionModeValue = "--cursor-selection-mode requires follow or hold"

	// msgCycleRepeats completes the message for a cycle list that repeats a
	// value, which would make the next entry ambiguous.
	msgCycleRepeats = " lists a value twice, and a cycle names each value once"

	// msgTakesNoValue completes the message for a presence flag written with a
	// value.
	msgTakesNoValue = " takes no value"
)

// One line help for each flag. Worded to fit CLI help, the daemon's describe
// answer and the generated reference.
const (
	usageToggle              = "Open the mode, or leave it if it is already open"
	usageRepeat              = "Reopen the mode after the action runs. Needs --action"
	usageModifier            = "Modifiers to hold during the action, comma-separated: cmd, super, meta, shift, alt, option, ctrl. Needs --action"
	usageOnExit              = "Step to run after the action, written as in a hotkey binding. Repeat for more steps. Needs --action and refuses --repeat. Does not run if the mode is canceled. Exec steps see the selection as NERU_X, NERU_Y, NERU_MODE and NERU_ACTION"
	usageCursorSelectionMode = "Whether the real cursor follows the selection (follow) or stays put (hold)"
	usageSearch              = "Open with the hint search field showing"
	usageHideOnEmptySearch   = "Hide every hint until the search has text. Needs --search"
	usageConfirmOnLabel      = "Confirm the search as soon as a label typed after the search text leaves one match, without Return"
	usageExitOnUnmatched     = "Exit when a key matches no hint"
	usageRole                = "Only hint these roles, comma-separated, such as button,link (see 'neru roles'). Repeat to add more"
	usageText                = "Only hint elements whose text contains one of these, comma-separated and case-insensitive. Repeat to add more"
	usageStrategy            = "How hints find elements: axtree (accessibility tree), vision (OCR), contour (shape detection) or segment (controls and labels from pixels). " + usageCycle + ", as in --strategy=axtree,vision. " + usageCycleToggle
	usageCaptureScope        = "Region to work in: window (the focused window) or screen (the whole screen). " + usageCycle + ", as in --capture-scope=window,screen. " + usageCycleToggle
	usageLabelDirection      = "Label order: normal (shorter labels first) or reverse (spread across the alphabet)"
	usageSplitWord           = "Hint each word of detected text separately. Needs the vision strategy"
	usageTargets             = "Label these targets instead of scanning, as JSON in the shape 'neru query hints --json' prints. Refuses the flags that decide what a scan collects, and --repeat"
	usageNoSubgrid           = "Select a cell's center as soon as its label is typed, without opening the subgrid"
	usageZoomToDepth         = "Open recursive grid already zoomed to this depth at the cursor"
)

// usageCycle is what a comma separated list means on the flags that cycle.
const usageCycle = "A comma-separated list cycles, moving to the next value each time the command runs while the mode is open"

// usageCycleToggle is how --toggle changes a cycle list.
const usageCycleToggle = "With --toggle, running the command on the last value leaves the mode instead of wrapping"

// usageAction lists the actions a mode can perform, read from the action
// package.
var usageAction = "Action to run on the selection: " +
	action.ModeActionNamesString() +
	". move_mouse only leaves the cursor there. Chain with commas, as in left_click,left_click. " +
	"In hints, copy_text copies the hint's text instead, and takes no chain"

// String returns the bare name.
func (f Flag) String() string { return string(f) }

// Long returns the flag as written on a command line: "--action".
func (f Flag) Long() string { return "--" + string(f) }

// Assign returns the flag with a value attached, the form a rendering uses:
// "--action=left_click".
func (f Flag) Assign(value string) string { return "--" + string(f) + "=" + value }

// Descriptor is everything the grammar knows about one flag: spelling, modes
// that accept it, parse and render. Only the constructors below build one, so
// a flag can't skip parse or render.
type Descriptor struct {
	name  Flag
	short string
	usage string
	kind  Kind
	// valueMessage is the message for a missing or unusable value.
	valueMessage string
	modes        []domain.Mode
	set          func(*Activation, string) error
	render       func(Activation) []string
}

// Kind is the shape a flag is written in. One enum so readers switch on it
// exhaustively.
type Kind int

const (
	// KindPresence is a flag with no value.
	KindPresence Kind = iota

	// KindValue is a flag written with a value, where a second occurrence
	// replaces the first.
	KindValue

	// KindList is a flag written with a value, where a second occurrence adds
	// to the first.
	KindList
)

// valueFlag declares a flag written with a value, either attached with an
// equals sign or as the following argument.
func valueFlag(
	name Flag,
	short string,
	usage string,
	valueMessage string,
	modes []domain.Mode,
	set func(*Activation, string) error,
	render func(Activation) []string,
) Descriptor {
	return Descriptor{
		name:         name,
		short:        short,
		usage:        usage,
		kind:         KindValue,
		valueMessage: valueMessage,
		modes:        modes,
		set:          set,
		render:       render,
	}
}

// listFlag declares a value flag where each occurrence appends. On a plain
// value flag the last one wins, which would drop --on-exit steps.
func listFlag(
	name Flag,
	short string,
	usage string,
	valueMessage string,
	modes []domain.Mode,
	set func(*Activation, string) error,
	render func(Activation) []string,
) Descriptor {
	descriptor := valueFlag(name, short, usage, valueMessage, modes, set, render)
	descriptor.kind = KindList

	return descriptor
}

// presenceFlag declares a flag with no value. A value written onto one is
// refused, so "--toggle=false" doesn't toggle.
func presenceFlag(
	name Flag,
	short string,
	usage string,
	modes []domain.Mode,
	set func(*Activation),
	render func(Activation) []string,
) Descriptor {
	return Descriptor{
		name:         name,
		short:        short,
		usage:        usage,
		valueMessage: name.Long() + msgTakesNoValue,
		modes:        modes,
		set: func(activation *Activation, value string) error {
			if value != "" {
				return invalid(name.Long() + msgTakesNoValue)
			}

			set(activation)

			return nil
		},
		render: render,
	}
}

// Name returns the flag this describes.
func (d Descriptor) Name() Flag { return d.name }

// Short returns the one letter alias, or "" when there is none, which cobra
// accepts.
func (d Descriptor) Short() string { return d.short }

// Usage returns the flag's one line help.
func (d Descriptor) Usage() string { return d.usage }

// Kind returns the shape this flag is written in.
func (d Descriptor) Kind() Kind { return d.kind }

// TakesValue separates "--repeat" from "--modifier=cmd".
func (d Descriptor) TakesValue() bool { return d.kind != KindPresence }

// Apply reads one value into an activation using this flag's parser. Pass ""
// for a presence flag. The CLI uses it for cobra flags, so both paths parse
// alike.
func (d Descriptor) Apply(activation *Activation, value string) error {
	return d.set(activation, value)
}

// Render writes just this flag back out, empty when it wasn't given. The
// hints probe uses it to refuse flags it doesn't take.
func (d Descriptor) Render(activation Activation) []string { return d.render(activation) }

// ValueMessage returns the message for a missing or unusable value.
func (d Descriptor) ValueMessage() string { return d.valueMessage }

// AcceptedBy reports whether the mode accepts this flag.
func (d Descriptor) AcceptedBy(mode domain.Mode) bool {
	return slices.Contains(d.modes, mode)
}

// AcceptedModes returns the modes that accept this flag, in declaration order.
// The generated flag reference reads it.
func (d Descriptor) AcceptedModes() []domain.Mode {
	return slices.Clone(d.modes)
}

// Match reports whether arg is this flag in any spelling: long, short, or
// either with a value attached.
func (d Descriptor) Match(arg string) bool {
	if matchesForm(arg, d.name.Long()) {
		return true
	}

	return d.short != "" && matchesForm(arg, "-"+d.short)
}

// matchesForm reports whether arg is form, or form with "=value".
func matchesForm(arg, form string) bool {
	return arg == form || strings.HasPrefix(arg, form+"=")
}

// The modes each group of flags belongs to.
var (
	// selectionModes make a selection to act on, so they take the action
	// flags. Vim clicks with its own keys and stays open, so it doesn't.
	selectionModes = []domain.Mode{
		domain.ModeHints, domain.ModeGrid, domain.ModeRecursiveGrid,
	}

	// enterableModes is every mode except idle.
	enterableModes = []domain.Mode{
		domain.ModeHints,
		domain.ModeGrid,
		domain.ModeRecursiveGrid,
		domain.ModeBisect,
		domain.ModeScroll,
		domain.ModeMonitorSelect,
		domain.ModeCustom,
		domain.ModeVim,
	}

	// hintsOnly is for element detection flags.
	hintsOnly = []domain.Mode{domain.ModeHints}

	// cursorModes have a selection the real cursor can follow. For bisect
	// that's the region's center.
	cursorModes = []domain.Mode{
		domain.ModeHints,
		domain.ModeGrid,
		domain.ModeRecursiveGrid,
		domain.ModeBisect,
		domain.ModeVim,
	}

	// scopedModes read a capture scope. Hints and vim scan it, the region
	// modes start with it as their region.
	scopedModes = []domain.Mode{
		domain.ModeHints,
		domain.ModeGrid,
		domain.ModeRecursiveGrid,
		domain.ModeBisect,
		domain.ModeVim,
	}

	// gridOnly is for the subgrid flag.
	gridOnly = []domain.Mode{domain.ModeGrid}

	// recursiveGridOnly is for the zoom flag.
	recursiveGridOnly = []domain.Mode{domain.ModeRecursiveGrid}

	// modes is every mode a mode command can name, idle included.
	modes = append(slices.Clone(enterableModes), domain.ModeIdle)
)

// Modes returns every mode a mode command can name, idle included. A
// guardrail walks it to check every mode has a CLI command.
func Modes() []domain.Mode {
	return slices.Clone(modes)
}

// modeNamePattern is the shape of a declared mode name, the same as a macro
// name. It has no spaces, so "mode <name>" splits cleanly.
var modeNamePattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]*$`)

// ValidModeName reports whether name may be used as a declared mode's name.
// Config checks [modes] keys with it, so every declared mode can be entered.
func ValidModeName(name string) bool {
	return modeNamePattern.MatchString(name)
}

// LookupMode returns the mode for a command word. Config uses it to spot
// mode commands in bindings, matching what the daemon dispatches on.
func LookupMode(word string) (domain.Mode, bool) {
	for _, mode := range modes {
		if domain.ModeString(mode) == word {
			return mode, true
		}
	}

	return domain.ModeIdle, false
}

// descriptors is the vocabulary, in render and documentation order.
var descriptors = []Descriptor{
	valueFlag(FlagAction, "a", usageAction, msgActionValue, selectionModes,
		func(activation *Activation, value string) error {
			activation.Action = &value

			return nil
		},
		func(activation Activation) []string {
			return renderValue(FlagAction, activation.Action)
		},
	),
	valueFlag(FlagModifier, "", usageModifier, msgModifierValue, selectionModes,
		func(activation *Activation, value string) error {
			activation.Modifier = &value

			return nil
		},
		func(activation Activation) []string {
			return renderValue(FlagModifier, activation.Modifier)
		},
	),
	listFlag(FlagOnExit, "", usageOnExit, msgOnExitValue, selectionModes, setOnExit, renderOnExit),
	presenceFlag(FlagRepeat, "r", usageRepeat, selectionModes,
		func(activation *Activation) { activation.Repeat = enabled() },
		func(activation Activation) []string {
			return renderPresence(FlagRepeat, activation.Repeat)
		},
	),
	presenceFlag(FlagToggle, "t", usageToggle, enterableModes,
		func(activation *Activation) { activation.Toggle = enabled() },
		func(activation Activation) []string {
			return renderPresence(FlagToggle, activation.Toggle)
		},
	),
	presenceFlag(FlagSearch, "s", usageSearch, hintsOnly,
		func(activation *Activation) { activation.Search = enabled() },
		func(activation Activation) []string {
			return renderPresence(FlagSearch, activation.Search)
		},
	),
	presenceFlag(FlagHideOnEmptySearch, "", usageHideOnEmptySearch, hintsOnly,
		func(activation *Activation) { activation.HideOnEmptySearch = enabled() },
		func(activation Activation) []string {
			return renderPresence(FlagHideOnEmptySearch, activation.HideOnEmptySearch)
		},
	),
	presenceFlag(FlagConfirmOnLabel, "", usageConfirmOnLabel, hintsOnly,
		func(activation *Activation) { activation.ConfirmOnLabel = enabled() },
		func(activation Activation) []string {
			return renderPresence(FlagConfirmOnLabel, activation.ConfirmOnLabel)
		},
	),
	presenceFlag(FlagExitOnUnmatched, "", usageExitOnUnmatched, hintsOnly,
		func(activation *Activation) { activation.ExitOnUnmatched = enabled() },
		func(activation Activation) []string {
			return renderPresence(FlagExitOnUnmatched, activation.ExitOnUnmatched)
		},
	),
	listFlag(FlagRole, "", usageRole, msgRoleValue, hintsOnly,
		func(activation *Activation, value string) error {
			entries, err := splitCSV(value, msgRoleValue)
			if err != nil {
				return err
			}

			activation.FilterRoles = append(activation.FilterRoles, entries...)

			return nil
		},
		func(activation Activation) []string {
			return renderList(FlagRole, activation.FilterRoles)
		},
	),
	listFlag(FlagText, "", usageText, msgTextValue, hintsOnly,
		func(activation *Activation, value string) error {
			entries, err := splitCSV(value, msgTextValue)
			if err != nil {
				return err
			}

			activation.FilterTextContains = append(activation.FilterTextContains, entries...)

			return nil
		},
		func(activation Activation) []string {
			return renderList(FlagText, activation.FilterTextContains)
		},
	),
	valueFlag(FlagStrategy, "", usageStrategy, msgStrategyValue, hintsOnly,
		func(activation *Activation, value string) error {
			strategy, cycle, err := parseCycle(FlagStrategy, value, ParseStrategy)
			if err != nil {
				return err
			}

			activation.Strategy = &strategy
			activation.StrategyCycle = cycle

			return nil
		},
		func(activation Activation) []string {
			return renderCycle(FlagStrategy, activation.Strategy, activation.StrategyCycle)
		},
	),
	valueFlag(FlagCaptureScope, "", usageCaptureScope, msgCaptureScopeValue, scopedModes,
		func(activation *Activation, value string) error {
			scope, cycle, err := parseCycle(FlagCaptureScope, value, ParseCaptureScope)
			if err != nil {
				return err
			}

			activation.CaptureScope = &scope
			activation.CaptureScopeCycle = cycle

			return nil
		},
		func(activation Activation) []string {
			return renderCycle(
				FlagCaptureScope,
				activation.CaptureScope,
				activation.CaptureScopeCycle,
			)
		},
	),
	valueFlag(FlagLabelDirection, "", usageLabelDirection, msgLabelDirectionValue, hintsOnly,
		func(activation *Activation, value string) error {
			direction, err := ParseLabelDirection(value)
			if err != nil {
				return err
			}

			activation.LabelDirection = &direction

			return nil
		},
		func(activation Activation) []string {
			return renderValue(FlagLabelDirection, activation.LabelDirection)
		},
	),
	valueFlag(FlagTargets, "", usageTargets, msgTargetsValue, hintsOnly,
		func(activation *Activation, value string) error {
			targets, err := parseTargets(value)
			if err != nil {
				return err
			}

			activation.Targets = targets

			return nil
		},
		renderTargets,
	),
	presenceFlag(FlagSplitWord, "", usageSplitWord, hintsOnly,
		func(activation *Activation) { activation.SplitWord = enabled() },
		func(activation Activation) []string {
			return renderPresence(FlagSplitWord, activation.SplitWord)
		},
	),
	presenceFlag(FlagNoSubgrid, "", usageNoSubgrid, gridOnly,
		func(activation *Activation) { activation.NoSubgrid = enabled() },
		func(activation Activation) []string {
			return renderPresence(FlagNoSubgrid, activation.NoSubgrid)
		},
	),
	valueFlag(FlagZoomToDepth, "", usageZoomToDepth, msgZoomToDepthValue, recursiveGridOnly,
		func(activation *Activation, value string) error {
			depth, err := strconv.Atoi(value)
			if err != nil || depth < 0 {
				return invalid(msgZoomToDepthValue)
			}

			activation.ZoomToDepth = &depth

			return nil
		},
		func(activation Activation) []string {
			if activation.ZoomToDepth == nil {
				return nil
			}

			return []string{FlagZoomToDepth.Assign(strconv.Itoa(*activation.ZoomToDepth))}
		},
	),
	valueFlag(FlagCursorSelectionMode, "", usageCursorSelectionMode, msgCursorSelectionModeValue,
		cursorModes,
		func(activation *Activation, value string) error {
			switch value {
			case domain.CursorSelectionModeFollow:
				activation.CursorFollowSelection = enabled()
			case domain.CursorSelectionModeHold:
				held := false
				activation.CursorFollowSelection = &held
			default:
				return invalid(msgCursorSelectionModeValue)
			}

			return nil
		},
		func(activation Activation) []string {
			if activation.CursorFollowSelection == nil {
				return nil
			}

			mode := domain.CursorSelectionModeHold
			if *activation.CursorFollowSelection {
				mode = domain.CursorSelectionModeFollow
			}

			return []string{FlagCursorSelectionMode.Assign(mode)}
		},
	),
}

// All returns every mode flag, in the order a rendering writes them.
func All() []Descriptor {
	return slices.Clone(descriptors)
}

// Lookup returns the descriptor for a flag.
func Lookup(name Flag) (Descriptor, bool) {
	for _, descriptor := range descriptors {
		if descriptor.name == name {
			return descriptor, true
		}
	}

	return Descriptor{}, false
}

// ParseStrategy reads a --strategy value. Exported for the hints probe, which
// takes the same flag outside a mode command.
func ParseStrategy(value string) (string, error) {
	switch value {
	case domain.StrategyAXTree,
		domain.StrategyVision,
		domain.StrategyContour,
		domain.StrategySegment:
	default:
		return "", invalid(msgStrategyValue)
	}

	return value, nil
}

// ParseCaptureScope reads a --capture-scope value. Exported for the hints
// probe.
func ParseCaptureScope(value string) (string, error) {
	if value != domain.CaptureScopeWindow && value != domain.CaptureScopeScreen {
		return "", invalid(msgCaptureScopeValue)
	}

	return value, nil
}

// ParseLabelDirection reads a --label-direction value. Exported for the hints
// probe.
func ParseLabelDirection(value string) (string, error) {
	if value != domain.LabelDirectionNormal && value != domain.LabelDirectionReverse {
		return "", invalid(msgLabelDirectionValue)
	}

	return value, nil
}

// parseCycle reads a value that may be a cycle list. It returns the first
// entry and, for two or more, the whole list. Each entry must pass parse. A
// single entry returns a nil cycle, so a later occurrence clears an earlier
// list.
func parseCycle(
	name Flag,
	value string,
	parse func(string) (string, error),
) (string, []string, error) {
	entries := strings.Split(value, ",")

	for index, entry := range entries {
		parsed, err := parse(entry)
		if err != nil {
			return "", nil, err
		}

		if slices.Contains(entries[:index], parsed) {
			return "", nil, invalid(name.Long() + msgCycleRepeats)
		}
	}

	if len(entries) == 1 {
		return entries[0], nil, nil
	}

	return entries[0], entries, nil
}

// renderCycle writes the list when the flag has one, and the single value
// otherwise.
func renderCycle(name Flag, value *string, cycle []string) []string {
	if len(cycle) > 0 {
		return renderList(name, cycle)
	}

	return renderValue(name, value)
}

// NextInCycle returns the entry after current, wrapping, or the first entry
// when current isn't in the cycle. Used by the mode handler.
func NextInCycle(cycle []string, current string) string {
	index := slices.Index(cycle, current)

	return cycle[(index+1)%len(cycle)]
}

// setOnExit appends one on exit step. An empty value adds nothing but still
// marks the sequence as given. See [Activation.OnExit].
func setOnExit(activation *Activation, value string) error {
	if activation.OnExit == nil {
		activation.OnExit = []string{}
	}

	step := strings.TrimSpace(value)
	if step == "" {
		return nil
	}

	activation.OnExit = append(activation.OnExit, step)

	return nil
}

// renderOnExit writes one argument per step, or the empty flag for a given
// but empty sequence.
func renderOnExit(activation Activation) []string {
	if activation.OnExit == nil {
		return nil
	}

	if len(activation.OnExit) == 0 {
		return []string{FlagOnExit.Assign("")}
	}

	args := make([]string, 0, len(activation.OnExit))
	for _, step := range activation.OnExit {
		args = append(args, FlagOnExit.Assign(step))
	}

	return args
}

// renderValue writes a flag that was given a value.
func renderValue(name Flag, value *string) []string {
	if value == nil {
		return nil
	}

	return []string{name.Assign(*value)}
}

// renderPresence writes a presence flag.
func renderPresence(name Flag, value *bool) []string {
	if value == nil || !*value {
		return nil
	}

	return []string{name.Long()}
}

// renderList writes a list flag as one comma separated argument.
func renderList(name Flag, values []string) []string {
	if len(values) == 0 {
		return nil
	}

	return []string{name.Assign(strings.Join(values, ","))}
}

// enabled returns a pointer to true, which a presence flag sets.
func enabled() *bool {
	on := true

	return &on
}

// splitCSV reads a list flag's comma separated value. Empty is refused.
func splitCSV(value, missing string) ([]string, error) {
	if value == "" {
		return nil, invalid(missing)
	}

	return strings.Split(value, ","), nil
}

// invalid builds a grammar refusal with CodeInvalidInput.
func invalid(message string) error {
	return derrors.New(derrors.CodeInvalidInput, message)
}
