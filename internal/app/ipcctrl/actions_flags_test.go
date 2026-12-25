package ipcctrl

import (
	"context"
	"slices"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

const (
	stepsThree      = "--steps=3"
	resetAction     = "reset"
	backspaceAction = "backspace"
	sampleModKey    = "shift"
)

func TestActionFlagSupport_ParsedFlags(t *testing.T) {
	declared := map[string]bool{}

	for _, flags := range actionFlagSupport {
		for _, flag := range flags {
			declared[flag] = true
		}
	}

	for flag := range actionFlagSpecs {
		if !declared[flag] {
			t.Errorf(
				"flag %q is parsed but no action declares it in actionFlagSupport; "+
					"add it to the action(s) that accept it",
				flag,
			)
		}
	}
}

func TestActionFlagSupport_OnlyParsed(t *testing.T) {
	for name, flags := range actionFlagSupport {
		for _, flag := range flags {
			if _, ok := actionFlagSpecs[flag]; !ok {
				t.Errorf("action %q declares flag %q, which the parser does not parse", name, flag)
			}
		}
	}
}

func TestActionFlagSupport_KnownActions(t *testing.T) {
	for name := range actionFlagSupport {
		if !action.IsKnownName(action.Name(name)) {
			t.Errorf("actionFlagSupport has an entry for unknown action %q", name)
		}
	}
}

func TestActionFlagSupport_Dispatchable(t *testing.T) {
	dispatchable := []action.Name{
		action.NameLeftClick, action.NameRightClick, action.NameMiddleClick,
		action.NameLeftMouseDown, action.NameLeftMouseUp,
		action.NameRightMouseDown, action.NameRightMouseUp,
		action.NameMiddleMouseDown, action.NameMiddleMouseUp,
		action.NameLeftMouseToggle, action.NameRightMouseToggle,
		action.NameMiddleMouseToggle,
		action.NameMoveMouse, action.NameMoveMouseRelative, action.NameMoveMonitor,
		action.NameMoveCell, action.NameBisect,
		action.NameScroll,
		action.NameScrollUp, action.NameScrollDown,
		action.NameScrollLeft, action.NameScrollRight,
		action.NameGoTop, action.NameGoBottom,
		action.NamePageUp, action.NamePageDown,
		action.NameReset, action.NameBackspace,
		action.NameCycleHint, action.NameSearchHints, action.NameRefreshHints, action.NameSnap,
		action.NameWaitForModeExit,
		action.NameSaveCursorPos, action.NameRestoreCursorPos,
		action.NameHideCursor, action.NameShowCursor,
	}

	for _, name := range dispatchable {
		if _, ok := actionFlagSupport[string(name)]; !ok {
			t.Errorf("action %q has no actionFlagSupport entry, so it accepts every flag", name)
		}
	}
}

func TestParseActionArgs_PresentFlags(t *testing.T) {
	for flag, spec := range actionFlagSpecs {
		arg := flag
		if spec.takesValue {
			arg = flag + "=" + sampleFlagValue(flag)
		}

		parsed, parseErr := parseActionArgs([]string{arg})
		if parseErr {
			t.Errorf("parseActionArgs(%q) reported a parse error", arg)

			continue
		}

		if !slices.Contains(parsed.presentFlags(), flag) {
			t.Errorf("parseActionArgs(%q) did not mark %q present", arg, flag)
		}
	}
}

// sampleFlagValue returns a value the given flag accepts.
func sampleFlagValue(flag string) string {
	switch flag {
	case flagModifier:
		return sampleModKey
	case flagName:
		return "Display 1"
	case flagState:
		return stateDown
	case flagDirection:
		return dirLeftValue
	default:
		return "1"
	}
}

func TestRejectUnsupportedFlags_Undeclared(t *testing.T) {
	for name, allowed := range actionFlagSupport {
		for flag, spec := range actionFlagSpecs {
			if slices.Contains(allowed, flag) {
				continue
			}

			arg := flag
			if spec.takesValue {
				arg = flag + "=" + sampleFlagValue(flag)
			}

			parsed, parseErr := parseActionArgs([]string{arg})
			if parseErr {
				t.Fatalf("parseActionArgs(%q) reported a parse error", arg)
			}

			resp := rejectUnsupportedFlags(name, parsed)
			if resp == nil {
				t.Errorf("action %q accepted undeclared flag %q", name, flag)

				continue
			}

			if resp.Code != ipc.CodeInvalidInput {
				t.Errorf("action %q flag %q: code = %q, want %q",
					name, flag, resp.Code, ipc.CodeInvalidInput)
			}

			if resp.Message == "" {
				t.Errorf("action %q flag %q: empty rejection message", name, flag)
			}
		}
	}
}

func TestRejectUnsupportedFlags_Declared(t *testing.T) {
	for name, allowed := range actionFlagSupport {
		for _, flag := range allowed {
			spec := actionFlagSpecs[flag]

			arg := flag
			if spec.takesValue {
				arg = flag + "=" + sampleFlagValue(flag)
			}

			parsed, parseErr := parseActionArgs([]string{arg})
			if parseErr {
				t.Fatalf("parseActionArgs(%q) reported a parse error", arg)
			}

			if resp := rejectUnsupportedFlags(name, parsed); resp != nil {
				t.Errorf("action %q rejected its own flag %q: %s", name, flag, resp.Message)
			}
		}
	}
}

func TestRejectUnsupportedFlags_Chains(t *testing.T) {
	// --state is a click flag, so a chain of clicks accepts it.
	parsed, parseErr := parseActionArgs([]string{flagState + "=" + stateDown})
	if parseErr {
		t.Fatal("parseActionArgs(--state=down) reported a parse error")
	}

	if resp := rejectUnsupportedFlags("left_click,right_click", parsed); resp != nil {
		t.Errorf("chain of clicks rejected --state: %s", resp.Message)
	}

	// left_mouse_down does not take --state, so the chain refuses it.
	if resp := rejectUnsupportedFlags("left_click,left_mouse_down", parsed); resp == nil {
		t.Error("chain containing left_mouse_down accepted --state")
	}
}

func TestRejectUnsupportedFlags_Unknown(t *testing.T) {
	parsed, parseErr := parseActionArgs([]string{"--x=1"})
	if parseErr {
		t.Fatal("parseActionArgs(--x=1) reported a parse error")
	}

	if resp := rejectUnsupportedFlags("not_an_action", parsed); resp != nil {
		t.Errorf("unknown action produced a flag error: %s", resp.Message)
	}
}

func TestHandleAction_FormerlyIgnoredFlags(t *testing.T) {
	const previousOnlyOnMoveMonitor = "--previous is only supported with move_monitor"

	tests := []struct {
		name        string
		args        []string
		wantMessage string
	}{
		{
			name:        "a removed action",
			args:        []string{"mouse_down"},
			wantMessage: "mouse_down was removed in v2, use left_mouse_down instead",
		},
		{name: "backspace with steps", args: []string{backspaceAction, stepsThree}},
		{name: "backspace with toggle", args: []string{backspaceAction, flagToggle}},
		{name: "backspace with backward", args: []string{backspaceAction, flagBackward}},
		{name: "reset with bail", args: []string{resetAction, flagBail}},
		{name: "reset with direction", args: []string{resetAction, directionLeft}},
		{name: "cycle_hint with count", args: []string{"cycle_hint", "--count=2"}},
		{name: "hide_cursor with steps", args: []string{"hide_cursor", stepsThree}},
		{name: "save_cursor_pos with toggle", args: []string{"save_cursor_pos", flagToggle}},
		{name: "page_up with steps", args: []string{"page_up", stepsThree}},
		{
			name:        "move_mouse with dx",
			args:        []string{moveMouse, "--dx=10", "--dy=10"},
			wantMessage: "--dx is only supported with move_mouse_relative",
		},
		{name: "move_mouse with count", args: []string{moveMouse, "--x=1", "--y=1", "--count=2"}},
		{name: "left_click with bail", args: []string{leftClick, flagBail}},
		{name: "left_click with slot", args: []string{leftClick, "--slot=here"}},
		{
			name: "move_cell with coordinates",
			args: []string{moveCell, directionLeft, "--x=10", "--y=10"},
		},
		{
			name: "move_cell with modifier",
			args: []string{moveCell, directionLeft, "--modifier=shift"},
		},
		{name: "move_cell with selection", args: []string{moveCell, directionLeft, flagSelection}},
		{name: "move_cell with steps", args: []string{moveCell, directionLeft, stepsThree}},
		{name: "move_cell with toggle", args: []string{moveCell, directionLeft, flagToggle}},
		{name: "left_click with direction", args: []string{leftClick, directionLeft}},
		{
			name:        "left_click with state and toggle",
			args:        []string{leftClick, flagStateDown, flagToggle},
			wantMessage: "--state and --toggle cannot be used together",
		},
		{
			name:        "move_monitor with x",
			args:        []string{moveMonitor, "--x=100"},
			wantMessage: "--x is only supported with move_mouse",
		},
		{
			name:        "move_monitor with selection",
			args:        []string{moveMonitor, "--selection"},
			wantMessage: "--selection is only supported with move_mouse, scroll, and mouse button actions",
		},
		{
			name:        "left_click with previous",
			args:        []string{leftClick, flagPrevious},
			wantMessage: previousOnlyOnMoveMonitor,
		},
		{
			name:        "scroll_down with previous",
			args:        []string{"scroll_down", flagPrevious},
			wantMessage: previousOnlyOnMoveMonitor,
		},
		{
			name:        "reset with name",
			args:        []string{resetAction, flagName + "=DELL"},
			wantMessage: "--name is only supported with move_monitor",
		},
		{
			name: "scroll_up with state",
			args: []string{scrollUp, flagStateDown},
			wantMessage: "--state and --toggle are only supported with " +
				"left_click, right_click, and middle_click",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			controller := &Controller{Logger: zap.NewNop()}

			resp := controller.handleAction(context.Background(), ipc.Command{
				Action: ActionCommand,
				Args:   testCase.args,
			})

			if resp.Success {
				t.Fatalf("handleAction(%v) expected rejection, got success", testCase.args)
			}

			if resp.Code != ipc.CodeInvalidInput {
				t.Fatalf("code = %q, want %q", resp.Code, ipc.CodeInvalidInput)
			}

			if testCase.wantMessage != "" && resp.Message != testCase.wantMessage {
				t.Fatalf("message = %q, want %q", resp.Message, testCase.wantMessage)
			}
		})
	}
}

func TestRejectUnsupportedFlags_NoMutation(t *testing.T) {
	before := slices.Clone(actionFlagSupport[string(action.NameLeftClick)])

	for range 3 {
		parsed, parseErr := parseActionArgs([]string{flagState + "=" + stateDown})
		if parseErr {
			t.Fatal("parseActionArgs(--state=down) reported a parse error")
		}

		rejectUnsupportedFlags("left_click,left_mouse_down", parsed)
		rejectUnsupportedFlags("left_click,right_click", parsed)
	}

	after := actionFlagSupport[string(action.NameLeftClick)]
	if !slices.Equal(before, after) {
		t.Fatalf("chain validation mutated the shared table: %v -> %v", before, after)
	}

	if !slices.Equal(clickFlags, before) {
		t.Fatalf("chain validation mutated the shared clickFlags slice: %v", clickFlags)
	}
}
