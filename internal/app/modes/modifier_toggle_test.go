package modes

import (
	"testing"
	"time"

	"go.uber.org/zap"

	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

func TestParseModifierEvent(t *testing.T) {
	tests := []struct {
		key      string
		wantMod  action.Modifiers
		wantDown bool
		wantOk   bool
	}{
		// Down events
		{"__modifier_shift_down", action.ModShift, true, true},
		{"__modifier_cmd_down", action.ModCmd, true, true},
		{"__modifier_alt_down", action.ModAlt, true, true},
		{"__modifier_ctrl_down", action.ModCtrl, true, true},
		{"__modifier_CMD_down", action.ModCmd, true, true},
		{"__modifier_Shift_down", action.ModShift, true, true},
		// Up events
		{"__modifier_shift_up", action.ModShift, false, true},
		{"__modifier_cmd_up", action.ModCmd, false, true},
		{"__modifier_alt_up", action.ModAlt, false, true},
		{"__modifier_ctrl_up", action.ModCtrl, false, true},
		{"__modifier_CMD_up", action.ModCmd, false, true},
		// Invalid: ok=false always comes with zero values.
		{"__modifier_shift", 0, false, false},
		{"__modifier_cmd", 0, false, false},
		{"__modifier_foo_down", 0, false, false}, // has _down suffix but unknown modifier
		{"__modifier_foo_up", 0, false, false},   // has _up suffix but unknown modifier
		{"__modifier", 0, false, false},
		{"shift", 0, false, false},
		{"cmd", 0, false, false},
		{"", 0, false, false},
	}

	for _, testCase := range tests {
		t.Run(testCase.key, func(t *testing.T) {
			mod, isDown, ok := parseModifierEvent(testCase.key)
			if ok != testCase.wantOk {
				t.Errorf(
					"parseModifierEvent(%q) ok = %v, want %v",
					testCase.key,
					ok,
					testCase.wantOk,
				)

				return
			}

			if mod != testCase.wantMod {
				t.Errorf(
					"parseModifierEvent(%q) mod = %v, want %v",
					testCase.key,
					mod,
					testCase.wantMod,
				)
			}

			if isDown != testCase.wantDown {
				t.Errorf(
					"parseModifierEvent(%q) isDown = %v, want %v",
					testCase.key,
					isDown,
					testCase.wantDown,
				)
			}
		})
	}
}

// newTestHandler creates a minimal Handler suitable for testing sticky modifier behavior.
// The debounceNotify channel is buffered so the timer callback never blocks.
func newTestHandler() *Handler {
	return newHandlerWithState(handlerState{
		logger:         zap.NewNop(),
		modifierState:  state.NewModifierState(),
		debounceNotify: make(chan struct{}, 16),
		config: &configpkg.Config{
			StickyModifiers: configpkg.StickyModifiersConfig{
				Enabled:        true,
				TapMaxDuration: 300,
			},
		},
	})
}

// awaitDebounce blocks until the debounce timer callback finishes, failing
// after 1s. Caller must not hold h.mu, the callback takes it.
func awaitDebounce(t *testing.T, h *Handler) {
	t.Helper()

	select {
	case <-h.debounceNotify:
		// Timer callback completed.
	case <-time.After(1 * time.Second):
		t.Fatal("Timed out waiting for debounce timer to complete")
	}
}

func TestHandleModifierToggle_Single(t *testing.T) {
	testHandler := newTestHandler()
	// Shift down then Shift up should toggle Shift on.
	testHandler.mu.Lock()
	testHandler.handleModifierToggle("__modifier_shift_down")
	testHandler.handleModifierToggle("__modifier_shift_up")
	testHandler.mu.Unlock()
	awaitDebounce(t, testHandler)

	if got := testHandler.modifierState.Current(); got != action.ModShift {
		t.Errorf("Expected ModShift after single tap, got %v", got)
	}
	// Shift down then Shift up again should toggle Shift off.
	testHandler.mu.Lock()
	testHandler.handleModifierToggle("__modifier_shift_down")
	testHandler.handleModifierToggle("__modifier_shift_up")
	testHandler.mu.Unlock()
	awaitDebounce(t, testHandler)

	if got := testHandler.modifierState.Current(); got != 0 {
		t.Errorf("Expected 0 after double tap, got %v", got)
	}
}

func TestHandleModifierToggle_FourAtOnce(t *testing.T) {
	testHandler := newTestHandler()
	// Simulate pressing all four modifiers simultaneously:
	// Cmd, Shift, Alt and Ctrl down, then Cmd, Shift, Alt and Ctrl up.
	testHandler.mu.Lock()
	testHandler.handleModifierToggle("__modifier_cmd_down")
	testHandler.handleModifierToggle("__modifier_shift_down")
	testHandler.handleModifierToggle("__modifier_alt_down")
	testHandler.handleModifierToggle("__modifier_ctrl_down")
	testHandler.handleModifierToggle("__modifier_cmd_up")
	testHandler.handleModifierToggle("__modifier_shift_up")
	testHandler.handleModifierToggle("__modifier_alt_up")
	testHandler.handleModifierToggle("__modifier_ctrl_up")
	testHandler.mu.Unlock()
	awaitDebounce(t, testHandler)
	awaitDebounce(t, testHandler)
	awaitDebounce(t, testHandler)
	awaitDebounce(t, testHandler)

	got := testHandler.modifierState.Current()

	want := action.ModCmd | action.ModShift | action.ModAlt | action.ModCtrl
	if got != want {
		t.Errorf(
			"Expected all four modifiers (%v) after simultaneous press, got %v",
			want,
			got,
		)
	}
}

func TestHandleModifierToggle_ReverseRelease(t *testing.T) {
	testHandler := newTestHandler()
	// Release order reversed from press order:
	// Cmd down, Shift down, Alt down, Alt up, Shift up, Cmd up.
	testHandler.mu.Lock()
	testHandler.handleModifierToggle("__modifier_cmd_down")
	testHandler.handleModifierToggle("__modifier_shift_down")
	testHandler.handleModifierToggle("__modifier_alt_down")
	testHandler.handleModifierToggle("__modifier_alt_up")
	testHandler.handleModifierToggle("__modifier_shift_up")
	testHandler.handleModifierToggle("__modifier_cmd_up")
	testHandler.mu.Unlock()
	awaitDebounce(t, testHandler)
	awaitDebounce(t, testHandler)
	awaitDebounce(t, testHandler)

	got := testHandler.modifierState.Current()

	want := action.ModCmd | action.ModShift | action.ModAlt
	if got != want {
		t.Errorf(
			"Expected Cmd+Shift+Alt (%v) with reversed release order, got %v",
			want,
			got,
		)
	}
}

func TestHandleModifierToggle_RegularKey(t *testing.T) {
	testHandler := newTestHandler()
	// Cmd down, Shift down, a regular key that cancels, Cmd up, Shift up.
	// Neither should toggle because a regular key intervened.
	testHandler.mu.Lock()
	testHandler.handleModifierToggle("__modifier_cmd_down")
	testHandler.handleModifierToggle("__modifier_shift_down")
	testHandler.cancelPendingModifierToggle() // simulates regular key press
	testHandler.handleModifierToggle("__modifier_cmd_up")
	testHandler.handleModifierToggle("__modifier_shift_up")
	testHandler.mu.Unlock()

	if got := testHandler.modifierState.Current(); got != 0 {
		t.Errorf("Expected 0 after regular key canceled pending, got %v", got)
	}
}

// A key the tap can't name still makes Ctrl part of a chord.
func TestHandleModifierToggle_UnnamedKey(t *testing.T) {
	testHandler := newTestHandler()

	testHandler.mu.Lock()
	testHandler.handleModifierToggle("__modifier_ctrl_down")
	testHandler.handleKeyPress(keyvocab.UnnamedKeyEvent)
	testHandler.handleModifierToggle("__modifier_ctrl_up")
	timers := len(testHandler.pendingModifierTimers)
	testHandler.mu.Unlock()

	if timers != 0 {
		t.Errorf("Ctrl around an unnamed key left %d toggle timer(s), want none", timers)
	}

	if got := testHandler.modifierState.Current(); got != 0 {
		t.Errorf("Ctrl around an unnamed key went sticky: %v", got)
	}
}

// The release comes with the press still pending, so only the chord mark
// stops the toggle.
func TestHandleModifierToggle_UsedInChord(t *testing.T) {
	testHandler := newTestHandler()

	testHandler.mu.Lock()
	testHandler.handleModifierToggle("__modifier_cmd_down")
	testHandler.markHeldModifiersUsedInChord()
	testHandler.handleModifierToggle("__modifier_cmd_up")
	pending := len(testHandler.pendingModifierKeys)
	timers := len(testHandler.pendingModifierTimers)
	testHandler.mu.Unlock()

	if pending != 0 || timers != 0 {
		t.Errorf(
			"a release after chord use left %d pending down(s) and %d toggle timer(s), want none",
			pending,
			timers,
		)
	}

	if got := testHandler.modifierState.Current(); got != 0 {
		t.Errorf("Expected 0 after chord usage, got %v", got)
	}
}

func TestHandleModifierToggle_AfterChord(t *testing.T) {
	tests := []struct {
		name string
		// Whether the chord key reaches the handler. A passed-through chord
		// or a global hotkey doesn't.
		chordKey bool
		// Whether the tap delivers the chord modifier's release. macOS hides it.
		chordRelease bool
	}{
		{"release delivered", true, true},
		{"release hidden", true, false},
		{"passed through, release hidden", false, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			testHandler := newTestHandler()

			testHandler.mu.Lock()
			testHandler.handleModifierToggle("__modifier_cmd_down")

			if test.chordKey {
				testHandler.markHeldModifiersUsedInChord()
			}

			testHandler.cancelPendingModifierToggle()

			if test.chordRelease {
				testHandler.handleModifierToggle("__modifier_cmd_up")
			}

			testHandler.handleModifierToggle("__modifier_cmd_down")
			testHandler.handleModifierToggle("__modifier_cmd_up")
			testHandler.mu.Unlock()
			awaitDebounce(t, testHandler)

			if got := testHandler.modifierState.Current(); got != action.ModCmd {
				t.Errorf("Expected ModCmd after fresh tap following chord use, got %v", got)
			}
		})
	}
}

