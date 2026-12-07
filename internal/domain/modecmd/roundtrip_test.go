package modecmd_test

import (
	"reflect"
	"testing"

	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/modecmd"
)

func TestRoundTrip_HandBuilt(t *testing.T) {
	t.Parallel()

	for name, testCase := range flagCases() {
		t.Run(string(name), func(t *testing.T) {
			t.Parallel()

			built := modecmd.Activation{Mode: testCase.mode}
			testCase.build(&built)

			parsed, err := modecmd.Parse(testCase.mode, modecmd.Render(built))
			if err != nil {
				t.Fatalf("Parse(Render(%+v)) error = %v", built, err)
			}

			if !reflect.DeepEqual(built, parsed) {
				t.Errorf("round trip changed the activation:\n want %+v\n  got %+v", built, parsed)
			}
		})
	}
}

// --repeat is left out because --on-exit refuses it.
func TestRoundTrip_WholeCommand(t *testing.T) {
	t.Parallel()

	assertRoundTrip(t, domain.ModeHints, []string{
		"--action=left_click,left_click",
		"--modifier=cmd,shift",
		"--on-exit=action left_click",
		"--on-exit=idle",
		argToggle,
		argSearch,
		flagHideOnEmpty,
		"--role=AXButton,AXLink",
		"--text=OK,Cancel",
		argStrategyVision,
		"--label-direction=reverse",
		"--split-word",
		"--cursor-selection-mode=hold",
	})
}

func TestRoundTrip_OnExitAbsentVsEmpty(t *testing.T) {
	t.Parallel()

	absent := assertRoundTrip(t, domain.ModeHints, []string{"--action=left_click"})
	if absent.OnExit != nil {
		t.Errorf("OnExit = %#v, want nil so the stored steps are preserved", absent.OnExit)
	}

	empty := assertRoundTrip(t, domain.ModeHints, []string{"--action=left_click", "--on-exit="})
	if empty.OnExit == nil {
		t.Fatal("OnExit = nil, want a non-nil empty slice so the stored steps are cleared")
	}

	if len(empty.OnExit) != 0 {
		t.Errorf("OnExit = %#v, want no steps", empty.OnExit)
	}
}

// assertRoundTrip parses args, renders, parses again, and returns the
// activation once both parses agree.
func assertRoundTrip(t *testing.T, mode domain.Mode, args []string) modecmd.Activation {
	t.Helper()

	first, err := modecmd.Parse(mode, args)
	if err != nil {
		t.Fatalf("Parse(%v) error = %v", args, err)
	}

	rendered := modecmd.Render(first)

	second, err := modecmd.Parse(mode, rendered)
	if err != nil {
		t.Fatalf("Parse(Render(%v)) = %v, error = %v", args, rendered, err)
	}

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("round trip changed the activation:\n from %v\n via  %v\n  got %+v\n want %+v",
			args, rendered, second, first)
	}

	return second
}
