package modifierstate_test

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/modifierstate"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// keycodes are arbitrary. A plan only ever passes them back.
const (
	shiftLeft    = 50
	controlLeft  = 37
	controlRight = 105
	altLeft      = 64
	superLeft    = 133
)

// keycodeModifiers maps each key to the modifiers it presents, so tests can
// build plan edits from keys.
var keycodeModifiers = map[uint32]action.Modifiers{
	shiftLeft:    action.ModShift,
	controlLeft:  action.ModCtrl,
	controlRight: action.ModCtrl,
	altLeft:      action.ModAlt,
	superLeft:    action.ModCmd,
}

// edits builds one half of a plan from the keys it touches.
func edits(keycodes ...uint32) []modifierstate.Edit {
	if len(keycodes) == 0 {
		return nil
	}

	built := make([]modifierstate.Edit, 0, len(keycodes))
	for _, keycode := range keycodes {
		built = append(built, modifierstate.Edit{
			Keycode:  keycode,
			Modifier: keycodeModifiers[keycode],
		})
	}

	return built
}

func TestPlanFor_UnaskedHeldModifier(t *testing.T) {
	keys := []modifierstate.Key{
		{Keycode: controlLeft, Modifier: action.ModCtrl, Held: true, Canonical: true},
		{Keycode: shiftLeft, Modifier: action.ModShift, Canonical: true},
	}

	plan := modifierstate.PlanFor(keys, 0)

	if !equalEdits(plan.Suppress, edits(controlLeft)) {
		t.Fatalf("PlanFor suppressed %v, want the held ctrl key %d", plan.Suppress, controlLeft)
	}

	if len(plan.Press) != 0 {
		t.Fatalf("PlanFor pressed %v for an unmodified injection, want nothing", plan.Press)
	}
}

func TestPlanFor_OverHeldChord(t *testing.T) {
	keys := []modifierstate.Key{
		{Keycode: controlLeft, Modifier: action.ModCtrl, Held: true, Canonical: true},
		{Keycode: altLeft, Modifier: action.ModAlt, Held: true, Canonical: true},
		{Keycode: shiftLeft, Modifier: action.ModShift, Canonical: true},
	}

	plan := modifierstate.PlanFor(keys, action.ModShift)

	if !equalEdits(plan.Suppress, edits(controlLeft, altLeft)) {
		t.Fatalf(
			"PlanFor suppressed %v, want the held chord keys %d and %d",
			plan.Suppress,
			controlLeft,
			altLeft,
		)
	}

	if !equalEdits(plan.Press, edits(shiftLeft)) {
		t.Fatalf(
			"PlanFor pressed %v, want the shift key %d the click asked for",
			plan.Press,
			shiftLeft,
		)
	}

	if restore := plan.Restore(nil); !equalEdits(restore, edits(controlLeft, altLeft)) {
		t.Fatalf("Restore = %v, want both chord keys pressed back after the click", restore)
	}
}

func TestPlanFor_AlreadyHeld(t *testing.T) {
	keys := []modifierstate.Key{
		{Keycode: controlLeft, Modifier: action.ModCtrl, Held: true, Canonical: true},
		{Keycode: controlRight, Modifier: action.ModCtrl},
		{Keycode: shiftLeft, Modifier: action.ModShift, Canonical: true},
	}

	plan := modifierstate.PlanFor(keys, action.ModCtrl|action.ModShift)

	if len(plan.Suppress) != 0 {
		t.Fatalf(
			"PlanFor suppressed %v, want nothing: both modifiers were asked for",
			plan.Suppress,
		)
	}

	if !equalEdits(plan.Press, edits(shiftLeft)) {
		t.Fatalf("PlanFor pressed %v, want only the unheld shift key %d", plan.Press, shiftLeft)
	}
}

func TestPlanFor_EveryUnwantedKey(t *testing.T) {
	keys := []modifierstate.Key{
		{Keycode: controlLeft, Modifier: action.ModCtrl, Held: true, Canonical: true},
		{Keycode: controlRight, Modifier: action.ModCtrl, Held: true},
		{Keycode: altLeft, Modifier: action.ModAlt, Held: true, Canonical: true},
	}

	plan := modifierstate.PlanFor(keys, action.ModAlt)

	want := edits(controlLeft, controlRight)
	if !equalEdits(plan.Suppress, want) {
		t.Fatalf("PlanFor suppressed %v, want %v", plan.Suppress, want)
	}
}

func TestPlanFor_NoKeycode(t *testing.T) {
	keys := []modifierstate.Key{
		{Keycode: 0, Modifier: action.ModCtrl, Held: true, Canonical: true},
		{Keycode: 0, Modifier: action.ModCmd, Canonical: true},
	}

	plan := modifierstate.PlanFor(keys, action.ModCmd)

	if len(plan.Suppress) != 0 || len(plan.Press) != 0 {
		t.Fatalf("PlanFor planned %v / %v for keycode 0, want nothing", plan.Suppress, plan.Press)
	}
}

// TestPlanFor_SharedKeycode matches X11 layouts that put
// Meta on Alt or Super.
func TestPlanFor_SharedKeycode(t *testing.T) {
	keys := []modifierstate.Key{
		{Keycode: altLeft, Modifier: action.ModAlt, Held: true, Canonical: true},
		{Keycode: altLeft, Modifier: action.ModCmd, Held: true},
	}

	plan := modifierstate.PlanFor(keys, 0)

	want := edits(altLeft)
	if !equalEdits(plan.Suppress, want) {
		t.Fatalf("PlanFor suppressed %v, want %v", plan.Suppress, want)
	}
}

func TestPlanFor_OnlyHeldKeySuppressed(t *testing.T) {
	keys := []modifierstate.Key{
		{Keycode: altLeft, Modifier: action.ModAlt, Held: true, Canonical: true},
		{Keycode: altLeft, Modifier: action.ModCmd, Held: true},
		{Keycode: superLeft, Modifier: action.ModCmd, Canonical: true},
	}

	plan := modifierstate.PlanFor(keys, action.ModCmd)

	if !equalEdits(plan.Suppress, edits(altLeft)) {
		t.Fatalf("PlanFor suppressed %v, want the held alt key %d", plan.Suppress, altLeft)
	}

	if !equalEdits(plan.Press, edits(superLeft)) {
		t.Fatalf("PlanFor pressed %v, want the super key %d to present the requested cmd",
			plan.Press, superLeft)
	}
}

func TestPlan_RestoreKeyDownAgain(t *testing.T) {
	plan := modifierstate.Plan{Suppress: edits(controlLeft, altLeft)}

	got := plan.Restore([]uint32{altLeft, shiftLeft})

	want := edits(controlLeft)
	if !equalEdits(got, want) {
		t.Fatalf("Restore() = %v, want %v", got, want)
	}
}

// equalEdits reports whether got matches want exactly, in order.
func equalEdits(got, want []modifierstate.Edit) bool {
	if len(got) != len(want) {
		return false
	}

	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}

	return true
}
