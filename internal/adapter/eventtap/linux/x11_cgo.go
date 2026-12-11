//go:build linux && cgo

package linux

/*
#cgo linux pkg-config: x11 xtst
#include <stdlib.h>
#include "../../platform/linux/wayland_keymap.h"
#include "../../platform/linux/x11_eventtap.h"
*/
import "C"

import (
	"math/bits"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/platform"
	"github.com/y3owk1n/neru/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/internal/domain/keyvocab"
)

const (
	x11PollingInterval = 10 * time.Millisecond

	// x11GrabWarnAfter is how long a mode start waits for the keyboard before
	// warning. The server returns AlreadyGrabbed while the activating hotkey
	// is held, because a passive grab is still active on it.
	x11GrabWarnAfter = time.Second
	x11KeyBufferSize = 64
	x11BitsPerByte   = 8

	// XKB group lives in bits 13 and 14 of a key event's state.
	x11GroupShift = 13

	// x11MaxLayouts is the layout limit of a core XKB keymap.
	x11MaxLayouts = 4
	x11GroupMask  = 0x3 << x11GroupShift
)

// x11AutorepeatWarned limits the autorepeat warning to once per process.
var x11AutorepeatWarned sync.Once

// x11WarnedLayout is the missing layout last warned about, so the warning
// doesn't repeat every mode start.
var x11WarnedLayout atomic.Pointer[string]

// x11QueryModifierState counts the modifier keys held now, so keys held at
// grab time count down to zero on release and don't arm detection early.
func x11QueryModifierState(display *C.Display) linuxModifierState {
	var state linuxModifierState

	var keymap [32]C.char
	C.XQueryKeymap(display, &keymap[0])

	// Map X11 modifier keysyms to our canonical modifier names.
	type modifierKeysym struct {
		keysym   C.KeySym
		modifier string
	}
	modifierKeysyms := []modifierKeysym{
		{C.XK_Shift_L, evdevModifierShift},
		{C.XK_Shift_R, evdevModifierShift},
		{C.XK_Control_L, evdevModifierCtrl},
		{C.XK_Control_R, evdevModifierCtrl},
		{C.XK_Alt_L, evdevModifierAlt},
		{C.XK_Alt_R, evdevModifierAlt},
		{C.XK_Super_L, evdevModifierCmd},
		{C.XK_Super_R, evdevModifierCmd},
		{C.XK_Meta_L, evdevModifierCmd},
		{C.XK_Meta_R, evdevModifierCmd},
	}

	for _, modKey := range modifierKeysyms {
		keycode := C.XKeysymToKeycode(display, modKey.keysym)
		if keycode == 0 {
			continue
		}
		idx := int(keycode) / x11BitsPerByte
		bit := int(keycode) % x11BitsPerByte
		if idx < 32 && (keymap[idx]>>uint(bit))&1 != 0 {
			state.update(modKey.modifier, true)
		}
	}

	return state
}

// grabX11Keyboard grabs the keyboard, retrying until the activating key is
// released or the mode ends. No deadline. Keys go to the focused window until
// it succeeds, so it warns once after x11GrabWarnAfter.
func (et *EventTap) grabX11Keyboard(display *C.Display) bool {
	warnAt := time.Now().Add(x11GrabWarnAfter)
	warned := false

	for {
		status := C.neru_eventtap_grab_keyboard(display)
		if status == C.GrabSuccess {
			return true
		}

		if !warned && time.Now().After(warnAt) && et.logger != nil {
			et.logger.Warn(
				"Still waiting for the X11 keyboard; mode keys reach the focused window until it is free",
				zap.Int("grab_status", int(status)),
				zap.Duration("waited", x11GrabWarnAfter),
			)

			warned = true
		}

		// Answer a yield at once, since nothing is grabbed. Making it wait
		// would hold the handler lock while another client has the keyboard.
		select {
		case <-et.stopCh:
			return false
		case request := <-et.yieldCh:
			close(request.released)

			select {
			case <-request.sent:
			case <-et.stopCh:
				return false
			}
		case <-time.After(x11PollingInterval):
		}
	}
}

