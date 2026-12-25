//go:build linux && cgo

package linux

/*
#cgo linux pkg-config: x11
#include <stdlib.h>
#include "../../platform/linux/x11_hotkeys.h"
*/
import "C"

import (
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	eventtaplinux "github.com/y3owk1n/neru/v2/internal/adapter/eventtap/linux"
	_ "github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

const x11HotkeyPollInterval = 10 * time.Millisecond

// x11CoreModifierMask keeps the eight core modifier bits (Shift, Lock,
// Control, Mod1 to Mod5).
const x11CoreModifierMask = 0xFF

type x11HotkeyBinding struct {
	keycode   C.int
	modifiers C.uint
}

type x11HotkeyState struct {
	// displayMu serializes Xlib calls on display, since nothing calls
	// XInitThreads. Never held across a blocking read, since the loop only
	// calls XNextEvent when an event is pending.
	displayMu sync.Mutex

	display  *C.Display
	root     C.Window
	bindings map[ports.HotkeyID]x11HotkeyBinding
	ids      map[string]ports.HotkeyID
	// Only the poll loop uses held. dispatch runs its callbacks in order off
	// that goroutine.
	held     x11HeldHotkeys
	dispatch *eventtaplinux.HotkeyDispatcher
	stopCh   chan struct{} // signals runX11HotkeyLoop to exit
	doneCh   chan struct{} // closed when runX11HotkeyLoop has exited
}

// x11IgnoredModifierMasks are the lock modifier states each grab is repeated
// under, since grabs match state exactly. Lock is CapsLock, Mod2 usually
// NumLock. Shared by grab and ungrab so they can't drift.
func x11IgnoredModifierMasks() [4]C.uint {
	return [4]C.uint{0, C.Mod2Mask, C.LockMask, C.Mod2Mask | C.LockMask}
}

// grab resolves keyString against the keymap and installs its grabs, all
// under displayMu.
func (s *x11HotkeyState) grab(keyString string) (x11HotkeyBinding, error) {
	s.displayMu.Lock()
	defer s.displayMu.Unlock()

	keycode, modifiers, err := parseX11Hotkey(s.display, keyString)
	if err != nil {
		return x11HotkeyBinding{}, err
	}

	for _, mask := range x11IgnoredModifierMasks() {
		C.XGrabKey(
			s.display,
			C.int(keycode),
			modifiers|mask,
			s.root,
			C.True,
			C.GrabModeAsync,
			C.GrabModeAsync,
		)
	}

	C.XSelectInput(s.display, s.root, C.KeyPressMask|C.KeyReleaseMask)
	C.XFlush(s.display)

	return x11HotkeyBinding{keycode: C.int(keycode), modifiers: modifiers}, nil
}

// ungrab releases the grabs grab installed for one binding.
func (s *x11HotkeyState) ungrab(binding x11HotkeyBinding) {
	s.displayMu.Lock()
	defer s.displayMu.Unlock()

	for _, mask := range x11IgnoredModifierMasks() {
		C.XUngrabKey(
			s.display,
			binding.keycode,
			binding.modifiers|mask,
			s.root,
		)
	}

	C.XFlush(s.display)
}

// nextEvent reads one queued event, or returns false if none is pending.
// Check and read share one lock hold, or XNextEvent could block with
// displayMu held.
func (s *x11HotkeyState) nextEvent() (C.XEvent, bool) {
	s.displayMu.Lock()
	defer s.displayMu.Unlock()

	var event C.XEvent

	if C.neru_hotkeys_pending(s.display) == 0 {
		return event, false
	}

	C.XNextEvent(s.display, &event)

	return event, true
}

// closeDisplay closes the connection. Caller must stop the poll loop first.
func (s *x11HotkeyState) closeDisplay() {
	s.displayMu.Lock()
	defer s.displayMu.Unlock()

	C.XCloseDisplay(s.display)
}

var x11States sync.Map

func (m *Manager) registerX11Hotkey(hotkeyID ports.HotkeyID, keyString string) error {
	state, err := m.ensureX11State()
	if err != nil {
		return err
	}

	binding, grabErr := state.grab(keyString)
	if grabErr != nil {
		return grabErr
	}

	state.bindings[hotkeyID] = binding
	state.ids[x11BindingKey(C.uint(binding.keycode), binding.modifiers)] = hotkeyID

	return nil
}

func (m *Manager) unregisterX11Hotkey(hotkeyID ports.HotkeyID) {
	stateAny, ok := x11States.Load(m)
	if !ok {
		return
	}
	state, ok := stateAny.(*x11HotkeyState)
	if !ok {
		return
	}

	binding, exists := state.bindings[hotkeyID]
	if !exists {
		return
	}

	state.ungrab(binding)

	delete(state.ids, x11BindingKey(C.uint(binding.keycode), binding.modifiers))
	delete(state.bindings, hotkeyID)
}

// unregisterAllX11Hotkeys releases every grab and detaches the connection.
// Caller must hold m.mu, then call the returned func without it to stop the
// poll loop, which takes m.mu for each key event.
func (m *Manager) unregisterAllX11Hotkeys() func() {
	stateAny, ok := x11States.Load(m)
	if !ok {
		return func() {}
	}
	state, ok := stateAny.(*x11HotkeyState)
	if !ok {
		return func() {}
	}

	for id := range state.bindings {
		m.unregisterX11Hotkey(id)
	}

	x11States.Delete(m)

	return func() {
		// Stop the loop before closing the display to avoid a use after free.
		close(state.stopCh)
		<-state.doneCh

		state.dispatch.Stop()
		state.closeDisplay()
	}
}

func (m *Manager) ensureX11State() (*x11HotkeyState, error) {
	if stateAny, ok := x11States.Load(m); ok {
		state, ok := stateAny.(*x11HotkeyState)
		if !ok {
			return nil, derrors.New(derrors.CodeHotkeyRegisterFailed, "invalid X11 state type")
		}

		return state, nil
	}

	// No displayMu needed yet, since the state isn't shared.
	display := C.XOpenDisplay(nil)
	if display == nil {
		return nil, derrors.New(
			derrors.CodeHotkeyRegisterFailed,
			"failed to open X11 display for global hotkeys",
		)
	}

	// Detectable autorepeat turns a hold into repeated KeyPress plus one
	// KeyRelease. It's per connection, so platform/linux/x11_eventtap.c sets
	// it too.
	if C.neru_hotkeys_set_detectable_autorepeat(display) == 0 {
		m.logger.Warn(
			"X server does not support detectable autorepeat; a held global hotkey " +
				"repeats at the server's autorepeat rate instead of held_repeat's",
		)
	}

	state := &x11HotkeyState{
		display:  display,
		root:     C.neru_hotkeys_root_window(display),
		bindings: make(map[ports.HotkeyID]x11HotkeyBinding),
		ids:      make(map[string]ports.HotkeyID),
		held:     make(x11HeldHotkeys),
		dispatch: eventtaplinux.NewHotkeyDispatcher(),
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}
	x11States.Store(m, state)
	go m.runX11HotkeyLoop(state)

	return state, nil
}

func (m *Manager) runX11HotkeyLoop(state *x11HotkeyState) {
	defer close(state.doneCh)

	for {
		select {
		case <-state.stopCh:
			return
		default:
		}

		// Poll so stopCh is checked each iteration and registration never
		// waits on a keystroke.
		event, hasEvent := state.nextEvent()
		if !hasEvent {
			time.Sleep(x11HotkeyPollInterval)

			continue
		}

		keycode := C.neru_xkey_keycode(&event)

		switch C.neru_xevent_type(&event) {
		case C.KeyPress:
			// Bindings use core modifiers only. Bits 13 and 14 hold the XKB
			// layout.
			modifiers := C.neru_xkey_state(
				&event,
			) & x11CoreModifierMask &^ (C.Mod2Mask | C.LockMask)

			// state.ids and the callbacks are read under m.mu.
			m.mu.RLock()
			hotkeyID, bound := state.ids[x11BindingKey(keycode, modifiers)]

			var callbacks hotkeyCallbacks
			if bound {
				callbacks = m.callbacks[hotkeyID]
			}

			m.mu.RUnlock()

			if !bound || !state.held.press(uint32(keycode), hotkeyID) {
				continue
			}

			if callbacks.press != nil {
				state.dispatch.Dispatch(callbacks.press)
			}
		case C.KeyRelease:
			hotkeyID, wasDown := state.held.release(uint32(keycode))
			if !wasDown {
				continue
			}

			m.mu.RLock()
			release := m.callbacks[hotkeyID].release
			m.mu.RUnlock()

			if release != nil {
				state.dispatch.Dispatch(release)
			}
		}
	}
}

func parseX11Hotkey(display *C.Display, keyString string) (C.uint, C.uint, error) {
	parts := strings.Split(keyString, "+")
	if len(parts) == 0 {
		return 0, 0, derrors.Newf(derrors.CodeInvalidInput, "invalid hotkey: %q", keyString)
	}

	var modifiers C.uint
	keyPart := strings.TrimSpace(parts[len(parts)-1])
	for _, part := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(part)) {
		case "cmd", "command", "super", "meta":
			modifiers |= C.Mod4Mask
		case "ctrl", "control", "primary":
			modifiers |= C.ControlMask
		case "shift":
			modifiers |= C.ShiftMask
		case "alt", "option":
			modifiers |= C.Mod1Mask
		case "":
		default:
			return 0, 0, derrors.Newf(
				derrors.CodeInvalidInput,
				"unsupported X11 hotkey modifier %q in %q",
				part,
				keyString,
			)
		}
	}

	keysym := x11KeysymFor(keyPart)
	if keysym == 0 {
		return 0, 0, derrors.Newf(
			derrors.CodeInvalidInput,
			"unsupported X11 hotkey key %q in %q",
			keyPart,
			keyString,
		)
	}

	keycode := C.XKeysymToKeycode(display, keysym)

	// A forced layout applies to grabs too, so hotkeys match mode keys.
	if layout := eventtaplinux.RequestedKeyboardLayout(); layout != "" {
		cLayout := C.CString(layout)
		defer C.free(unsafe.Pointer(cLayout))

		if forced := C.neru_hotkeys_keycode_in_layout(display, keysym, cLayout); forced != 0 {
			keycode = forced
		}
	}

	if keycode == 0 {
		return 0, 0, derrors.Newf(
			derrors.CodeInvalidInput,
			"failed to resolve X11 keycode for %q",
			keyString,
		)
	}

	return C.uint(keycode), modifiers, nil
}

