package modes

import (
	"context"
	"image"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	hintscomponent "github.com/y3owk1n/neru/v2/internal/app/components/hints"
	"github.com/y3owk1n/neru/v2/internal/app/components/scroll"
	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	domainhint "github.com/y3owk1n/neru/v2/internal/domain/hint"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

type recordingMode struct {
	keys chan string
}

func (m *recordingMode) Activate(modecmd.Activation) {}
func (m *recordingMode) HandleKey(key string)        { m.keys <- key }
func (m *recordingMode) Exit()                       {}

func (m *recordingMode) RefreshForMonitorMove(context.Context, image.Rectangle) {}

func TestHandleKeyPress_StickyStripped(t *testing.T) {
	t.Parallel()

	appState := state.NewAppState()
	appState.SetMode(domain.ModeRecursiveGrid)

	mode := &recordingMode{keys: make(chan string, 1)}
	hotkeyActions := make(chan string, 1)

	handler := newHandlerWithState(handlerState{
		config: &configpkg.Config{
			RecursiveGrid: configpkg.RecursiveGridConfig{
				Hotkeys: map[string]configpkg.StringOrStringArray{
					"Ctrl+C": {"exit"},
				},
			},
		},
		logger:        zap.NewNop(),
		appState:      appState,
		modifierState: state.NewModifierState(),
		modes: map[domain.Mode]Mode{
			domain.ModeRecursiveGrid: mode,
		},
		screenBounds: image.Rect(0, 0, 100, 100),
		executeActionSequence: func(_ string, steps []string, _ []string) {
			hotkeyActions <- strings.Join(steps, ",")
		},
	})
	handler.modifierState.Toggle(action.ModCtrl)

	handler.HandleKeyPress("Ctrl+c")

	select {
	case got := <-mode.keys:
		if got != "c" {
			t.Fatalf("mode key = %q, want %q", got, "c")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for stripped mode key")
	}

	select {
	case got := <-hotkeyActions:
		t.Fatalf("sticky modifier leaked into hotkey action %q", got)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestHandleKeyPress_NewKeymap(t *testing.T) {
	t.Parallel()

	appState := state.NewAppState()
	appState.SetMode(domain.ModeRecursiveGrid)

	configWithBinding := func(steps ...string) *configpkg.Config {
		return &configpkg.Config{
			RecursiveGrid: configpkg.RecursiveGridConfig{
				Hotkeys: map[string]configpkg.StringOrStringArray{
					"j": steps,
				},
			},
		}
	}

	ran := make(chan string, 1)

	handler := newHandlerWithState(handlerState{
		config:        configWithBinding("action scroll_down"),
		logger:        zap.NewNop(),
		appState:      appState,
		modifierState: state.NewModifierState(),
		modes: map[domain.Mode]Mode{
			domain.ModeRecursiveGrid: &recordingMode{keys: make(chan string, 1)},
		},
		// The binding goes to the sequence executor in order, named by its key.
		executeActionSequence: func(source string, steps []string, _ []string) {
			ran <- source + ":" + strings.Join(steps, ",")
		},
	})

	handler.HandleKeyPress("j")
	waitForStep(t, ran, "j:action scroll_down")
	waitForFreeSlots(t, handler)

	handler.UpdateConfig(configWithBinding("action scroll_up", "action go_top"))

	handler.HandleKeyPress("j")
	waitForStep(t, ran, "j:action scroll_up,action go_top")
}

// waitForStep waits for a dispatched step. Steps run on a separate goroutine.
func waitForStep(t *testing.T, ran <-chan string, want string) {
	t.Helper()

	select {
	case got := <-ran:
		if got != want {
			t.Fatalf("the key ran %q, want %q", got, want)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for the key to run %q", want)
	}
}

// waitForFreeSlots waits until every binding's sequence has released its
// single-flight slot. A press of the same key before that is dropped as a
// repeat.
func waitForFreeSlots(t *testing.T, handler *Handler) {
	t.Helper()

	deadline := time.Now().Add(time.Second)

	for {
		handler.seqMu.Lock()
		free := len(handler.seqInFlight) == 0
		handler.seqMu.Unlock()

		if free {
			return
		}

		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for a sequence to release its slot")
		}

		time.Sleep(time.Millisecond)
	}
}

func TestHandleKeyPress_HintSearch(t *testing.T) {
	t.Parallel()

	appState := state.NewAppState()
	appState.SetMode(domain.ModeHints)

	handler := newHandlerWithState(handlerState{
		config: &configpkg.Config{
			Hints: configpkg.HintsConfig{
				Hotkeys: map[string]configpkg.StringOrStringArray{
					"/": {"action search_hints"},
				},
			},
		},
		logger:        zap.NewNop(),
		appState:      appState,
		modifierState: state.NewModifierState(),
		hints: &components.HintsComponent{
			Context: &hintscomponent.Context{},
		},
		modes: map[domain.Mode]Mode{},
		executeActionSequence: func(_ string, steps []string, _ []string) {
			t.Fatalf("hotkey action should be skipped during hint search, got %v", steps)
		},
	})

	elem, _ := element.NewElement(
		"search",
		image.Rect(0, 0, 20, 20),
		element.RoleButton,
		element.WithTitle("Slash Target"),
	)
	collection := domainhint.NewCollection([]*domainhint.Interface{
		mustNewModeHint("AA", elem),
	})

	handler.mu.Lock()
	manager := domainhint.NewManager(handler.logger, &handler.mu)
	handler.hints.Context.SetManager(manager)

	err := handler.hints.Context.SetHints(collection)
	if err != nil {
		t.Fatalf("SetHints: %v", err)
	}

	handler.hints.Context.SetSearchActive(true)
	handler.mu.Unlock()

	handler.HandleKeyPress("/")

	if got := handler.hints.Context.SearchQuery(); got != "/" {
		t.Fatalf("search query = %q, want %q", got, "/")
	}
}

func TestHandleHintsModeKey_Unmatched(t *testing.T) {
	t.Parallel()

	setupHandler := func(exitOnUnmatched bool) *Handler {
		appState := state.NewAppState()
		appState.SetMode(domain.ModeHints)

		handler := newHandlerWithState(handlerState{
			config:        &configpkg.Config{},
			logger:        zap.NewNop(),
			appState:      appState,
			cursorState:   state.NewCursorState(),
			modifierState: state.NewModifierState(),
			scroll:        &components.ScrollComponent{Context: &scroll.Context{}},
			hints: &components.HintsComponent{
				Context: &hintscomponent.Context{},
			},
			modes: map[domain.Mode]Mode{},
		})
		handler.modes[domain.ModeHints] = NewHintsMode(&handler.handlerState)

		elem, _ := element.NewElement(
			"target",
			image.Rect(0, 0, 20, 20),
			element.RoleButton,
		)
		collection := domainhint.NewCollection([]*domainhint.Interface{
			mustNewModeHint("AA", elem),
		})

		handler.mu.Lock()
		manager := domainhint.NewManager(handler.logger, &handler.mu)
		handler.hints.Context.SetManager(manager)
		handler.hints.Context.SetExitOnUnmatched(exitOnUnmatched)
		_ = handler.hints.Context.SetHints(collection)
		handler.hints.Context.SetRouter(domainhint.NewRouter(manager, handler.logger))
		handler.mu.Unlock()

		return handler
	}

	t.Run(
		"when exit-on-unmatched is false, unmatched key keeps hints mode open",
		func(t *testing.T) {
			t.Parallel()

			handler := setupHandler(false)

			handler.HandleKeyPress("z")

			handler.mu.Lock()
			defer handler.mu.Unlock()

			if handler.appState.CurrentMode() != domain.ModeHints {
				t.Fatalf(
					"current mode = %v, want %v",
					handler.appState.CurrentMode(),
					domain.ModeHints,
				)
			}
		},
	)

	t.Run("when exit-on-unmatched is true, unmatched key exits hints mode", func(t *testing.T) {
		t.Parallel()

		handler := setupHandler(true)

		handler.HandleKeyPress("z")

		handler.mu.Lock()
		defer handler.mu.Unlock()

		if handler.appState.CurrentMode() != domain.ModeIdle {
			t.Fatalf(
				"current mode = %v, want %v (exited)",
				handler.appState.CurrentMode(),
				domain.ModeIdle,
			)
		}
	})
}

// newHeldRepeatTestHandler builds a recursive grid handler with "j" bound to a
// held repeat action. The long delays keep the repeat on its initial timer.
func newHeldRepeatTestHandler() *Handler {
	appState := state.NewAppState()
	appState.SetMode(domain.ModeRecursiveGrid)

	return newHandlerWithState(handlerState{
		ctx: context.Background(),
		config: &configpkg.Config{
			RecursiveGrid: configpkg.RecursiveGridConfig{
				Hotkeys: map[string]configpkg.StringOrStringArray{
					"j": {"action scroll_down"},
				},
			},
			HeldRepeat: configpkg.HeldRepeatConfig{
				Enabled:      true,
				InitialDelay: 10_000,
				Interval:     10_000,
			},
		},
		logger:        zap.NewNop(),
		appState:      appState,
		modifierState: state.NewModifierState(),
		modes: map[domain.Mode]Mode{
			domain.ModeRecursiveGrid: &recordingMode{keys: make(chan string, 1)},
		},
		screenBounds:          image.Rect(0, 0, 100, 100),
		executeActionSequence: func(_ string, _ []string, _ []string) {},
	})
}

// A fed key (`action feed --mode`) has no physical key up.
func TestHandleFedKeyPress_OwnRepeat(t *testing.T) {
	t.Parallel()

	handler := newHeldRepeatTestHandler()

	handler.HandleFedKeyPress("j")

	handler.mu.Lock()
	defer handler.mu.Unlock()

	if handler.heldRepeatingKey != "" {
		t.Fatalf(
			"fed key left a held repeat active; heldRepeatingKey = %q, want empty",
			handler.heldRepeatingKey,
		)
	}

	if handler.heldRepeatingCancel != nil {
		t.Fatal("fed key left the held-repeat cancel func set")
	}
}

func TestHandleFedKeyPress_PhysicalRepeat(t *testing.T) {
	t.Parallel()

	handler := newHeldRepeatTestHandler()

	// Simulate a physical hold that started a repeat.
	handler.HandleKeyPress("j")

	handler.mu.Lock()
	startedKey := handler.heldRepeatingKey
	handler.mu.Unlock()

	if startedKey != "j" {
		t.Fatalf(
			"physical press did not start held repeat; heldRepeatingKey = %q, want %q",
			startedKey,
			"j",
		)
	}

	// Feeding the same key must not cancel the physically held repeat.
	handler.HandleFedKeyPress("j")

	handler.mu.Lock()
	defer handler.mu.Unlock()

	if handler.heldRepeatingKey != "j" {
		t.Fatalf(
			"fed key canceled a physically held repeat; heldRepeatingKey = %q, want %q",
			handler.heldRepeatingKey,
			"j",
		)
	}

	// Stop the repeat goroutine so it doesn't outlive the test.
	handler.stopHeldRepeat()
}

func TestModeHotkeyOverride(t *testing.T) {
	t.Parallel()

	cfg := &configpkg.Config{
		Hints: configpkg.HintsConfig{
			Hotkeys: map[string]configpkg.StringOrStringArray{
				"Primary+Ctrl+F": {"recursive_grid"},
				"Escape":         {"idle"},
			},
		},
		Grid: configpkg.GridConfig{
			Hotkeys: map[string]configpkg.StringOrStringArray{
				"Primary+Ctrl+F": {"scroll"},
			},
		},
	}

	// Hotkey dispatch passes the platform key (e.g. "Cmd+Ctrl+F" on macOS) and
	// config stores the "Primary+..." alias. Build lookup keys as
	// registerHotkeys does.
	overrideKey := keyvocab.CanonicalHotkeyForPlatform("Primary+Ctrl+F")
	unboundGlobalKey := keyvocab.CanonicalHotkeyForPlatform("Primary+Shift+G")

	tests := []struct {
		name        string
		mode        domain.Mode
		key         string
		wantActions []string
		wantOK      bool
	}{
		{
			name:        "active mode binds the key: per-mode action overrides the global binding",
			mode:        domain.ModeHints,
			key:         overrideKey,
			wantActions: []string{"recursive_grid"},
			wantOK:      true,
		},
		{
			name:   "active mode does not bind the key: no override, global hotkey still fires (#21 preserved)",
			mode:   domain.ModeHints,
			key:    unboundGlobalKey,
			wantOK: false,
		},
		{
			name:   "idle: a global launcher is never overridden",
			mode:   domain.ModeIdle,
			key:    overrideKey,
			wantOK: false,
		},
		{
			name:        "override is scoped to the active mode's own hotkey table",
			mode:        domain.ModeGrid,
			key:         overrideKey,
			wantActions: []string{"scroll"},
			wantOK:      true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			appState := state.NewAppState()
			appState.SetMode(testCase.mode)

			handler := newHandlerWithState(handlerState{
				config:   cfg,
				logger:   zap.NewNop(),
				appState: appState,
			})

			actions, ok := handler.ModeHotkeyOverride(testCase.key)
			if ok != testCase.wantOK {
				t.Fatalf(
					"ModeHotkeyOverride(%q) ok = %v, want %v",
					testCase.key,
					ok,
					testCase.wantOK,
				)
			}

			if !testCase.wantOK {
				return
			}

			if len(actions) != len(testCase.wantActions) {
				t.Fatalf("actions = %v, want %v", actions, testCase.wantActions)
			}

			for i := range actions {
				if actions[i] != testCase.wantActions[i] {
					t.Fatalf("actions = %v, want %v", actions, testCase.wantActions)
				}
			}
		})
	}
}

func mustNewModeHint(label string, elem *element.Element) *domainhint.Interface {
	hint, err := domainhint.NewHint(label, elem, image.Point{})
	if err != nil {
		panic(err)
	}

	return hint
}