func (et *EventTap) runX11() {
	defer close(et.doneCh)

	// Never grab through XWayland. Compositors break the grab with a
	// synthetic Escape, which quits modes. run() already routes around this.
	if platform.DetectLinuxBackend().IsWayland() {
		return
	}

	if os.Getenv("DISPLAY") == "" {
		return
	}

	display := C.neru_eventtap_open()
	if display == nil {
		return
	}
	defer C.neru_eventtap_close(display)

	if C.neru_eventtap_set_detectable_autorepeat(display) == 0 {
		x11AutorepeatWarned.Do(func() {
			et.logger.Warn(
				"X server does not support detectable autorepeat; a held key repeats " +
					"at the server's autorepeat rate instead of held_repeat's",
			)
		})
	}

	if !et.grabX11Keyboard(display) {
		return
	}
	defer C.neru_eventtap_ungrab_keyboard(display)

	et.x11Grabbed.Store(true)
	defer et.x11Grabbed.Store(false)

	// Count modifiers held at grab time so their releases don't arm
	// detection early. With none held it arms now, as evdev does.
	modState := x11QueryModifierState(display)
	if modState.allZero() {
		et.stickyArmDetection()
	}

	// Read per activation, so a layout change applies at the next mode start.
	asciiGroups := uint(C.neru_eventtap_ascii_groups(display))
	forcedGroup := et.x11ForcedGroup(display)

	// Keycodes down since the grab. Detectable autorepeat repeats KeyPress,
	// and counting modifier repeats would keep sticky detection disarmed.
	down := make(map[C.uint]struct{})

	// Modifiers the user pressed since the grab. A sticky modifier Neru holds
	// through XTest is left out, so a tap of its other key still clears it.
	var physical linuxModifierState

	for {
		select {
		case <-et.stopCh:
			return
		default:
		}

		if C.neru_eventtap_pending(display) == 0 {
			select {
			case <-et.stopCh:
				return
			case request := <-et.yieldCh:
				if !et.yieldX11Keyboard(display, request) {
					return
				}

				// Keys may have changed while the window had them. Neru's own
				// XTest holds are left out, or they hide a release the user made.
				injected := modState.minus(physical)
				modState = x11QueryModifierState(display)
				physical.capAt(modState.minus(injected))
				x11ForgetReleasedKeys(display, down)
			case <-time.After(x11PollingInterval):
			}

			continue
		}

		var event C.XEvent
		eventType := C.neru_eventtap_next(display, &event)
		if eventType != C.KeyPress && eventType != C.KeyRelease {
			continue
		}

		xkey := (*C.XKeyEvent)(unsafe.Pointer(&event))

		_, wasDown := down[xkey.keycode]
		repeat := eventType == C.KeyPress && wasDown

		if eventType == C.KeyPress {
			down[xkey.keycode] = struct{}{}
		} else {
			delete(down, xkey.keycode)
		}

		buffer := make([]C.char, x11KeyBufferSize)
		var keysym C.KeySym
		C.XLookupString(xkey, &buffer[0], C.int(len(buffer)), &keysym, nil)

		if modifier := x11ModifierName(keysym); modifier != "" {
			if repeat {
				continue
			}

			isDown := eventType == C.KeyPress

			// A mode switch, or releases hidden by a yield, can leave detection
			// off with nothing held.
			if isDown && !et.stickyDetectionArmed() && modState.allZero() {
				et.stickyArmDetection()
			}

			modState.update(modifier, isDown)

			if et.consumeSyntheticModifierEvent(modifier, isDown) {
				continue
			}

			wasHeld := physical.held(modifier)
			physical.update(modifier, isDown)

			if wasHeld != physical.held(modifier) && et.stickyToggleEnabled() &&
				et.stickyDetectionArmed() {
				et.dispatchKey(keyvocab.ModifierToggleEvent(modifier, isDown))
			}

			// Re-arm once nothing is held, so releasing the activation chord
			// doesn't toggle.
			if !isDown && !et.stickyDetectionArmed() && modState.allZero() {
				et.stickyArmDetection()
			}

			continue
		}

		group := uint(xkey.state&x11GroupMask) >> x11GroupShift
		if reference, ok := x11ReferenceGroup(asciiGroups, forcedGroup, group); ok {
			group = reference
		}

		// The typed character keeps Shift, the name drops it, as on macOS:
		// Shift+; types ":".
		_, keysym = x11LookupInGroup(xkey, group, buffer)
		text := x11KeysymText(uint32(keysym))

		xkey.state &^= C.ShiftMask
		length, keysym := x11LookupInGroup(xkey, group, buffer)

		key := x11ChordFromLookup(&modState, length, buffer, keysym)
		if key == "" {
			continue
		}

		if eventType == C.KeyRelease {
			// KeyUpEvent keeps only the base key name.
			if keyUp := keyvocab.KeyUpEvent(key); keyUp != "" {
				et.dispatchKey(keyUp)
			}

			continue
		}

		et.dispatchTypedKey(key, text)
	}
}

