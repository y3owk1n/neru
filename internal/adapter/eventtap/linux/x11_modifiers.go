//go:build linux

package linux

import "github.com/y3owk1n/neru/v2/internal/domain/keyvocab"

// x11ModifierTrack is the X11 grab's modifier state for sticky toggles. Evdev
// arms its own way (evdevSession.armIfClear). TestStickyArming checks that
// both dispatch the same toggles.
type x11ModifierTrack struct {
	// held is every modifier down, Neru's XTest holds included.
	held linuxModifierState
	// physical is the modifiers the user pressed since the grab. A sticky
	// modifier Neru holds through XTest is left out, so a tap of its other key
	// still clears it.
	physical linuxModifierState
}

// x11BeginModifiers starts tracking with the modifiers held at grab time, so
// their releases don't arm detection early. With none held it arms now, as
// evdev does.
func (et *EventTap) x11BeginModifiers(held linuxModifierState) x11ModifierTrack {
	if held.allZero() {
		et.stickyArmDetection()
	}

	return x11ModifierTrack{held: held}
}

// x11ModifierKey handles a modifier press or release that isn't a repeat, and
// dispatches its sticky toggle.
func (et *EventTap) x11ModifierKey(track *x11ModifierTrack, modifier string, isDown bool) {
	// A mode switch, or releases hidden by a yield, can leave detection off
	// with nothing held.
	if isDown && !et.stickyDetectionArmed() && track.held.allZero() {
		et.stickyArmDetection()
	}

	track.held.update(modifier, isDown)

	if et.consumeSyntheticModifierEvent(modifier, isDown) {
		return
	}

	wasHeld := track.physical.held(modifier)
	track.physical.update(modifier, isDown)

	if wasHeld != track.physical.held(modifier) && et.stickyToggleEnabled() &&
		et.stickyDetectionArmed() {
		et.dispatchKey(keyvocab.ModifierToggleEvent(modifier, isDown))
	}

	// Re-arm once nothing is held, so releasing the activation chord doesn't
	// toggle.
	if !isDown && !et.stickyDetectionArmed() && track.held.allZero() {
		et.stickyArmDetection()
	}
}

// resync takes the modifiers held after a yield. Neru's own XTest holds are
// left out of physical, or they hide a release the user made.
func (track *x11ModifierTrack) resync(held linuxModifierState) {
	injected := track.held.minus(track.physical)
	track.held = held
	track.physical.capAt(held.minus(injected))
}