func TestHandleModifierToggle_SuppressedActivationModifierDoesNotToggleUntilRepressed(
	t *testing.T,
) {
	testHandler := newTestHandler()

	testHandler.SuppressModifiersUntilReleased(action.ModCmd | action.ModShift)

	testHandler.mu.Lock()
	testHandler.handleModifierToggle("__modifier_cmd_up")
	testHandler.handleModifierToggle("__modifier_shift_up")
	testHandler.mu.Unlock()

	if got := testHandler.modifierState.Current(); got != 0 {
		t.Errorf("Expected 0 after suppressed activation modifier release, got %v", got)
	}

	testHandler.mu.Lock()
	testHandler.handleModifierToggle("__modifier_cmd_down")
	testHandler.handleModifierToggle("__modifier_cmd_up")
	testHandler.mu.Unlock()
	awaitDebounce(t, testHandler)

	if got := testHandler.modifierState.Current(); got != action.ModCmd {
		t.Errorf("Expected ModCmd after fresh press following suppression, got %v", got)
	}
}

func TestHandleModifierToggle_SuppressExpiry(t *testing.T) {
	testHandler := newTestHandler()

	testHandler.SuppressModifiersUntilReleased(action.ModCmd)
	testHandler.suppressedUntil = time.Now().Add(-time.Millisecond)

	testHandler.mu.Lock()
	testHandler.handleModifierToggle("__modifier_cmd_down")
	testHandler.handleModifierToggle("__modifier_cmd_up")
	testHandler.mu.Unlock()
	awaitDebounce(t, testHandler)

	if got := testHandler.modifierState.Current(); got != action.ModCmd {
		t.Errorf("Expected ModCmd after expired suppression, got %v", got)
	}
}