// x11KeysymText returns the character a keysym types, or "" for none.
func x11KeysymText(keysym uint32) string {
	var buf [16]C.char
	if C.neru_xkb_keysym_text(C.uint32_t(keysym), &buf[0], C.size_t(len(buf))) != 0 {
		return ""
	}

	return C.GoString(&buf[0])
}

// yieldX11Keyboard ungrabs for one YieldKeyboard request and regrabs once the
// caller's keys are out. Returns false if the mode ended meanwhile.
// x11Grabbed stays set throughout, so a key sent before the regrab waits for
// the tap.
func (et *EventTap) yieldX11Keyboard(display *C.Display, request x11Yield) bool {
	C.neru_eventtap_ungrab_keyboard(display)
	close(request.released)

	select {
	case <-request.sent:
	case <-et.stopCh:
		return false
	}

	return et.grabX11Keyboard(display)
}

// x11ForgetReleasedKeys removes keys from down that the server no longer
// reports held. Their release went to the focused window.
func x11ForgetReleasedKeys(display *C.Display, down map[C.uint]struct{}) {
	var keymap [32]C.char
	C.XQueryKeymap(display, &keymap[0])

	for keycode := range down {
		if (keymap[keycode/x11BitsPerByte]>>(keycode%x11BitsPerByte))&1 == 0 {
			delete(down, keycode)
		}
	}
}

// x11ReferenceGroup picks the layout keys are named in. forced is the
// general.kb_layout_to_use index (-1 for none) and wins. Next is the active
// layout if ASCII-capable, as on macOS, then the first ASCII-capable one.
// Returns false when the active layout is already right.
func x11ReferenceGroup(asciiGroups uint, forced int, active uint) (uint, bool) {
	if forced >= 0 {
		return uint(forced), uint(forced) != active
	}

	if asciiGroups == 0 || asciiGroups&(1<<active) != 0 {
		return 0, false
	}

	return uint(bits.TrailingZeros(asciiGroups)), true
}

// x11LayoutNames lists the XKB names of the server keymap's layouts, in order.
func x11LayoutNames(display *C.Display) []string {
	cNames := make([]*C.char, x11MaxLayouts)

	count := int(
		C.neru_eventtap_layout_names(display, unsafe.SliceData(cNames), C.int(len(cNames))),
	)
	names := make([]string, count)

	for i := range count {
		names[i] = C.GoString(cNames[i])
		C.free(unsafe.Pointer(cNames[i]))
	}

	return names
}

// x11ForcedGroup returns the index of general.kb_layout_to_use in the keymap,
// or -1 if unset or missing. A missing layout warns once per value.
func (et *EventTap) x11ForcedGroup(display *C.Display) int {
	requested := requestedKeyboardLayout.Load()
	if requested == nil || *requested == "" {
		return -1
	}

	names := x11LayoutNames(display)
	if index := layoutIndex(names, *requested); index >= 0 {
		return index
	}

	if x11WarnedLayout.Swap(requested) != requested && et.logger != nil {
		et.logger.Warn(
			"Configured keyboard layout is not in the X server's keymap; using automatic selection",
			zap.String("layout_id", *requested),
			zap.Int("layouts", len(names)),
		)
	}

	return -1
}

// x11KeyboardLayouts lists the keymap's layouts and the one keys resolve in,
// for neru doctor. Opens its own connection.
func x11KeyboardLayouts() KeyboardLayouts {
	display := C.neru_eventtap_open()
	if display == nil {
		return KeyboardLayouts{}
	}
	defer C.neru_eventtap_close(display)

	layouts := KeyboardLayouts{Names: x11LayoutNames(display)}

	forced := -1
	if requested := RequestedKeyboardLayout(); requested != "" {
		forced = layoutIndex(layouts.Names, requested)
		layouts.Unmatched = forced < 0
	}

	active := int(C.neru_eventtap_active_group(display))
	asciiGroups := uint(C.neru_eventtap_ascii_groups(display))

	if active < 0 || (forced < 0 && asciiGroups == 0) {
		return layouts
	}

	group, renamed := x11ReferenceGroup(asciiGroups, forced, uint(active))
	if !renamed {
		group = uint(active)
	}

	if int(group) < len(layouts.Names) {
		layouts.Reference = layouts.Names[group]
	}

	return layouts
}

