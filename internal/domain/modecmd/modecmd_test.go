package modecmd_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// Literals the cases repeat, spelled out as a user writes them.
const (
	leftClick           = "left_click"
	modeNameHints       = "hints"
	stepIdle            = "idle"
	flagAction          = "--action"
	flagOnExit          = "--on-exit"
	flagRole            = "--role"
	flagRepeat          = "--repeat"
	flagStrategy        = "--strategy"
	flagHideOnEmpty     = "--hide-on-empty-search"
	flagExitOnUnmatched = "--exit-on-unmatched"
	argAction           = "--action=left_click"
	argActionMoveMouse  = "--action=move_mouse"
	argOnExitScroll     = "--on-exit=scroll"
	argSearch           = "--search"
	argToggle           = "--toggle"
	argOnExitStep       = "--on-exit=action left_click"
	argModifierCmd      = "--modifier=cmd"
	argBadStrategy      = "--strategy=nonsense"
	argStrategyVision   = "--strategy=vision"
	argZoomToDepth2     = "--zoom-to-depth=2"
	flagMistyped        = "--serach"
	stepLeftClick       = "action left_click"
	directionReverse    = "reverse"
	argTargets          = `--targets={"hints":[{"x":10,"y":20,"width":80,"height":24,"title":"Save"}]}`

	// msgZoomToDepth is the message for any unusable --zoom-to-depth value.
	msgZoomToDepth = "--zoom-to-depth requires a non-negative integer"

	// Messages the diagnosis cases also check, so both readings of a command
	// give the same sentence.
	msgRepeatNeedsAction = "--repeat requires --action"
	msgStrategyValue     = "--strategy requires axtree, vision, contour, or segment"
	msgGridRejectsSearch = "grid does not accept --search"

	// Messages --targets gives for an unusable value and for a flag it replaces.
	msgTargets               = `--targets requires JSON listing at least one target with a width and height, as {"hints":[{"x":10,"y":20,"width":80,"height":24}]}`
	msgTargetsWithCollection = "--targets cannot be combined with --role, --text, --strategy, --capture-scope or --split-word, because the targets replace the scan, so filter them before sending them"
)

// flagCase is a flag plus proof that parsing it took effect. Every flag needs
// one, since a declared flag that isn't acted on fails silently.
type flagCase struct {
	// mode is a mode that accepts the flag.
	mode domain.Mode

	// args is the flag as a user writes it, value included where it needs one.
	args []string

	// applied reports whether the parsed activation shows the flag took effect.
	applied func(modecmd.Activation) bool

	// build sets the flag on an activation directly, as a caller holding typed
	// flags does.
	build func(*modecmd.Activation)
}

