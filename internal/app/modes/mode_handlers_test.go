package modes

import (
	"context"
	"image"
	"reflect"
	"slices"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	"github.com/y3owk1n/neru/v2/internal/app/components/grid"
	"github.com/y3owk1n/neru/v2/internal/app/components/hints"
	"github.com/y3owk1n/neru/v2/internal/app/components/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

// stepExecFoo is an on-exit step for these cases. Its content doesn't matter.
const stepExecFoo = "exec foo"

// activationRecordingMode is a minimal Mode used to capture the activation an
// external command hands to a mode through ActivateMode.
type activationRecordingMode struct {
	last modecmd.Activation
}

func (m *activationRecordingMode) Activate(
	activation modecmd.Activation,
) {
	m.last = activation
}
func (m *activationRecordingMode) HandleKey(string) {}
func (m *activationRecordingMode) Exit()            {}

func (m *activationRecordingMode) RefreshForMonitorMove(context.Context, image.Rectangle) {}

// newHandlerWithRecordingMode builds a handler whose only mode records what it
// was activated with.
func newHandlerWithRecordingMode(mode domain.Mode) (*Handler, *activationRecordingMode) {
	recorder := &activationRecordingMode{}
	handler := newHandlerWithState(handlerState{
		logger:   zap.NewNop(),
		appState: state.NewAppState(),
		modes:    map[domain.Mode]Mode{mode: recorder},
	})

	return handler, recorder
}

func TestActivateMode_Delegates(t *testing.T) {
	act := actionLeftClick
	modifier := keyPartCmd
	strategy := strategyVision
	labelDirection := dirReverse
	depth := 3
	given := true
	holdCursor := false

	tests := []struct {
		name string
		want modecmd.Activation
	}{
		{
			name: "hints, which accepts the element-detection flags",
			want: modecmd.Activation{
				Mode:                  domain.ModeHints,
				Action:                &act,
				Modifier:              &modifier,
				OnExit:                []string{stepExecFoo},
				Repeat:                &given,
				Toggle:                &given,
				Search:                &given,
				HideOnEmptySearch:     &given,
				ExitOnUnmatched:       &given,
				SplitWord:             &given,
				CursorFollowSelection: &holdCursor,
				FilterRoles:           []string{"AXButton"},
				FilterTextContains:    []string{"OK"},
				Strategy:              &strategy,
				LabelDirection:        &labelDirection,
			},
		},
		{
			name: "recursive grid, the one mode that zooms",
			want: modecmd.Activation{
				Mode:                  domain.ModeRecursiveGrid,
				Action:                &act,
				Modifier:              &modifier,
				OnExit:                []string{stepExecFoo},
				Repeat:                &given,
				Toggle:                &given,
				CursorFollowSelection: &holdCursor,
				ZoomToDepth:           &depth,
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			handler, recorder := newHandlerWithRecordingMode(testCase.want.Mode)

			handler.ActivateMode(testCase.want)

			if !reflect.DeepEqual(recorder.last, testCase.want) {
				t.Fatalf("mode was activated with %+v, want %+v", recorder.last, testCase.want)
			}
		})
	}
}

func TestActivateMode_StaleOnExit(t *testing.T) {
	handler, recorder := newHandlerWithRecordingMode(domain.ModeGrid)

	// Absent: normalized to a non-nil empty value so the mode clears its stored
	// steps.
	handler.ActivateMode(modecmd.Activation{Mode: domain.ModeGrid})

	if recorder.last.OnExit == nil {
		t.Fatal("expected omitted --on-exit to be normalized to a non-nil clear value")
	}

	if len(recorder.last.OnExit) != 0 {
		t.Fatalf("expected normalized on-exit to be empty, got %v", recorder.last.OnExit)
	}

	// Given but empty: already the clear value, and it stays one.
	handler.ActivateMode(modecmd.Activation{Mode: domain.ModeGrid, OnExit: []string{}})

	if recorder.last.OnExit == nil || len(recorder.last.OnExit) != 0 {
		t.Fatalf("expected a given-but-empty --on-exit to stay a clear value, got %v",
			recorder.last.OnExit)
	}

	// Explicit --on-exit steps must pass through untouched, in order.
	want := []string{stepExecFoo, "action sleep 0.1"}
	handler.ActivateMode(modecmd.Activation{Mode: domain.ModeGrid, OnExit: want})

	if !slices.Equal(recorder.last.OnExit, want) {
		t.Fatalf("expected on-exit %v to pass through, got %v", want, recorder.last.OnExit)
	}
}

func TestCurrentModeOnExit(t *testing.T) {
	hintsExit := []string{"action left_click", "action restore_cursor_pos"}
	gridExit := []string{"exec grid-done"}
	rgExit := []string{domain.ModeString(domain.ModeRecursiveGrid)}

	hintsCtx := &hints.Context{}
	hintsCtx.SetOnExit(hintsExit)

	gridCtx := &grid.Context{}
	gridCtx.SetOnExit(gridExit)

	rgCtx := &recursivegrid.Context{}
	rgCtx.SetOnExit(rgExit)

	appState := state.NewAppState()
	handler := newHandlerWithState(handlerState{
		appState:      appState,
		hints:         &components.HintsComponent{Context: hintsCtx},
		grid:          &components.GridComponent{Context: gridCtx},
		recursiveGrid: &components.RecursiveGridComponent{Context: rgCtx},
	})

	cases := []struct {
		mode domain.Mode
		want []string
	}{
		{domain.ModeHints, hintsExit},
		{domain.ModeGrid, gridExit},
		{domain.ModeRecursiveGrid, rgExit},
	}
	for _, testCase := range cases {
		appState.SetMode(testCase.mode)

		got := handler.currentModeOnExit()
		if !slices.Equal(got, testCase.want) {
			t.Fatalf("currentModeOnExit() for %v = %v, want %v",
				testCase.mode, got, testCase.want)
		}
	}

	appState.SetMode(domain.ModeScroll)

	if got := handler.currentModeOnExit(); got != nil {
		t.Fatalf("currentModeOnExit() for non-action mode = %v, want nil", got)
	}
}