// x11LookupInGroup resolves a key event in group, so a binding stays on its
// physical key under another layout. The live lookup still decides modifiers,
// since remaps like ctrl:swapcaps belong to their layout.
func x11LookupInGroup(xkey *C.XKeyEvent, group uint, buffer []C.char) (C.int, C.KeySym) {
	xkey.state = xkey.state&^x11GroupMask | C.uint(group)<<x11GroupShift

	var keysym C.KeySym
	length := C.XLookupString(xkey, &buffer[0], C.int(len(buffer)), &keysym, nil)

	return length, keysym
}

// x11ChordFromLookup builds a key press name the same way as the evdev backend.
// Held modifiers come first in canonical order, then the key.
//
// The base key comes from the keysym, since with Ctrl held XLookupString gives
// a control character (Ctrl+C is \x03). The caller looks it up without Shift,
// matching the evdev backend.
//
// Other keysyms outside Latin-1 fall back to the server's character,
// unprefixed.
func x11ChordFromLookup(
	modState *linuxModifierState,
	length C.int,
	buffer []C.char,
	keysym C.KeySym,
) string {
	if base := x11BaseKeyName(uint32(keysym)); base != "" {
		return x11ChordName(modState, base)
	}

	return keyvocab.NormalizeKey(x11KeyFromLookup(length, buffer, keysym))
}

// x11ChordName joins the held modifiers to their key. Kept free of cgo for
// tests.
func x11ChordName(modState *linuxModifierState, base string) string {
	if base == "" {
		return ""
	}

	return keyvocab.NormalizeKey(modState.prefix() + base)
}

// x11BaseKeyName returns the name of a keysym's key, ignoring modifiers. Named keys come
// first, then NumLock on keypad keys by character, then Latin-1 keysyms, which
// equal their code point. Else "".
func x11BaseKeyName(keysym uint32) string {
	// Named keys first, so XK_space (0x20) becomes "Space".
	if name := x11KeysymName(C.KeySym(keysym)); name != "" {
		return name
	}

	if name := x11KeypadCharName(keysym); name != "" {
		return name
	}

	const (
		asciiPrintableFirst = 0x20
		asciiPrintableLast  = 0x7e
		latin1First         = 0xa0
		latin1Last          = 0xff
	)

	if (keysym >= asciiPrintableFirst && keysym <= asciiPrintableLast) ||
		(keysym >= latin1First && keysym <= latin1Last) {
		return string(rune(keysym))
	}

	return ""
}

// x11KeypadCharName returns the character a NumLock on keypad keysym types
// ("0", "*", "="), as the Wayland keymap names it. Else "".
func x11KeypadCharName(keysym uint32) string {
	const (
		keypadMultiply = 0xffaa // XK_KP_Multiply, first of the run to XK_KP_9
		keypad9        = 0xffb9 // XK_KP_9
		keypadEqual    = 0xffbd // XK_KP_Equal
		keypadToASCII  = 0xff80 // these keysyms minus this are their characters
	)

	if (keysym >= keypadMultiply && keysym <= keypad9) || keysym == keypadEqual {
		return string(rune(keysym - keypadToASCII))
	}

	return ""
}

func x11KeyFromLookup(length C.int, buffer []C.char, keysym C.KeySym) string {
	var key string
	if length > 0 {
		key = C.GoStringN(&buffer[0], length)
	} else {
		key = x11KeysymName(keysym)
	}

	return keyvocab.NormalizeKey(key)
}

// x11KeypadBeginName is the keypad center key with NumLock off, named "5" as
// on the Wayland keymap.
const x11KeypadBeginName = "5"

