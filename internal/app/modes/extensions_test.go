package modes

import (
	"context"
	"fmt"
	"image"
	"slices"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

// extensionAxis is one optional extension from extensions.go and the type
// assertion that checks whether a mode implements it.
type extensionAxis struct {
	name    extensionName
	carried func(Mode) bool
}

// allExtensions lists every optional extension. Add a new one here and the
// matrix checks it for every mode.
var allExtensions = []extensionAxis{
	{
		name: extensionSelectionTracking,
		carried: func(mode Mode) bool {
			_, ok := mode.(selectionTracker)

			return ok
		},
	},
	{
		name: extensionCellNavigation,
		carried: func(mode Mode) bool {
			_, ok := mode.(cellNavigator)

			return ok
		},
	},
	{
		name: extensionBisecting,
		carried: func(mode Mode) bool {
			_, ok := mode.(bisector)

			return ok
		},
	},
	{
		name: extensionCursorFollow,
		carried: func(mode Mode) bool {
			_, ok := mode.(cursorFollowSelector)

			return ok
		},
	},
	{
		name: extensionExitSteps,
		carried: func(mode Mode) bool {
			_, ok := mode.(exitStepReporter)

			return ok
		},
	},
	{
		name: extensionInputEditing,
		carried: func(mode Mode) bool {
			_, ok := mode.(inputEditor)

			return ok
		},
	},
	{
		name: extensionHotkeyOverrides,
		carried: func(mode Mode) bool {
			_, ok := mode.(hotkeyOverrideReporter)

			return ok
		},
	},
	{
		name: extensionThemeRefresh,
		carried: func(mode Mode) bool {
			_, ok := mode.(themeRefresher)

			return ok
		},
	},
	{
		name: extensionScreenRefresh,
		carried: func(mode Mode) bool {
			_, ok := mode.(screenRefresher)

			return ok
		},
	},
	{
		name: extensionStrategyReport,
		carried: func(mode Mode) bool {
			_, ok := mode.(strategyReporter)

			return ok
		},
	},
	{
		name: extensionScopeReport,
		carried: func(mode Mode) bool {
			_, ok := mode.(captureScopeReporter)

			return ok
		},
	},
	{
		name: extensionSelectionRegion,
		carried: func(mode Mode) bool {
			_, ok := mode.(selectionRegionReporter)

			return ok
		},
	},
}

// modeExtensionMatrix lists the optional extensions each mode implements. An
// empty list means none. The modes area guide explains this check.
var modeExtensionMatrix = map[domain.Mode][]extensionName{
	domain.ModeHints: {
		extensionCursorFollow,
		extensionExitSteps,
		extensionInputEditing,
		extensionHotkeyOverrides,
		extensionThemeRefresh,
		extensionScreenRefresh,
		extensionStrategyReport,
		extensionScopeReport,
	},
	domain.ModeGrid: {
		extensionSelectionTracking,
		extensionCellNavigation,
		extensionCursorFollow,
		extensionExitSteps,
		extensionInputEditing,
		extensionHotkeyOverrides,
		extensionThemeRefresh,
		extensionScreenRefresh,
		extensionScopeReport,
		extensionSelectionRegion,
	},
	domain.ModeRecursiveGrid: {
		extensionSelectionTracking,
		extensionCellNavigation,
		extensionCursorFollow,
		extensionExitSteps,
		extensionInputEditing,
		extensionHotkeyOverrides,
		extensionThemeRefresh,
		extensionScreenRefresh,
		extensionScopeReport,
		extensionSelectionRegion,
	},
	domain.ModeBisect: {
		extensionBisecting,
		extensionSelectionTracking,
		extensionCursorFollow,
		extensionInputEditing,
		extensionHotkeyOverrides,
		extensionThemeRefresh,
		extensionScreenRefresh,
		extensionScopeReport,
		extensionSelectionRegion,
	},
	domain.ModeScroll: {
		extensionHotkeyOverrides,
	},
	domain.ModeMonitorSelect: {
		extensionInputEditing,
		extensionThemeRefresh,
	},
	domain.ModeCustom: {
		extensionHotkeyOverrides,
	},
	domain.ModeVim: {
		extensionCursorFollow,
		extensionHotkeyOverrides,
		extensionThemeRefresh,
		extensionScreenRefresh,
		extensionScopeReport,
	},
}

// TestModeExtensionMatrix fails for a mode added to newModes until its row is
// filled in.
func TestModeExtensionMatrix(t *testing.T) {
	handler := NewHandler(HandlerDeps{})

	for _, problem := range checkModeExtensions(handler.modes, modeExtensionMatrix) {
		t.Error(problem)
	}
}

func TestCheckModeExtensions_Empty(t *testing.T) {
	// An unnamed mode value, standing in for the next one added.
	newMode := domain.Mode(90)

	tests := []struct {
		name       string
		registered map[domain.Mode]Mode
		matrix     map[domain.Mode][]extensionName
	}{
		{
			name:       "a registered mode with no row at all",
			registered: map[domain.Mode]Mode{newMode: &stubMode{}},
			matrix:     map[domain.Mode][]extensionName{},
		},
		{
			name: "a mode carrying an extension its row does not state",
			registered: map[domain.Mode]Mode{
				newMode: &stubSelectionTrackingMode{stubMode{}},
			},
			matrix: map[domain.Mode][]extensionName{newMode: {}},
		},
		{
			name:       "a mode whose row claims an extension it does not carry",
			registered: map[domain.Mode]Mode{newMode: &stubMode{}},
			matrix:     map[domain.Mode][]extensionName{newMode: {extensionCellNavigation}},
		},
		{
			name:       "a row for a mode nothing registered",
			registered: map[domain.Mode]Mode{},
			matrix:     map[domain.Mode][]extensionName{newMode: {}},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			problems := checkModeExtensions(testCase.registered, testCase.matrix)
			if len(problems) == 0 {
				t.Fatal("expected the matrix to reject this, got no problems reported")
			}
		})
	}
}

