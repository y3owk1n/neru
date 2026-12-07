//go:build windows

package windows

import (
	"errors"
	"fmt"
	"sync"

	"github.com/y3owk1n/neru/internal/adapter/platform/modifierstate"
	"github.com/y3owk1n/neru/internal/domain/action"
)

// windowsModifierKeys lists every modifier virtual key, canonical first.
//
// Both sides are listed since either one presents the modifier. The left key
// is canonical and is what SendInput presses. VK_SHIFT, VK_CONTROL and VK_MENU
// are left out because GetAsyncKeyState reports them for either side and a
// plan would count one hold twice.
var windowsModifierKeys = []struct {
	key       uint16
	modifier  action.Modifiers
	canonical bool
}{
	{vkLShift, action.ModShift, true},
	{vkRShift, action.ModShift, false},
	{vkLControl, action.ModCtrl, true},
	{vkRControl, action.ModCtrl, false},
	{vkLMenu, action.ModAlt, true},
	{vkRMenu, action.ModAlt, false},
	{vkLWin, action.ModCmd, true},
	{vkRWin, action.ModCmd, false},
}

// isModifierVirtualKey reports whether vk is one of windowsModifierKeys.
func isModifierVirtualKey(vk uint32) bool {
	for _, key := range windowsModifierKeys {
		if uint32(key.key) == vk {
			return true
		}
	}

	return false
}

// modifierKeysFrom reads every modifier key's state through down.
func modifierKeysFrom(down func(vk uint32) bool) []modifierstate.Key {
	keys := make([]modifierstate.Key, 0, len(windowsModifierKeys))

	for _, key := range windowsModifierKeys {
		keys = append(keys, modifierstate.Key{
			Keycode:   uint32(key.key),
			Modifier:  key.modifier,
			Held:      down(uint32(key.key)),
			Canonical: key.canonical,
		})
	}

	return keys
}

// heldModifierKeycodes returns the modifier keys held right now.
func heldModifierKeycodes() []uint32 {
	var held []uint32

	for _, key := range modifierKeysFrom(isVirtualKeyDown) {
		if key.Held {
			held = append(held, key.Keycode)
		}
	}

	return held
}

// modifierHoldMu serializes holds from the keyboard read to the release. Mode
// and IPC actions run on different goroutines, and overlapping holds would
// plan against each other's edits and leave a held ctrl reading up.
var modifierHoldMu sync.Mutex

// releasedDuringHold is the modifier keys the user let go of during the open
// hold, nil when no hold is open. The keyboard hook fills it. A suppressed key
// reads up either way, so release needs this to avoid pressing back a key the
// user already released.
var (
	releasedDuringHoldMu sync.Mutex
	releasedDuringHold   map[uint32]struct{}
)

// noteModifierReleased records a physical modifier key up during a hold.
func noteModifierReleased(vk uint32) {
	releasedDuringHoldMu.Lock()
	defer releasedDuringHoldMu.Unlock()

	if releasedDuringHold != nil {
		releasedDuringHold[vk] = struct{}{}
	}
}

func beginReleaseTracking() {
	releasedDuringHoldMu.Lock()
	defer releasedDuringHoldMu.Unlock()

	releasedDuringHold = make(map[uint32]struct{})
}

func endReleaseTracking() map[uint32]struct{} {
	releasedDuringHoldMu.Lock()
	defer releasedDuringHoldMu.Unlock()

	released := releasedDuringHold
	releasedDuringHold = nil

	return released
}

// modifierHold is the modifier edits made for one injection, keys released
// and keys pressed.
type modifierHold struct {
	plan modifierstate.Plan
}

