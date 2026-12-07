// Shared types for the Wayland evdev path: the event, held key state and
// device checks.

//go:build linux && cgo

package linux

import (
	"errors"
	"strings"
	"time"
)

const (
	waylandEvdevEventBufferSize     = 256
	waylandEvdevHotplugBufSize      = 4096
	waylandEvdevHotplugSettleDelay  = 100 * time.Millisecond
	waylandEvdevHotplugPollInterval = 500 * time.Millisecond

	// waylandEvdevKeymapPollInterval is how often the proxy checks for a new
	// compositor keymap. Every mode start also checks.
	waylandEvdevKeymapPollInterval = 2 * time.Second

	// waylandEvdevIdlePollInterval is how often waitIdle checks a keyboard with
	// a key down before grabbing it. Paid once per device.
	waylandEvdevIdlePollInterval = 10 * time.Millisecond

	// waylandEvdevProxyProbeInterval is how often probeOwnDevices checks for
	// another process grabbing a proxy device. It bounds how long the keyboard
	// is dead when a remapper closes the loop.
	waylandEvdevProxyProbeInterval = 500 * time.Millisecond

	// waylandEvdevYieldGrace is how long a keyboard yielded to a starting
	// remapper waits before the proxy takes it back if unclaimed. Kanata grabs
	// 2s after creating its output device, plus its idle wait.
	waylandEvdevYieldGrace = 3 * time.Second
)

var (
	errWaylandEvdevUnavailable  = errors.New("wayland evdev capture unavailable")
	errWaylandEvdevProxyStopped = errors.New("wayland evdev proxy stopped")
	errWaylandEvdevShortWrite   = errors.New("short write to the proxy device")
	errWaylandEvdevProxyGrabbed = errors.New("another process holds a proxy device")
	errWaylandEvdevPassive      = errors.New(
		"wayland evdev proxy is passive: /dev/uinput is not writable, so keys cannot be captured",
	)
	errWaylandEvdevYielded = errors.New(
		"wayland evdev proxy has yielded the keyboards to a remapper that just started, " +
			"and takes back in a moment any it does not claim",
	)
	errWaylandEvdevGrabPending = errors.New(
		"wayland evdev proxy holds no keyboard yet: every keyboard has a key down, " +
			"and each is held once its key is released",
	)
)

const waylandEvdevDeviceNameSize = 256

// neruInjectionDevicePrefix names Neru's uinput devices ("neru-keyboard",
// "neru-scroll"). Never grab these. Grabbing the proxy loops every key back
// into the reader, and grabbing the feed keyboard swallows fed keys.
const neruInjectionDevicePrefix = "neru-"

func isNeruInjectionDevice(name string) bool {
	return strings.HasPrefix(strings.ToLower(name), neruInjectionDevicePrefix)
}

const (
	evdevEventSyn uint16 = 0x00
	evdevEventRel uint16 = 0x02
	evdevEventMsc uint16 = 0x04
	evdevEventLed uint16 = 0x11

	evdevSynReport uint16 = 0
)

type waylandEvdevEvent struct {
	eventType uint16
	code      uint16
	value     int32
}

// waylandEvdevKeyState tracks which keys and modifiers are down. Feed it every
// key event.
type waylandEvdevKeyState struct {
	modifiers evdevModifierState
	pressed   map[uint16]bool
}

func newWaylandEvdevKeyState() waylandEvdevKeyState {
	return waylandEvdevKeyState{pressed: make(map[uint16]bool)}
}

// modifierTransition is the result of tracking a modifier key event.
type modifierTransition int

const (
	// modifierHeld is a press, or a kernel repeat of one, counted once.
	modifierHeld modifierTransition = iota
	// modifierDropped is the release of a press this state saw.
	modifierDropped
	// modifierReleaseUnmatched is a release with no tracked press, so nothing
	// changes. Common for keys held before the daemon or mode started, such
	// as the activation chord.
	modifierReleaseUnmatched
)

// trackModifier records a modifier key event and reports what it meant. The
// count is per modifier name, so with both Shifts held, releasing one leaves
// Shift down. Kernel repeats are not counted again.
func (state *waylandEvdevKeyState) trackModifier(
	code uint16,
	modifier string,
	isDown bool,
) modifierTransition {
	switch {
	case isDown:
		alreadyTracked := state.pressed[code]
		state.trackKey(code, true)

		if !alreadyTracked {
			state.modifiers.update(modifier, true)
		}

		return modifierHeld
	case state.pressed[code]:
		state.trackKey(code, false)
		state.modifiers.update(modifier, false)

		return modifierDropped
	default:
		return modifierReleaseUnmatched
	}
}

func (state *waylandEvdevKeyState) trackKey(code uint16, isDown bool) {
	if state == nil {
		return
	}

	if state.pressed == nil {
		state.pressed = make(map[uint16]bool)
	}

	if isDown {
		state.pressed[code] = true

		return
	}

	delete(state.pressed, code)
}