func TestHandleModifierToggle_Disabled(t *testing.T) {
	testHandler := newTestHandler()
	testHandler.config.StickyModifiers.Enabled = false

	handled := testHandler.handleModifierToggle("__modifier_shift_down")
	if handled {
		t.Error("Expected handleModifierToggle to return false when disabled")
	}
}

func TestHandleModifierToggle_HeldTooLong(t *testing.T) {
	testHandler := newTestHandler()
	testHandler.config.StickyModifiers.TapMaxDuration = 100

	testHandler.mu.Lock()
	defer testHandler.mu.Unlock()

	testHandler.handleModifierToggle("__modifier_shift_down")
	// Backdate the down to fake a 200 ms hold.
	testHandler.pendingModifierKeys[action.ModShift] = time.Now().Add(-200 * time.Millisecond)
	testHandler.handleModifierToggle("__modifier_shift_up")

	if len(testHandler.pendingModifierTimers) != 0 {
		t.Error("Expected no sticky toggle scheduled after holding too long")
	}
}

func TestHandleModifierToggle_ZeroThreshold(t *testing.T) {
	testHandler := newTestHandler()
	testHandler.config.StickyModifiers.TapMaxDuration = 0 // disabled
	// Even a "long hold" should toggle when threshold is 0.
	testHandler.mu.Lock()
	testHandler.handleModifierToggle("__modifier_shift_down")
	testHandler.pendingModifierKeys[action.ModShift] = time.Now().Add(-10 * time.Second)
	testHandler.handleModifierToggle("__modifier_shift_up")
	testHandler.mu.Unlock()
	awaitDebounce(t, testHandler)

	if got := testHandler.modifierState.Current(); got != action.ModShift {
		t.Errorf("Expected ModShift with zero threshold (always toggle), got %v", got)
	}
}

// Karabiner sends this when it remaps Option+h to Left Arrow (#625).
func TestHandleModifierToggle_DebounceCancel(t *testing.T) {
	testHandler := newTestHandler()

	testHandler.mu.Lock()
	testHandler.handleModifierToggle("__modifier_shift_down")
	testHandler.handleModifierToggle("__modifier_shift_up")

	// A regular key in the debounce window cancels the pending entry and the
	// timer.
	testHandler.cancelPendingModifierToggle()
	testHandler.mu.Unlock()

	if got := testHandler.modifierState.Current(); got != 0 {
		t.Errorf("Expected 0 after debounce timer canceled by regular key, got %v", got)
	}

	// Verify no timers are left dangling.
	if len(testHandler.pendingModifierTimers) != 0 {
		t.Errorf(
			"Expected no pending timers after cancel, got %d",
			len(testHandler.pendingModifierTimers),
		)
	}
}