// flagCases has a case for each flag. TestFlags_Coverage fails when
// one is missing.
func flagCases() map[modecmd.Flag]flagCase {
	return map[modecmd.Flag]flagCase{
		modecmd.FlagAction: {
			mode:    domain.ModeHints,
			args:    []string{argAction},
			applied: func(a modecmd.Activation) bool { return a.Action != nil },
			build:   func(a *modecmd.Activation) { a.Action = new(leftClick) },
		},
		// A modifier is held during the action, so it needs one.
		modecmd.FlagModifier: {
			mode:    domain.ModeHints,
			args:    []string{argAction, argModifierCmd},
			applied: func(a modecmd.Activation) bool { return a.Modifier != nil },
			build: func(a *modecmd.Activation) {
				a.Action = new(leftClick)
				a.Modifier = new("cmd")
			},
		},
		// --on-exit runs once the action is fulfilled, so it needs one too.
		modecmd.FlagOnExit: {
			mode:    domain.ModeHints,
			args:    []string{argAction, argOnExitStep},
			applied: func(a modecmd.Activation) bool { return len(a.OnExit) == 1 },
			build: func(a *modecmd.Activation) {
				a.Action = new(leftClick)
				a.OnExit = []string{stepLeftClick}
			},
		},
		modecmd.FlagRepeat: {
			mode:    domain.ModeHints,
			args:    []string{argAction, flagRepeat},
			applied: func(a modecmd.Activation) bool { return a.Repeat != nil && *a.Repeat },
			build: func(a *modecmd.Activation) {
				a.Action = new(leftClick)
				a.Repeat = new(true)
			},
		},
		modecmd.FlagToggle: {
			mode:    domain.ModeScroll,
			args:    []string{argToggle},
			applied: func(a modecmd.Activation) bool { return a.Toggle != nil && *a.Toggle },
			build:   func(a *modecmd.Activation) { a.Toggle = new(true) },
		},
		modecmd.FlagSearch: {
			mode:    domain.ModeHints,
			args:    []string{argSearch},
			applied: func(a modecmd.Activation) bool { return a.Search != nil && *a.Search },
			build:   func(a *modecmd.Activation) { a.Search = new(true) },
		},
		modecmd.FlagHideOnEmptySearch: {
			mode: domain.ModeHints,
			args: []string{argSearch, flagHideOnEmpty},
			applied: func(a modecmd.Activation) bool {
				return a.HideOnEmptySearch != nil && *a.HideOnEmptySearch
			},
			build: func(a *modecmd.Activation) {
				a.Search = new(true)
				a.HideOnEmptySearch = new(true)
			},
		},
		modecmd.FlagConfirmOnLabel: {
			mode: domain.ModeHints,
			args: []string{"--confirm-on-label"},
			applied: func(a modecmd.Activation) bool {
				return a.ConfirmOnLabel != nil && *a.ConfirmOnLabel
			},
			build: func(a *modecmd.Activation) {
				a.ConfirmOnLabel = new(true)
			},
		},
		modecmd.FlagExitOnUnmatched: {
			mode: domain.ModeHints,
			args: []string{flagExitOnUnmatched},
			applied: func(a modecmd.Activation) bool {
				return a.ExitOnUnmatched != nil && *a.ExitOnUnmatched
			},
			build: func(a *modecmd.Activation) {
				a.ExitOnUnmatched = new(true)
			},
		},
		modecmd.FlagRole: {
			mode:    domain.ModeHints,
			args:    []string{"--role=AXButton"},
			applied: func(a modecmd.Activation) bool { return len(a.FilterRoles) == 1 },
			build:   func(a *modecmd.Activation) { a.FilterRoles = []string{"AXButton"} },
		},
		modecmd.FlagText: {
			mode:    domain.ModeHints,
			args:    []string{"--text=OK"},
			applied: func(a modecmd.Activation) bool { return len(a.FilterTextContains) == 1 },
			build:   func(a *modecmd.Activation) { a.FilterTextContains = []string{"OK"} },
		},
		modecmd.FlagStrategy: {
			mode:    domain.ModeHints,
			args:    []string{argStrategyVision},
			applied: func(a modecmd.Activation) bool { return a.Strategy != nil },
			build:   func(a *modecmd.Activation) { a.Strategy = new("vision") },
		},
		modecmd.FlagCaptureScope: {
			mode:    domain.ModeHints,
			args:    []string{"--capture-scope=screen"},
			applied: func(a modecmd.Activation) bool { return a.CaptureScope != nil },
			build:   func(a *modecmd.Activation) { a.CaptureScope = new("screen") },
		},
		modecmd.FlagLabelDirection: {
			mode:    domain.ModeHints,
			args:    []string{"--label-direction=" + directionReverse},
			applied: func(a modecmd.Activation) bool { return a.LabelDirection != nil },
			build:   func(a *modecmd.Activation) { a.LabelDirection = new(directionReverse) },
		},
		modecmd.FlagTargets: {
			mode:    domain.ModeHints,
			args:    []string{argTargets},
			applied: func(a modecmd.Activation) bool { return len(a.Targets) == 1 },
			build: func(a *modecmd.Activation) {
				a.Targets = []modecmd.Target{{X: 10, Y: 20, Width: 80, Height: 24, Title: "Save"}}
			},
		},
		modecmd.FlagSplitWord: {
			mode:    domain.ModeHints,
			args:    []string{"--split-word"},
			applied: func(a modecmd.Activation) bool { return a.SplitWord != nil && *a.SplitWord },
			build:   func(a *modecmd.Activation) { a.SplitWord = new(true) },
		},
		modecmd.FlagNoSubgrid: {
			mode:    domain.ModeGrid,
			args:    []string{"--no-subgrid"},
			applied: func(a modecmd.Activation) bool { return a.NoSubgrid != nil && *a.NoSubgrid },
			build:   func(a *modecmd.Activation) { a.NoSubgrid = new(true) },
		},
		modecmd.FlagZoomToDepth: {
			mode:    domain.ModeRecursiveGrid,
			args:    []string{"--zoom-to-depth=3"},
			applied: func(a modecmd.Activation) bool { return a.ZoomToDepth != nil },
			build:   func(a *modecmd.Activation) { a.ZoomToDepth = new(3) },
		},
		modecmd.FlagCursorSelectionMode: {
			mode:    domain.ModeGrid,
			args:    []string{"--cursor-selection-mode=hold"},
			applied: func(a modecmd.Activation) bool { return a.CursorFollowSelection != nil },
			build:   func(a *modecmd.Activation) { a.CursorFollowSelection = new(false) },
		},
	}
}