func TestCheckModeExtensions_Full(t *testing.T) {
	newMode := domain.Mode(90)

	problems := checkModeExtensions(
		map[domain.Mode]Mode{
			newMode: &stubSelectionTrackingMode{stubMode{}},
		},
		map[domain.Mode][]extensionName{newMode: {extensionSelectionTracking}},
	)
	if len(problems) != 0 {
		t.Fatalf("expected a fully stated mode to pass, got %v", problems)
	}
}

func TestActiveModeEffect_Declined(t *testing.T) {
	core, logs := observer.New(zap.DebugLevel)

	appState := state.NewAppState()
	handler := newHandlerWithState(handlerState{
		appState: appState,
		logger:   zap.New(core),
	})

	appState.SetMode(domain.ModeScroll)

	handler.BackspaceCurrentMode()

	declined := logs.FilterLevelExact(zap.DebugLevel).All()
	if len(declined) != 1 {
		t.Fatalf("backspace in scroll mode logged %d debug entries, want 1", len(declined))
	}

	wantMode := domain.ModeString(domain.ModeScroll)

	fields := declined[0].ContextMap()
	if got := fields["mode"]; got != wantMode {
		t.Errorf("declined effect named mode %v, want %q", got, wantMode)
	}

	if got := fields["extension"]; got != string(extensionInputEditing) {
		t.Errorf("declined effect named extension %v, want %q", got, extensionInputEditing)
	}
}

func TestActiveModeExtension_NoGetter(t *testing.T) {
	core, logs := observer.New(zap.DebugLevel)

	appState := state.NewAppState()
	handler := newHandlerWithState(handlerState{
		appState: appState,
		logger:   zap.New(core),
	})

	appState.SetMode(domain.ModeScroll)

	if _, ok := handler.CurrentSelectionPoint(); ok {
		t.Fatal("scroll mode reported a selection point")
	}

	if _, ok := handler.CursorFollowSelection(); ok {
		t.Fatal("scroll mode reported a cursor-follow preference")
	}

	if logs.Len() != 0 {
		t.Fatalf("absent getters logged %v, want silence", logs.All())
	}
}

// checkModeExtensions lists the mismatches between registered modes and the
// matrix.
func checkModeExtensions(
	registered map[domain.Mode]Mode,
	matrix map[domain.Mode][]extensionName,
) []string {
	var problems []string

	for mode, impl := range registered {
		modeName := domain.ModeString(mode)

		stated, hasRow := matrix[mode]
		if !hasRow {
			problems = append(problems, fmt.Sprintf(
				"mode %q (domain.Mode(%d)) is registered but has no row in "+
					"modeExtensionMatrix: state which optional extensions it carries",
				modeName, int(mode),
			))

			continue
		}

		for _, axis := range allExtensions {
			want := slices.Contains(stated, axis.name)

			if got := axis.carried(impl); got != want {
				problems = append(problems, fmt.Sprintf(
					"mode %q carries %q = %t, matrix says %t",
					modeName, axis.name, got, want,
				))
			}
		}

		for _, name := range stated {
			known := slices.ContainsFunc(allExtensions, func(axis extensionAxis) bool {
				return axis.name == name
			})
			if !known {
				problems = append(problems, fmt.Sprintf(
					"mode %q names unknown extension %q", modeName, name,
				))
			}
		}
	}

	for mode := range matrix {
		if _, isRegistered := registered[mode]; !isRegistered {
			problems = append(problems, fmt.Sprintf(
				"modeExtensionMatrix has a row for %q, which is not a registered mode",
				domain.ModeString(mode),
			))
		}
	}

	return problems
}

// stubMode implements no optional extension.
type stubMode struct{}

func (m *stubMode) Activate(modecmd.Activation)                            {}
func (m *stubMode) HandleKey(string)                                       {}
func (m *stubMode) Exit()                                                  {}
func (m *stubMode) RefreshForMonitorMove(context.Context, image.Rectangle) {}

// stubSelectionTrackingMode implements only selectionTracker.
type stubSelectionTrackingMode struct {
	stubMode
}

func (m *stubSelectionTrackingMode) SelectionPoint() (image.Point, bool) {
	return image.Point{}, false
}

func (m *stubSelectionTrackingMode) SelectionWrites() uint64 { return 0 }

func (m *stubSelectionTrackingMode) ClearSelectionPoint() bool { return false }

func (m *stubSelectionTrackingMode) PlaceSelectionPoint(image.Point) {}

func (m *stubSelectionTrackingMode) SelectionAnchor() (image.Point, bool) {
	return image.Point{}, false
}