// x11KeysymFor resolves a hotkey's base key to a keysym. Named keys are
// mapped here because XStringToKeysym uses X11 spellings.
//
// "Delete" maps to backspace on purpose. In [hotkeys] it means backspace on
// every platform (kVK_Delete, VK_BACK). Forward delete has no hotkey name yet.
//
// A printable character is its own keysym (Latin-1). F1 to F24 fall through
// to XStringToKeysym, whose names match Neru's.
func x11KeysymFor(key string) C.KeySym {
	key = strings.TrimSpace(key)
	if len(key) == 1 {
		if char := strings.ToLower(key)[0]; char > ' ' && char <= '~' {
			return C.KeySym(char)
		}

		return 0
	}

	name := x11CanonicalKeyName(key)

	switch name {
	case keyvocab.KeySpace:
		return C.XK_space
	case keyvocab.KeyReturn, keyvocab.KeyEnter:
		return C.XK_Return
	case keyvocab.KeyTab:
		return C.XK_Tab
	case keyvocab.KeyEscape:
		return C.XK_Escape
	case keyvocab.KeyBackspace, keyvocab.KeyDelete:
		return C.XK_BackSpace
	case keyvocab.KeyInsert:
		return C.XK_Insert
	case keyvocab.KeyUp:
		return C.XK_Up
	case keyvocab.KeyDown:
		return C.XK_Down
	case keyvocab.KeyLeft:
		return C.XK_Left
	case keyvocab.KeyRight:
		return C.XK_Right
	case keyvocab.KeyHome:
		return C.XK_Home
	case keyvocab.KeyEnd:
		return C.XK_End
	case keyvocab.KeyPageUp:
		return C.XK_Page_Up
	case keyvocab.KeyPageDown:
		return C.XK_Page_Down
	default:
		cKey := C.CString(name)
		defer C.free(unsafe.Pointer(cKey))

		return C.XStringToKeysym(cKey)
	}
}

// x11CanonicalKeyName spells a key name the vocabulary way ("pageup" becomes
// "PageUp"). Unknown names pass through for XStringToKeysym.
//
// It's keyvocab.NormalizeKey without the alias fold, like
// keyvocab.CanonicalHotkeyForPlatform, since a grab is for a physical key.
// Only "esc" resolves through its alias.
func x11CanonicalKeyName(key string) string {
	if display, isNamed := keyvocab.NamedKeyDisplay(key); isNamed {
		return display
	}

	if means, isAlias := keyvocab.ResolveAlias(key); isAlias {
		return means
	}

	return key
}

func x11BindingKey(keycode C.uint, modifiers C.uint) string {
	return strings.Join([]string{strconv.Itoa(int(keycode)), strconv.Itoa(int(modifiers))}, ":")
}
