// A mode's session on the evdev proxy. Handles keys the proxy withheld for it,
// and opening and closing it from the tap.

//go:build linux && cgo

package linux

import (
	"maps"
	"slices"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay"
	overlaymanager "github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

// evdevSession consumes key events while a mode is open, on the run goroutine.
// It counts only modifier presses made after it began. Modifiers held at start
// belong to the activation chord. They still name chords but are never sticky
// toggles.
type evdevSession struct {
	tap   *EventTap
	proxy *evdevProxy

	state waylandEvdevKeyState

	// dispatchedDown marks keys whose press reached the mode, so it only gets
	// releases for presses it saw.
	dispatchedDown map[uint16]bool

	// forwardedModifiers is the chord's modifiers still down at start. Sticky
	// detection arms once they are all up.
	forwardedModifiers map[uint16]bool

	// ended closes when the proxy drops the session. The tap then uses the
	// overlay's keyboard focus.
	ended chan struct{}
}

func newEvdevSession(tap *EventTap) *evdevSession {
	return &evdevSession{
		tap:                tap,
		state:              newWaylandEvdevKeyState(),
		dispatchedDown:     make(map[uint16]bool),
		forwardedModifiers: make(map[uint16]bool),
		ended:              make(chan struct{}),
	}
}

// begin runs on the run goroutine as the session takes over, and reads the
// proxy's held keys for modifiers already forwarded.
func (s *evdevSession) begin(proxy *evdevProxy) {
	s.proxy = proxy

	for code := range proxy.global.pressed {
		if proxy.capture.modifierName(code) != "" && proxy.rule.isDown(code) {
			s.forwardedModifiers[code] = true
		}
	}

	s.armIfClear()
}

func (s *evdevSession) handlePress(code uint16, modifier string, forwarded bool) {
	if modifier != "" {
		// Forwarded like every modifier. Read unless it belongs to the chord, on
		// any keyboard.
		if s.forwardedModifiers[code] {
			return
		}

		// A mode switch can leave detection off with nothing held.
		s.armIfClear()

		wasHeld := s.state.modifiers.held(modifier)
		s.state.trackModifier(code, modifier, true)

		if !wasHeld {
			s.dispatchStickyToggle(modifier, true)
		}

		return
	}

	if forwarded {
		// A second keyboard repeating a key the compositor has down isn't the
		// mode's.
		return
	}

	chord := s.chordName(code)
	if chord == "" {
		return
	}

	// Modifier passthrough. An unbound Ctrl/Alt/Cmd chord goes out on the
	// proxy and stays the compositor's until released.
	if s.tap.shouldPassthroughChord(chord) {
		s.proxy.forwardWithheld(code)
		s.tap.firePassthroughCallback()

		return
	}

	s.dispatchedDown[code] = true
	s.tap.dispatchTypedKey(chord, s.proxy.capture.keyText(code))
}

func (s *evdevSession) handleRepeat(code uint16, modifier string, forwarded bool) {
	if forwarded || modifier != "" || !s.dispatchedDown[code] {
		return
	}

	chord := s.chordName(code)
	if chord == "" {
		return
	}

	s.tap.dispatchTypedKey(chord, s.proxy.capture.keyText(code))
}

func (s *evdevSession) handleRelease(code uint16, modifier string, forwarded bool) {
	if modifier != "" {
		if s.forwardedModifiers[code] {
			// The compositor sees the key up only when the last keyboard holding it
			// lets go.
			if forwarded {
				delete(s.forwardedModifiers, code)
				s.armIfClear()
			}

			return
		}

		if s.state.trackModifier(code, modifier, false) == modifierReleaseUnmatched {
			return
		}

		if !s.state.modifiers.held(modifier) {
			s.dispatchStickyToggle(modifier, false)
		}

		s.armIfClear()

		return
	}

	if !s.dispatchedDown[code] {
		return
	}

	delete(s.dispatchedDown, code)

	if key := s.proxy.capture.keyName(code); key != "" {
		if keyUp := keyvocab.KeyUpEvent(key); keyUp != "" {
			s.tap.dispatchKey(keyUp)
		}
	}
}

// releaseHeld releases every key the mode has down, so a held motion stops when
// the session is dropped.
func (s *evdevSession) releaseHeld() {
	for _, code := range slices.Sorted(maps.Keys(s.dispatchedDown)) {
		s.handleRelease(code, "", false)
	}
}

func (s *evdevSession) chordName(code uint16) string {
	key := s.proxy.capture.keyName(code)
	if key == "" {
		return ""
	}

	held := s.state.modifiers.linuxModifierState
	for forwarded := range s.forwardedModifiers {
		held.update(s.proxy.capture.modifierName(forwarded), true)
	}

	return keyvocab.NormalizeKey(held.prefix() + key)
}

func (s *evdevSession) dispatchStickyToggle(modifier string, isDown bool) {
	if s.ownsModifierTap() {
		s.tap.dispatchKey(keyvocab.ModifierToggleEvent(modifier, isDown))
	}
}

// ownsModifierTap reports whether a lone modifier tap is Neru's sticky toggle
// rather than the compositor's bare modifier shortcut.
func (s *evdevSession) ownsModifierTap() bool {
	return s.tap.stickyToggleEnabled() && s.tap.stickyDetectionArmed()
}

// armIfClear arms sticky detection once every held modifier was pressed in the
// mode, so chord releases aren't sticky toggles, as on macOS.
func (s *evdevSession) armIfClear() {
	if s.tap.stickyDetectionArmed() {
		return
	}

	if len(s.forwardedModifiers) == 0 && s.state.modifiers.allZero() {
		s.tap.stickyArmDetection()
	}
}

// runWaylandEvdev captures keys for the mode through the proxy until the tap is
// disabled. Returns false when the proxy can't serve a session, so the caller
// uses the overlay's keyboard focus.
func (et *EventTap) runWaylandEvdev() bool {
	proxy, err := acquireEvdevProxy(et.logger)
	if err != nil {
		if et.logger != nil {
			et.logger.Info(
				"Wayland evdev capture unavailable; falling back to overlay keyboard focus",
				zap.Error(err),
			)
		}

		return false
	}

	session := newEvdevSession(et)

	err = proxy.startSession(session)
	if err != nil {
		if et.logger != nil {
			et.logger.Warn(
				"Evdev proxy cannot capture keys; falling back to overlay keyboard focus",
				zap.Error(err),
			)
		}

		return false
	}

	// The overlay stays keyboard passive. On wlroots a layer surface keyboard
	// grab deactivates the focused toplevel, and a hints refresh would read the
	// wrong window. Runs once, on the first session.
	et.overlayPassiveOnce.Do(func() {
		if controller, ok := overlay.Get().(overlaymanager.KeyboardCaptureController); ok {
			controller.SetKeyboardCaptureEnabled(false)
		}
	})

	if et.logger != nil {
		et.logger.Debug(
			"Using Wayland evdev keyboard capture",
			zap.Int("devices", proxy.deviceCount()),
		)
	}

	select {
	case <-et.stopCh:
		proxy.stopSession()

		return true
	case <-session.ended:
		if et.logger != nil {
			et.logger.Warn(
				"Evdev proxy released a keyboard mid-mode; falling back to overlay keyboard focus",
			)
		}

		return false
	}
}