func TestFlags_Coverage(t *testing.T) {
	t.Parallel()

	covered := flagCases()

	for _, descriptor := range modecmd.All() {
		if _, exists := covered[descriptor.Name()]; !exists {
			t.Errorf("--%s has no case; add one so the flag stays pinned", descriptor.Name())
		}
	}

	if len(covered) != len(modecmd.All()) {
		t.Errorf("cases = %d, vocabulary = %d; a case names a flag that no longer exists",
			len(covered), len(modecmd.All()))
	}
}

func TestParse_AllFlags(t *testing.T) {
	t.Parallel()

	for name, testCase := range flagCases() {
		t.Run(string(name), func(t *testing.T) {
			t.Parallel()

			activation, err := modecmd.Parse(testCase.mode, testCase.args)
			if err != nil {
				t.Fatalf("Parse(%v) error = %v", testCase.args, err)
			}

			if !testCase.applied(activation) {
				t.Errorf("%v parsed without taking effect; --%s is not acted on",
					testCase.args, name)
			}
		})
	}
}

func TestParse_ShortForms(t *testing.T) {
	t.Parallel()

	covered := flagCases()

	for _, descriptor := range modecmd.All() {
		if descriptor.Short() == "" {
			continue
		}

		t.Run(string(descriptor.Name()), func(t *testing.T) {
			t.Parallel()

			testCase := covered[descriptor.Name()]

			short := slices.Clone(testCase.args)
			// Shorten only this flag's argument. Other args stay as they are.
			for index, arg := range short {
				if descriptor.Match(arg) {
					short[index] = "-" + descriptor.Short() + valueOf(arg)
				}
			}

			activation, err := modecmd.Parse(testCase.mode, short)
			if err != nil {
				t.Fatalf("Parse(%v) error = %v", short, err)
			}

			if !testCase.applied(activation) {
				t.Errorf("%v did not take effect; -%s does not reach --%s",
					short, descriptor.Short(), descriptor.Name())
			}
		})
	}
}

// valueOf returns the "=value" part of an argument, or an empty string.
func valueOf(arg string) string {
	_, value, found := strings.Cut(arg, "=")
	if !found {
		return ""
	}

	return "=" + value
}

func TestParse_MissingValue(t *testing.T) {
	t.Parallel()

	covered := flagCases()

	for _, descriptor := range modecmd.All() {
		if !descriptor.TakesValue() {
			continue
		}

		t.Run(string(descriptor.Name()), func(t *testing.T) {
			t.Parallel()

			mode := covered[descriptor.Name()].mode

			_, err := modecmd.Parse(mode, []string{descriptor.Name().Long()})
			if err == nil {
				t.Errorf("--%s with no value was accepted; it is declared as taking one",
					descriptor.Name())
			}
		})
	}
}

