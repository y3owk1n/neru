package modifierstate

import (
	"slices"

	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// Key is one modifier key on the live keyboard. Left and right keys both
// count as holding the modifier.
type Key struct {
	// Keycode is the backend's key identifier. Opaque here.
	Keycode uint32
	// Modifier is the modifier this key produces.
	Modifier action.Modifiers
	// Held is whether the keyboard reports the key down right now.
	Held bool
	// Canonical marks the one key per modifier Neru presses to present it.
	Canonical bool
}

// Edit is one key a plan touches and the modifier it presents. The modifier
// is carried so the backend can announce it to the event tap without a second
// keymap read.
type Edit struct {
	// Keycode identifies the key to the backend that read it.
	Keycode uint32
	// Modifier is the modifier this key presents.
	Modifier action.Modifiers
}

// Plan is the pair of edits that make the keyboard present exactly the
// requested modifiers for the length of one injection.
type Plan struct {
	// Suppress are held keys whose modifier wasn't requested. Released before
	// injecting, pressed again after.
	Suppress []Edit
	// Press are requested modifiers not already held. Pressed before
	// injecting, released after.
	Press []Edit
}

// PlanFor works out how to present exactly requested, given the live keyboard.
//
// A requested modifier already held (by the user or a sticky modifier) is left
// alone. Key state is one bit, so pressing it again would make our release
// look like the user let go. Keys with no keycode are skipped, and a shared
// keycode is read once, under its first name.
func PlanFor(keys []Key, requested action.Modifiers) Plan {
	var (
		plan      Plan
		presented action.Modifiers
	)

	readable := distinctKeys(keys)

	for _, key := range readable {
		if !key.Held {
			continue
		}

		if requested.Has(key.Modifier) {
			presented |= key.Modifier

			continue
		}

		plan.Suppress = append(plan.Suppress, key.edit())
	}

	for _, key := range readable {
		if key.Canonical && requested.Has(key.Modifier) && !presented.Has(key.Modifier) {
			plan.Press = append(plan.Press, key.edit())
			presented |= key.Modifier
		}
	}

	return plan
}

// edit returns the keycode and modifier of k.
func (k Key) edit() Edit {
	return Edit{Keycode: k.Keycode, Modifier: k.Modifier}
}

// distinctKeys drops keys with no keycode and repeats of an earlier keycode.
func distinctKeys(keys []Key) []Key {
	distinct := make([]Key, 0, len(keys))
	seen := make(map[uint32]struct{}, len(keys))

	for _, key := range keys {
		if key.Keycode == 0 {
			continue
		}

		if _, repeat := seen[key.Keycode]; repeat {
			continue
		}

		seen[key.Keycode] = struct{}{}

		distinct = append(distinct, key)
	}

	return distinct
}

// Restore reports which suppressed keys to press again after the injection,
// given the keycodes held now. Everything is pressed back except keys that
// already read down, since something pressed them after we let go.
func (p Plan) Restore(held []uint32) []Edit {
	var restore []Edit

	for _, edit := range p.Suppress {
		if slices.Contains(held, edit.Keycode) {
			continue
		}

		restore = append(restore, edit)
	}

	return restore
}