// holdModifiers makes the keyboard hold exactly modifiers and returns the hold
// that undoes it. SendInput events have no modifier field, so a scroll_down
// bound to Ctrl+J would arrive as ctrl+scroll, a zoom (#1483). Already held
// keys that were asked for stay untouched. A failed injection rolls back.
//
// Each key sent has neruInjectedTag. The hold keeps modifierHoldMu locked until
// release, and the caller must call release on every path, failure included.
func holdModifiers(modifiers action.Modifiers) (modifierHold, error) {
	modifierHoldMu.Lock()
	beginReleaseTracking()

	hold := modifierHold{plan: modifierstate.PlanFor(modifierKeysFrom(isVirtualKeyDown), modifiers)}

	for index, edit := range hold.plan.Suppress {
		err := sendKeyboardInput(uint16(edit.Keycode), true)
		if err != nil {
			hold.plan.Suppress = hold.plan.Suppress[:index]
			hold.plan.Press = nil
			hold.release()

			return modifierHold{}, err
		}
	}

	for index, edit := range hold.plan.Press {
		err := sendKeyboardInput(uint16(edit.Keycode), false)
		if err != nil {
			hold.plan.Press = hold.plan.Press[:index]
			hold.release()

			return modifierHold{}, err
		}
	}

	return hold, nil
}

// release lets go of what the hold pressed and presses back what it
// suppressed. It skips keys already down again and keys the user released
// during the hold (releasedDuringHold).
//
// Errors are dropped so they don't mask the wrapped action's result.
func (h modifierHold) release() {
	defer modifierHoldMu.Unlock()

	released := endReleaseTracking()

	for _, edit := range h.plan.Press {
		_ = sendKeyboardInput(uint16(edit.Keycode), true)
	}

	if len(h.plan.Suppress) == 0 {
		return
	}

	for _, edit := range h.plan.Restore(heldModifierKeycodes()) {
		if _, userReleased := released[edit.Keycode]; userReleased {
			continue
		}

		_ = sendKeyboardInput(uint16(edit.Keycode), false)
	}
}

// windowsDragModifiers keeps a mouse down's hold until the mouse up that ends
// the drag. Keys are action.MouseButton values.
var windowsDragModifiers modifierstate.Stash

// keepForRelease stashes the hold for button's release. The modifiers stay
// down for the drag.
//
// Only the plan is kept. The lock and release tracking are dropped here so a
// scroll mid drag can take them. Like X11, a suppressed key the user lets go
// of mid drag is pressed back at the end and reads held until tapped again.
func (h modifierHold) keepForRelease(button action.MouseButton) {
	defer modifierHoldMu.Unlock()

	endReleaseTracking()
	windowsDragModifiers.Put(uint32(button), h.plan)
}

// resumeModifierHold reuses the hold that button's press kept. If Neru made no
// press, it starts a fresh hold of modifiers. The release replays the press's
// plan, so the drag's modifiers are decided once.
//
// Like holdModifiers, the returned hold keeps modifierHoldMu locked until
// release.
func resumeModifierHold(
	button action.MouseButton,
	modifiers action.Modifiers,
) (modifierHold, error) {
	modifierHoldMu.Lock()

	if plan, held := windowsDragModifiers.Take(uint32(button)); held {
		beginReleaseTracking()

		return modifierHold{plan: plan}, nil
	}

	modifierHoldMu.Unlock()

	return holdModifiers(modifiers)
}

var errUnknownModifier = errors.New("unknown modifier")

// PostModifierKey presses or releases the canonical key for a modifier (shift,
// ctrl, alt, cmd). The event tap's PostModifierEvent uses it to hold sticky
// modifiers. Events carry neruInjectedTag so the hook ignores them.
func PostModifierKey(modifier string, isDown bool) error {
	var key uint16

	switch modifier {
	case modNameShift:
		key = vkLShift
	case modNameCtrl:
		key = vkLControl
	case modNameAlt:
		key = vkLMenu
	case modNameCmd:
		key = vkLWin
	default:
		return fmt.Errorf("%w: %q", errUnknownModifier, modifier)
	}

	return sendKeyboardInput(key, !isDown)
}