func TestParse_PresenceFlagValue(t *testing.T) {
	t.Parallel()

	covered := flagCases()

	for _, descriptor := range modecmd.All() {
		if descriptor.TakesValue() {
			continue
		}

		t.Run(string(descriptor.Name()), func(t *testing.T) {
			t.Parallel()

			mode := covered[descriptor.Name()].mode
			arg := descriptor.Name().Assign("false")

			_, err := modecmd.Parse(mode, []string{arg})
			if err == nil {
				t.Fatalf("%s was accepted; it carries no value", arg)
			}

			want := descriptor.Name().Long() + " takes no value"
			if got := message(err); got != want {
				t.Errorf("message = %q, want %q", got, want)
			}
		})
	}
}

func TestParse_ArgumentShapes(t *testing.T) {
	t.Parallel()

	withName, err := modecmd.Parse(domain.ModeHints, []string{modeNameHints, flagAction, leftClick})
	if err != nil {
		t.Fatalf("leading mode name refused: %v", err)
	}

	withoutName, err := modecmd.Parse(domain.ModeHints, []string{flagAction, leftClick})
	if err != nil {
		t.Fatalf("bare flags refused: %v", err)
	}

	if !reflect.DeepEqual(withName, withoutName) {
		t.Errorf("shapes disagree: %+v vs %+v", withName, withoutName)
	}
}

func TestParse_PositionalAction(t *testing.T) {
	t.Parallel()

	activation, err := modecmd.Parse(domain.ModeHints, []string{leftClick})
	if err != nil {
		t.Fatalf("positional action refused: %v", err)
	}

	if activation.Action == nil || *activation.Action != leftClick {
		t.Errorf("Action = %v, want %q", activation.Action, leftClick)
	}
}

func TestParse_ListFlags(t *testing.T) {
	t.Parallel()

	activation, err := modecmd.Parse(
		domain.ModeHints,
		[]string{flagRole, "button", flagRole, "link", "--text", "OK"},
	)
	if err != nil {
		t.Fatalf("list flags refused: %v", err)
	}

	if len(activation.FilterRoles) != 2 {
		t.Errorf("FilterRoles = %v, want two entries", activation.FilterRoles)
	}

	if len(activation.FilterTextContains) != 1 {
		t.Errorf("FilterTextContains = %v, want one entry", activation.FilterTextContains)
	}
}

func TestParse_OnExitSteps(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "space separated",
			args: []string{argAction, flagOnExit, stepLeftClick, flagOnExit, stepIdle},
			want: []string{stepLeftClick, stepIdle},
		},
		{
			name: "equals form",
			args: []string{argAction, argOnExitStep, "--on-exit=" + stepIdle},
			want: []string{stepLeftClick, stepIdle},
		},
		{
			name: "mixed forms keep order",
			args: []string{argAction, "--on-exit=first", flagOnExit, "second"},
			want: []string{"first", "second"},
		},
		{
			// Absent isn't empty. It leaves stored steps alone.
			name: "omitted stays nil",
			args: []string{argAction},
			want: nil,
		},
		{
			// Given but empty clears stored steps.
			name: "given but empty clears",
			args: []string{argAction, "--on-exit="},
			want: []string{},
		},
		{
			// Padding around a step is trimmed.
			name: "padding is trimmed",
			args: []string{argAction, "--on-exit=  " + stepLeftClick + "  "},
			want: []string{stepLeftClick},
		},
		{
			// A padding-only step counts as empty. It clears and runs nothing.
			name: "padding only clears",
			args: []string{argAction, "--on-exit=   "},
			want: []string{},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			activation, err := modecmd.Parse(domain.ModeHints, testCase.args)
			if err != nil {
				t.Fatalf("Parse(%v) error = %v", testCase.args, err)
			}

			if !slices.Equal(activation.OnExit, testCase.want) {
				t.Fatalf("OnExit = %#v, want %#v", activation.OnExit, testCase.want)
			}

			if (activation.OnExit == nil) != (testCase.want == nil) {
				t.Fatalf("OnExit nil-ness = %v, want %v",
					activation.OnExit == nil, testCase.want == nil)
			}
		})
	}
}

