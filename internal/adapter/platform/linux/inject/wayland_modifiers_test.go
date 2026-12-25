//go:build linux

package inject

import (
	"errors"
	"slices"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

const (
	ctrlDown = "ctrl down"
	ctrlUp   = "ctrl up"
)

// errVirtualKeyboardRefused is the recorder's error for a failed key event.
var errVirtualKeyboardRefused = errors.New("virtual keyboard refused the event")

// modifierRecorder fakes the virtual keyboard, recording key events in order
// and failing the press the test names.
type modifierRecorder struct {
	failPress string
	events    []string
}

func (r *modifierRecorder) event(modifier string, isDown bool) error {
	if isDown && modifier == r.failPress {
		return errVirtualKeyboardRefused
	}

	direction := "up"
	if isDown {
		direction = "down"
	}

	r.events = append(r.events, modifier+" "+direction)

	return nil
}

func withModifierRecorder(t *testing.T, recorder *modifierRecorder) {
	t.Helper()

	original := waylandModifierEvent
	waylandModifierEvent = recorder.event

	t.Cleanup(func() { waylandModifierEvent = original })
}

func assertEvents(t *testing.T, got []string, want []string) {
	t.Helper()

	if !slices.Equal(got, want) {
		t.Fatalf("key events = %v, want %v", got, want)
	}
}

// TestPressWaylandModifiers_Unwind exists because the virtual
// keyboard dispatcher refcounts holders. Releasing a modifier that never went
// down can release a key the user is holding.
func TestPressWaylandModifiers_Unwind(t *testing.T) {
	recorder := &modifierRecorder{failPress: "alt"}
	withModifierRecorder(t, recorder)

	pressed, err := pressWaylandModifiers(
		action.ModShift | action.ModCtrl | action.ModAlt | action.ModCmd,
	)
	if err == nil {
		t.Fatal("pressWaylandModifiers() succeeded, want the recorder's refusal")
	}

	if pressed != 0 {
		t.Fatalf("pressWaylandModifiers() reported %v held after failing, want none", pressed)
	}

	assertEvents(t, recorder.events, []string{
		"shift down", ctrlDown, ctrlUp, "shift up",
	})
}

func TestPressWaylandModifiers_ToRelease(t *testing.T) {
	recorder := &modifierRecorder{}
	withModifierRecorder(t, recorder)

	pressed, err := pressWaylandModifiers(action.ModCtrl | action.ModCmd)
	if err != nil {
		t.Fatalf("pressWaylandModifiers() = %v, want no error", err)
	}

	if pressed != action.ModCtrl|action.ModCmd {
		t.Fatalf("pressWaylandModifiers() reported %v, want ctrl and cmd", pressed)
	}

	assertEvents(t, recorder.events, []string{ctrlDown, "cmd down"})
}

func TestReleaseWaylandModifiers_OnFailure(t *testing.T) {
	recorder := &modifierRecorder{}
	withModifierRecorder(t, recorder)

	waylandModifierEvent = func(modifier string, isDown bool) error {
		if modifier == "cmd" {
			return errVirtualKeyboardRefused
		}

		return recorder.event(modifier, isDown)
	}

	err := releaseWaylandModifiers(action.ModShift | action.ModAlt | action.ModCmd)
	if !errors.Is(err, errVirtualKeyboardRefused) {
		t.Fatalf("releaseWaylandModifiers() = %v, want the recorder's refusal", err)
	}

	assertEvents(t, recorder.events, []string{"alt up", "shift up"})
}
