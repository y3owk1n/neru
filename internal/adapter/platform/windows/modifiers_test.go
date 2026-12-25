//go:build windows

package windows

import (
	"slices"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/modifierstate"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// keyboardHolding fakes the key-state probe for a keyboard holding exactly
// keys.
func keyboardHolding(keys ...uint16) func(uint32) bool {
	return func(vk uint32) bool {
		return slices.Contains(keys, uint16(vk))
	}
}

func keycodes(edits []modifierstate.Edit) []uint32 {
	codes := make([]uint32, 0, len(edits))
	for _, edit := range edits {
		codes = append(codes, edit.Keycode)
	}

	return codes
}

// TestModifierKeysFrom_LiveKeyboard includes #1483, a plain
// scroll bound to a ctrl chord.
func TestModifierKeysFrom_LiveKeyboard(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		held         []uint16
		requested    action.Modifiers
		wantSuppress []uint32
		wantPress    []uint32
	}{
		{
			name:         "user-held ctrl is suppressed for a plain scroll",
			held:         []uint16{vkLControl},
			requested:    0,
			wantSuppress: []uint32{vkLControl},
		},
		{
			name:         "right-hand ctrl is suppressed too",
			held:         []uint16{vkRControl},
			requested:    0,
			wantSuppress: []uint32{vkRControl},
		},
		{
			name:      "held ctrl is left alone when asked for",
			held:      []uint16{vkLControl},
			requested: action.ModCtrl,
		},
		{
			name:      "an unheld modifier is pressed on its canonical key",
			requested: action.ModShift,
			wantPress: []uint32{vkLShift},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			plan := modifierstate.PlanFor(
				modifierKeysFrom(keyboardHolding(testCase.held...)),
				testCase.requested,
			)

			if got := keycodes(plan.Suppress); !slices.Equal(got, testCase.wantSuppress) {
				t.Errorf("Suppress = %#x, want %#x", got, testCase.wantSuppress)
			}

			if got := keycodes(plan.Press); !slices.Equal(got, testCase.wantPress) {
				t.Errorf("Press = %#x, want %#x", got, testCase.wantPress)
			}
		})
	}
}

func TestNoteModifierReleased_OpenHold(t *testing.T) {
	noteModifierReleased(vkLShift)

	if released := endReleaseTracking(); len(released) != 0 {
		t.Fatalf("a release outside a hold was recorded: %v", released)
	}

	beginReleaseTracking()
	noteModifierReleased(vkLShift)

	released := endReleaseTracking()
	if _, ok := released[vkLShift]; !ok || len(released) != 1 {
		t.Fatalf("released = %v, want exactly left shift", released)
	}

	if again := endReleaseTracking(); again != nil {
		t.Fatalf("the record survived its hold: %v", again)
	}
}

func TestModifierHold_KeepForRelease(t *testing.T) {
	plan := modifierstate.Plan{
		Suppress: []modifierstate.Edit{
			{Keycode: vkLShift, Modifier: action.ModShift},
			{Keycode: vkRControl, Modifier: action.ModCtrl},
			{Keycode: vkLControl, Modifier: action.ModCtrl},
		},
		Press: []modifierstate.Edit{{Keycode: vkLMenu, Modifier: action.ModAlt}},
	}

	modifierHoldMu.Lock()
	beginReleaseTracking()

	// The right Ctrl comes up during the press, Shift during the drag.
	noteModifierReleased(vkRControl)
	modifierHold{plan: plan}.keepForRelease(action.ButtonLeft)

	if !modifierHoldMu.TryLock() {
		t.Fatal("keepForRelease kept the hold lock across the drag")
	}

	modifierHoldMu.Unlock()

	noteModifierReleased(vkLShift)

	if released := endReleaseTracking(); released != nil {
		t.Fatalf("release tracking stayed open across the drag: %v", released)
	}

	resumed, err := resumeModifierHold(action.ButtonLeft, 0)
	if err != nil {
		t.Fatalf("resumeModifierHold: %v", err)
	}

	if modifierHoldMu.TryLock() {
		modifierHoldMu.Unlock()
		t.Fatal("resumeModifierHold did not take the hold lock for the release")
	}

	noteModifierReleased(vkLControl)

	released := endReleaseTracking()
	modifierHoldMu.Unlock()

	if _, ok := released[vkLControl]; !ok {
		t.Fatalf("release tracking was not reopened for the release: %v", released)
	}

	if _, held := windowsDragModifiers.Take(uint32(action.ButtonLeft)); held {
		t.Fatal("the press's plan survived its release")
	}

	if got := keycodes(resumed.plan.Suppress); !slices.Equal(got, []uint32{vkLControl}) {
		t.Errorf("keys to restore = %#x, want only the left Ctrl still held at mouse-up", got)
	}

	if !slices.Equal(keycodes(resumed.plan.Press), keycodes(plan.Press)) {
		t.Errorf("keys to release = %+v, want %+v", resumed.plan.Press, plan.Press)
	}
}