func TestParse_UnacceptedFlags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mode domain.Mode
		args []string
		want string
	}{
		{
			name: "search on grid",
			mode: domain.ModeGrid,
			args: []string{argSearch},
			want: msgGridRejectsSearch,
		},
		{
			name: "action on scroll",
			mode: domain.ModeScroll,
			args: []string{argAction},
			want: "scroll does not accept --action",
		},
		{
			name: "action on monitor_select",
			mode: domain.ModeMonitorSelect,
			args: []string{argAction},
			want: "monitor_select does not accept --action",
		},
		{
			name: "toggle on idle",
			mode: domain.ModeIdle,
			args: []string{argToggle},
			want: "idle does not accept --toggle",
		},
		{
			name: "zoom-to-depth on hints",
			mode: domain.ModeHints,
			args: []string{argZoomToDepth2},
			want: "hints does not accept --zoom-to-depth",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := modecmd.Parse(testCase.mode, testCase.args)
			if err == nil {
				t.Fatalf("Parse(%v) was accepted; want a refusal", testCase.args)
			}

			if got := message(err); got != testCase.want {
				t.Errorf("message = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestParse_UnknownArgs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mode domain.Mode
		args []string
		want string
	}{
		{
			name: "mistyped flag",
			mode: domain.ModeHints,
			args: []string{flagMistyped},
			want: "unknown flag: --serach",
		},
		{
			name: "mistyped short flag",
			mode: domain.ModeHints,
			args: []string{"-z"},
			want: "unknown flag: -z",
		},
		{
			name: "stray argument after the action",
			mode: domain.ModeHints,
			args: []string{leftClick, "stray"},
			want: "unexpected argument: stray",
		},
		{
			name: "argument to a mode that takes none",
			mode: domain.ModeIdle,
			args: []string{leftClick},
			want: "unexpected argument: left_click",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := modecmd.Parse(testCase.mode, testCase.args)
			if err == nil {
				t.Fatalf("Parse(%v) was accepted; want a refusal", testCase.args)
			}

			if got := message(err); got != testCase.want {
				t.Errorf("message = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestParse_RefusalMessages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		mode domain.Mode
		args []string
		want string
	}{
		{domain.ModeHints, []string{flagAction}, "--action requires a value"},
		{
			domain.ModeHints,
			[]string{argAction, "--modifier"},
			"--modifier requires a value",
		},
		{domain.ModeHints, []string{argAction, flagOnExit}, "--on-exit requires a value"},
		{
			domain.ModeRecursiveGrid,
			[]string{"--zoom-to-depth"},
			msgZoomToDepth,
		},
		{
			domain.ModeRecursiveGrid,
			[]string{"--zoom-to-depth=-1"},
			msgZoomToDepth,
		},
		{
			domain.ModeRecursiveGrid,
			[]string{"--zoom-to-depth=deep"},
			msgZoomToDepth,
		},
		{domain.ModeHints, []string{flagStrategy}, msgStrategyValue},
		{
			domain.ModeHints,
			[]string{argBadStrategy},
			msgStrategyValue,
		},
		{
			domain.ModeHints,
			[]string{"--label-direction"},
			"--label-direction requires normal or reverse",
		},
		{
			domain.ModeHints,
			[]string{"--label-direction=sideways"},
			"--label-direction requires normal or reverse",
		},
		{domain.ModeHints, []string{"--targets"}, msgTargets},
		{domain.ModeHints, []string{"--targets=not json"}, msgTargets},
		{domain.ModeHints, []string{`--targets={"hints":[]}`}, msgTargets},
		{
			domain.ModeHints,
			[]string{`--targets={"hints":[{"x":10,"y":20,"width":0,"height":24}]}`},
			msgTargets,
		},
		{
			domain.ModeHints,
			[]string{`--targets={"hints":[{"width":60,"height":30}]}`},
			msgTargets,
		},
		{
			domain.ModeHints,
			[]string{`--targets={"hints":[{"x":null,"y":20,"width":60,"height":30}]}`},
			msgTargets,
		},
		{
			domain.ModeGrid,
			[]string{"--cursor-selection-mode"},
			"--cursor-selection-mode requires follow or hold",
		},
		{
			domain.ModeGrid,
			[]string{"--cursor-selection-mode=sometimes"},
			"--cursor-selection-mode requires follow or hold",
		},
		{
			domain.ModeHints,
			[]string{flagRole},
			"--role requires a value (use comma-separated: --role=button,link)",
		},
		{
			domain.ModeHints,
			[]string{"--text"},
			"--text requires a value (use comma-separated: --text=foo,bar)",
		},
		// A filter with nothing to filter by is refused, or it would return every
		// element.
		{
			domain.ModeHints,
			[]string{"--role="},
			"--role requires a value (use comma-separated: --role=button,link)",
		},
		{
			domain.ModeHints,
			[]string{"--text="},
			"--text requires a value (use comma-separated: --text=foo,bar)",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.want, func(t *testing.T) {
			t.Parallel()

			_, err := modecmd.Parse(testCase.mode, testCase.args)
			if err == nil {
				t.Fatalf("Parse(%v) was accepted; want a refusal", testCase.args)
			}

			if got := message(err); got != testCase.want {
				t.Errorf("message = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestValidate_FlagDependencies(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mode domain.Mode
		args []string
		want string
	}{
		{
			name: "repeat without action",
			mode: domain.ModeHints,
			args: []string{flagRepeat},
			want: msgRepeatNeedsAction,
		},
		{
			name: "on-exit without action",
			mode: domain.ModeHints,
			args: []string{"--on-exit=" + stepLeftClick},
			want: "--on-exit requires --action (it runs only when the action is fulfilled)",
		},
		{
			name: "on-exit with repeat",
			mode: domain.ModeHints,
			args: []string{argAction, flagRepeat, "--on-exit=" + stepLeftClick},
			want: "--on-exit cannot be combined with --repeat, because a repeating mode closes only when canceled, and a cancel skips the steps",
		},
		{
			name: "modifier without action",
			mode: domain.ModeHints,
			args: []string{argModifierCmd},
			want: "--modifier requires --action",
		},
		{
			name: "modifier with only move_mouse",
			mode: domain.ModeHints,
			args: []string{argActionMoveMouse, argModifierCmd},
			want: "--modifier needs a mouse button action, because move_mouse presses nothing for it to hold",
		},
		{
			name: "hide-on-empty-search without search",
			mode: domain.ModeHints,
			args: []string{flagHideOnEmpty},
			want: "--hide-on-empty-search requires --search",
		},
		{
			name: "empty modifier list",
			mode: domain.ModeHints,
			args: []string{argAction, "--modifier=,"},
			want: "modifier values cannot be empty",
		},
		{
			name: "targets with a collection flag",
			mode: domain.ModeHints,
			args: []string{argTargets, "--role=button"},
			want: msgTargetsWithCollection,
		},
		{
			name: "targets with a strategy",
			mode: domain.ModeHints,
			args: []string{argTargets, argStrategyVision},
			want: msgTargetsWithCollection,
		},
		{
			name: "targets with repeat",
			mode: domain.ModeHints,
			args: []string{argTargets, argAction, flagRepeat},
			want: "--targets cannot be combined with --repeat, because the targets go stale once the action runs",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := modecmd.Parse(testCase.mode, testCase.args)
			if err == nil {
				t.Fatalf("Parse(%v) was accepted; the dependency is not enforced", testCase.args)
			}

			if got := message(err); got != testCase.want {
				t.Errorf("message = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestValidate_ActionVocabulary(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "unknown action names what a mode accepts",
			args: []string{"--action=nonsense"},
			want: "invalid action: nonsense. Supported actions: left_click, right_click, " +
				"middle_click, left_mouse_down, left_mouse_up, right_mouse_down, " +
				"right_mouse_up, middle_mouse_down, middle_mouse_up, left_mouse_toggle, " +
				"right_mouse_toggle, middle_mouse_toggle, move_mouse, and copy_text in hints mode",
		},
		{
			name: "empty entry in a chain",
			args: []string{"--action=left_click,"},
			want: "invalid --action at position 1: empty action in comma-separated list",
		},
		{
			name: "scroll sub-action",
			args: []string{"--action=scroll_up"},
			want: `scroll sub-action "scroll_up" cannot be used as a mode action. Only mouse button actions and move_mouse can`,
		},
		{
			name: "relative move",
			args: []string{"--action=move_mouse_relative"},
			want: `"move_mouse_relative" cannot be used as a mode action. Only mouse button actions and move_mouse can`,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := modecmd.Parse(domain.ModeHints, testCase.args)
			if err == nil {
				t.Fatalf("Parse(%v) was accepted; want a refusal", testCase.args)
			}

			if got := message(err); !strings.HasPrefix(got, testCase.want) {
				t.Errorf("message = %q, want it to start with %q", got, testCase.want)
			}
		})
	}
}

func TestValidate_MoveMouse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mode domain.Mode
		args []string
	}{
		{
			name: "hints",
			mode: domain.ModeHints,
			args: []string{argActionMoveMouse, argOnExitScroll},
		},
		{
			name: "grid",
			mode: domain.ModeGrid,
			args: []string{argActionMoveMouse, argOnExitScroll},
		},
		{
			name: "recursive grid",
			mode: domain.ModeRecursiveGrid,
			args: []string{argActionMoveMouse, argOnExitScroll},
		},
		{
			name: "modifier held for a click later in the chain",
			mode: domain.ModeHints,
			args: []string{"--action=move_mouse,left_click", argModifierCmd},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := modecmd.Parse(testCase.mode, testCase.args)
			if err != nil {
				t.Errorf("Parse(%v) refused: %v", testCase.args, err)
			}
		})
	}
}

// The CLI builds activations from typed flags and never calls Parse.
func TestValidate_UnacceptedFlag(t *testing.T) {
	t.Parallel()

	search := true

	err := modecmd.Validate(modecmd.Activation{Mode: domain.ModeGrid, Search: &search})
	if err == nil {
		t.Fatal("Validate() accepted --search on grid; want a refusal")
	}

	if want := msgGridRejectsSearch; message(err) != want {
		t.Errorf("message = %q, want %q", message(err), want)
	}
}

func TestValidate_EmptyActivation(t *testing.T) {
	t.Parallel()

	for _, mode := range []domain.Mode{
		domain.ModeHints,
		domain.ModeGrid,
		domain.ModeRecursiveGrid,
		domain.ModeScroll,
		domain.ModeMonitorSelect,
		domain.ModeIdle,
	} {
		t.Run(domain.ModeString(mode), func(t *testing.T) {
			t.Parallel()

			_, err := modecmd.Parse(mode, nil)
			if err != nil {
				t.Errorf("bare mode command refused: %v", err)
			}
		})
	}
}

// message returns the user-facing text without the error code.
func message(err error) string {
	_, after, found := strings.Cut(err.Error(), "] ")
	if !found {
		return err.Error()
	}

	return after
}

func TestParse_CycleLists(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		mode      domain.Mode
		args      []string
		wantValue string
		wantCycle []string
		wantErr   string
	}{
		{
			name: "strategy list takes its first entry",
			mode: domain.ModeHints,
			args: []string{
				"--strategy=" + domain.StrategyVision + "," + domain.StrategyAXTree,
			},
			wantValue: domain.StrategyVision,
			wantCycle: []string{domain.StrategyVision, domain.StrategyAXTree},
		},
		{
			name:      "capture scope list on a region mode",
			mode:      domain.ModeGrid,
			args:      []string{"--capture-scope", "window,screen"},
			wantValue: "window",
			wantCycle: []string{"window", "screen"},
		},
		{
			name: "a later single value replaces the list",
			mode: domain.ModeHints,
			args: []string{
				"--strategy=" + domain.StrategyVision + "," + domain.StrategyAXTree,
				"--strategy=" + domain.StrategyContour,
			},
			wantValue: domain.StrategyContour,
		},
		{
			name:      "segment is a strategy",
			mode:      domain.ModeHints,
			args:      []string{"--strategy=" + domain.StrategySegment},
			wantValue: domain.StrategySegment,
		},
		{
			name:    "an unknown entry is refused like a lone one",
			mode:    domain.ModeHints,
			args:    []string{"--strategy=" + domain.StrategyVision + ",nope"},
			wantErr: msgStrategyValue,
		},
		{
			name: "a value listed twice",
			mode: domain.ModeHints,
			args: []string{
				"--strategy=" + domain.StrategyVision + "," + domain.StrategyAXTree + "," + domain.StrategyVision,
			},
			wantErr: "--strategy lists a value twice",
		},
		{
			name:      "toggle alongside a list",
			mode:      domain.ModeGrid,
			args:      []string{argToggle, "--capture-scope=window,screen"},
			wantValue: domain.CaptureScopeWindow,
			wantCycle: []string{domain.CaptureScopeWindow, domain.CaptureScopeScreen},
		},
		{
			name: "two lists in one command",
			mode: domain.ModeHints,
			args: []string{
				"--strategy=" + domain.StrategyVision + "," + domain.StrategyContour,
				"--capture-scope=window,screen",
			},
			wantErr: "only one flag per command can take a cycle list",
		},
		{
			name: "split-word alongside a strategy list",
			mode: domain.ModeHints,
			args: []string{
				"--strategy=" + domain.StrategyVision + "," + domain.StrategyAXTree,
				modecmd.FlagSplitWord.Long(),
			},
			wantErr: "--split-word cannot be combined with a --strategy cycle list",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			activation, err := modecmd.Parse(testCase.mode, testCase.args)
			if testCase.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), testCase.wantErr) {
					t.Fatalf("Parse(%v) error = %v, want %q", testCase.args, err, testCase.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("Parse(%v) error = %v", testCase.args, err)
			}

			value, cycle := activation.Strategy, activation.StrategyCycle
			if testCase.mode != domain.ModeHints {
				value, cycle = activation.CaptureScope, activation.CaptureScopeCycle
			}

			if value == nil || *value != testCase.wantValue ||
				!slices.Equal(cycle, testCase.wantCycle) {
				t.Fatalf("Parse(%v) = %v with cycle %v, want %q with cycle %v",
					testCase.args, value, cycle, testCase.wantValue, testCase.wantCycle)
			}

			again, err := modecmd.Parse(testCase.mode, modecmd.Render(activation))
			if err != nil || !slices.Equal(modecmd.Render(again), modecmd.Render(activation)) {
				t.Fatalf("%v did not survive a render: %v, error %v",
					testCase.args, modecmd.Render(again), err)
			}
		})
	}
}

func TestNextInCycle(t *testing.T) {
	t.Parallel()

	cycle := []string{domain.StrategyAXTree, domain.StrategyVision, domain.StrategyContour}

	for current, want := range map[string]string{
		domain.StrategyAXTree:  domain.StrategyVision,
		domain.StrategyContour: domain.StrategyAXTree,
		"":                     domain.StrategyAXTree,
	} {
		if got := modecmd.NextInCycle(cycle, current); got != want {
			t.Errorf("NextInCycle(%v, %q) = %q, want %q", cycle, current, got, want)
		}
	}
}

func TestValidate_CopyTextHintsOnly(t *testing.T) {
	t.Parallel()

	const argCopyText = "--action=copy_text"

	tests := []struct {
		name string
		mode domain.Mode
		args []string
		want string
	}{
		{name: "hints", mode: domain.ModeHints, args: []string{argCopyText}},
		{
			name: "hints with on-exit",
			mode: domain.ModeHints,
			args: []string{argCopyText, "--on-exit=idle"},
		},
		{
			name: "grid",
			mode: domain.ModeGrid,
			args: []string{argCopyText},
			want: "copy_text works only in hints mode, since only a hint carries text to copy",
		},
		{
			name: "chained",
			mode: domain.ModeHints,
			args: []string{"--action=copy_text,left_click"},
			want: "copy_text cannot be chained with other actions, so give it on its own",
		},
		{
			name: "with a modifier",
			mode: domain.ModeHints,
			args: []string{argCopyText, argModifierCmd},
			want: "--modifier needs a mouse button action, because copy_text presses nothing for it to hold",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := modecmd.Parse(testCase.mode, testCase.args)
			if testCase.want == "" {
				if err != nil {
					t.Fatalf("Parse(%v) = %v, want it accepted", testCase.args, err)
				}

				return
			}

			if err == nil || message(err) != testCase.want {
				t.Fatalf("Parse(%v) = %v, want %q", testCase.args, err, testCase.want)
			}
		})
	}
}
