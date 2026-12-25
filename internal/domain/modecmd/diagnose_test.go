package modecmd_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// modeNameGrid is the mode name a CLI-style caller repeats as the first
// argument.
const modeNameGrid = "grid"

func TestDiagnose_StillRunsWarning(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mode domain.Mode
		args []string
		want []string
	}{
		{
			name: "flag the mode does not accept",
			mode: domain.ModeGrid,
			args: []string{argSearch},
			want: []string{msgGridRejectsSearch},
		},
		{
			// The dropped flag's value is skipped too. Otherwise "vision" reads as the
			// action and the command is refused.
			name: "value of a flag the mode does not accept",
			mode: domain.ModeGrid,
			args: []string{flagStrategy, "vision"},
			want: []string{"grid does not accept --strategy"},
		},
		{
			// The next flag isn't its value. Skipping "--search" would drop a flag
			// silently.
			name: "a flag written where the dropped flag's value would be",
			mode: domain.ModeGrid,
			args: []string{flagStrategy, argSearch},
			want: []string{
				"grid does not accept --strategy",
				msgGridRejectsSearch,
			},
		},
		{
			name: "action on a mode that makes no selection",
			mode: domain.ModeScroll,
			args: []string{flagAction, leftClick},
			want: []string{"scroll does not accept --action"},
		},
		{
			name: "repeat without action",
			mode: domain.ModeHints,
			args: []string{flagRepeat},
			want: []string{msgRepeatNeedsAction},
		},
		{
			name: "on-exit without action",
			mode: domain.ModeHints,
			args: []string{"--on-exit=" + stepLeftClick},
			want: []string{
				"--on-exit requires --action (it runs only when the action is fulfilled)",
			},
		},
		{
			name: "modifier without action",
			mode: domain.ModeHints,
			args: []string{argModifierCmd},
			want: []string{"--modifier requires --action"},
		},
		{
			name: "hide-on-empty-search without search",
			mode: domain.ModeHints,
			args: []string{flagHideOnEmpty},
			want: []string{"--hide-on-empty-search requires --search"},
		},
		{
			// Every fault is reported, so a user sees all of a binding's problems at once.
			name: "several at once",
			mode: domain.ModeGrid,
			args: []string{argSearch, argZoomToDepth2, flagRepeat},
			want: []string{
				msgGridRejectsSearch,
				"grid does not accept --zoom-to-depth",
				msgRepeatNeedsAction,
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, warnings, err := modecmd.Diagnose(testCase.mode, testCase.args)
			if err != nil {
				t.Fatalf("Diagnose(%v) refused the command: %v", testCase.args, err)
			}

			if got := messages(warnings); !slices.Equal(got, testCase.want) {
				t.Errorf("warnings = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestDiagnose_Unrunnable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mode domain.Mode
		args []string
		want string
	}{
		{
			name: "a flag nothing knows",
			mode: domain.ModeHints,
			args: []string{flagMistyped, "--action=bogus"},
			want: "unknown flag: --serach",
		},
		{
			name: "stray argument",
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
		{
			name: "missing value",
			mode: domain.ModeHints,
			args: []string{flagAction},
			want: "--action requires a value",
		},
		{
			name: "unusable value",
			mode: domain.ModeHints,
			args: []string{argBadStrategy},
			want: msgStrategyValue,
		},
		{
			name: "empty modifier list",
			mode: domain.ModeHints,
			args: []string{argAction, "--modifier=,"},
			want: "modifier values cannot be empty",
		},
		{
			// The command can't run, so the inert --repeat isn't reported too.
			name: "unusable action outweighs a warning",
			mode: domain.ModeHints,
			args: []string{flagRepeat, "--action=nonsense"},
			want: "invalid action: nonsense",
		},
		{
			// Parse gives the same sentence. See TestValidate_ActionVocabulary.
			name: "action a mode refuses",
			mode: domain.ModeHints,
			args: []string{"--action=move_mouse_relative"},
			want: `"move_mouse_relative" cannot be used as a mode action`,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, warnings, err := modecmd.Diagnose(testCase.mode, testCase.args)
			if err == nil {
				t.Fatalf("Diagnose(%v) was accepted; want a refusal", testCase.args)
			}

			// Prefix match, so the test doesn't repeat the action names the message ends
			// with.
			if got := message(err); !strings.HasPrefix(got, testCase.want) {
				t.Errorf("message = %q, want it to start with %q", got, testCase.want)
			}

			if len(warnings) > 0 {
				t.Errorf("warnings = %q, want none alongside a refusal", messages(warnings))
			}
		})
	}
}

func TestDiagnose_Clean(t *testing.T) {
	t.Parallel()

	tests := []struct {
		mode domain.Mode
		args []string
	}{
		{domain.ModeHints, nil},
		{domain.ModeHints, []string{argAction, argSearch, flagHideOnEmpty, argModifierCmd}},
		{domain.ModeGrid, []string{modeNameGrid, argAction, argOnExitStep}},
		{domain.ModeRecursiveGrid, []string{argZoomToDepth2, argToggle}},
		{domain.ModeScroll, []string{argToggle}},
		{domain.ModeMonitorSelect, []string{argToggle}},
		{domain.ModeIdle, nil},
	}

	for _, testCase := range tests {
		t.Run(domain.ModeString(testCase.mode), func(t *testing.T) {
			t.Parallel()

			_, warnings, err := modecmd.Diagnose(testCase.mode, testCase.args)
			if err != nil {
				t.Fatalf("Diagnose(%v) refused a clean command: %v", testCase.args, err)
			}

			if len(warnings) > 0 {
				t.Errorf("warnings = %q, want none", messages(warnings))
			}
		})
	}
}

// messages returns what each reported fault says, without the error code.
func messages(reported []error) []string {
	said := make([]string, 0, len(reported))
	for _, one := range reported {
		said = append(said, message(one))
	}

	return said
}