// x11KeysymName returns names for the keysyms XLookupString gives no usable
// character for. Keys without an entry are dropped.
//
// Keypad keysyms (NumLock off) fold onto the main keyboard names, as
// neru_normalize_xkb_name does in internal/adapter/platform/linux/wayland_keymap.c.
// With NumLock on they name by character in x11KeypadCharName.
func x11KeysymName(keysym C.KeySym) string {
	switch keysym {
	// KP_Enter types "\r", which the lookup trims away.
	case C.XK_Return, C.XK_KP_Enter:
		return evdevKeyNameReturn
	case C.XK_space:
		return "Space"
	// Shift+Tab arrives as ISO_Left_Tab.
	case C.XK_Tab, C.XK_ISO_Left_Tab:
		return evdevKeyNameTab
	case C.XK_Escape:
		return evdevKeyNameEscape
	case C.XK_BackSpace:
		return "Backspace"
	case C.XK_Left, C.XK_KP_Left:
		return evdevKeyNameLeft
	case C.XK_Right, C.XK_KP_Right:
		return "Right"
	case C.XK_Up, C.XK_KP_Up:
		return "Up"
	case C.XK_Down, C.XK_KP_Down:
		return "Down"
	// Navigation keys have no character. Names match the evdev backend.
	case C.XK_Home, C.XK_KP_Home:
		return evdevKeyNameHome
	case C.XK_End, C.XK_KP_End:
		return evdevKeyNameEnd
	// Prior and Next are the page keys.
	case C.XK_Prior, C.XK_KP_Prior:
		return evdevKeyNamePageUp
	case C.XK_Next, C.XK_KP_Next:
		return evdevKeyNamePageDown
	case C.XK_Insert, C.XK_KP_Insert:
		return evdevKeyNameInsert
	// The main Delete key types "\x7f", which names no chord.
	case C.XK_Delete, C.XK_KP_Delete:
		return evdevKeyNameDelete
	case C.XK_KP_Begin:
		return x11KeypadBeginName
	default:
		return x11FunctionKeysymName(keysym)
	}
}

// x11FunctionKeysymName maps F1 to F24 keysyms to Neru names.
func x11FunctionKeysymName(keysym C.KeySym) string {
	switch keysym {
	case C.XK_F1:
		return evdevKeyNameF1
	case C.XK_F2:
		return evdevKeyNameF2
	case C.XK_F3:
		return evdevKeyNameF3
	case C.XK_F4:
		return evdevKeyNameF4
	case C.XK_F5:
		return evdevKeyNameF5
	case C.XK_F6:
		return evdevKeyNameF6
	case C.XK_F7:
		return evdevKeyNameF7
	case C.XK_F8:
		return evdevKeyNameF8
	case C.XK_F9:
		return evdevKeyNameF9
	case C.XK_F10:
		return evdevKeyNameF10
	case C.XK_F11:
		return evdevKeyNameF11
	case C.XK_F12:
		return evdevKeyNameF12
	case C.XK_F13:
		return evdevKeyNameF13
	case C.XK_F14:
		return evdevKeyNameF14
	case C.XK_F15:
		return evdevKeyNameF15
	case C.XK_F16:
		return evdevKeyNameF16
	case C.XK_F17:
		return evdevKeyNameF17
	case C.XK_F18:
		return evdevKeyNameF18
	case C.XK_F19:
		return evdevKeyNameF19
	case C.XK_F20:
		return evdevKeyNameF20
	case C.XK_F21:
		return evdevKeyNameF21
	case C.XK_F22:
		return evdevKeyNameF22
	case C.XK_F23:
		return evdevKeyNameF23
	case C.XK_F24:
		return evdevKeyNameF24
	default:
		return ""
	}
}

func x11ModifierName(keysym C.KeySym) string {
	switch keysym {
	case C.XK_Shift_L, C.XK_Shift_R:
		return evdevModifierShift
	case C.XK_Control_L, C.XK_Control_R:
		return evdevModifierCtrl
	case C.XK_Alt_L, C.XK_Alt_R:
		return evdevModifierAlt
	case C.XK_Super_L, C.XK_Super_R, C.XK_Meta_L, C.XK_Meta_R:
		return evdevModifierCmd
	default:
		return ""
	}
}

// postLinuxModifierEvent injects a modifier through the Wayland virtual
// keyboard or XTest. Uses the same detector as PostModifierEvent.
func postLinuxModifierEvent(modifier string, isDown bool) bool {
	if platform.DetectLinuxBackend().IsWayland() {
		return linux.WaylandModifierEvent(modifier, isDown) == nil
	}

	if os.Getenv("DISPLAY") == "" {
		return false
	}

	cModifier := C.CString(modifier)
	defer C.free(unsafe.Pointer(cModifier))

	cDown := C.int(0)
	if isDown {
		cDown = C.int(1)
	}

	return C.neru_eventtap_post_modifier(cModifier, cDown) != 0
}

// layoutIndex returns the position of name among names, ignoring case, or -1.
func layoutIndex(names []string, name string) int {
	return slices.IndexFunc(names, func(candidate string) bool {
		return strings.EqualFold(candidate, name)
	})
}
