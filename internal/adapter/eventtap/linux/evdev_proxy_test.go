//go:build linux && cgo

package linux

// These tests drive the proxy with no devices, uinput keyboard or run goroutine.
// They test the routing, and that a release goes where its press went.

import (
	"encoding/binary"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
)

// testChord is the binding these tests press, spelled as a user would.
const testChord = "Super+;"

func keyEvent(code uint16, value int32) waylandEvdevEvent {
	return waylandEvdevEvent{eventType: evdevEventKey, code: code, value: value}
}

// newTestProxy is a passive proxy with no devices. Its emit is a no-op, so the
// forward rule's bits record what would have gone to the compositor.
func newTestProxy() *evdevProxy {
	proxy := &evdevProxy{
		logger:   zap.NewNop(),
		capture:  &waylandEvdevCapture{logger: zap.NewNop(), yielded: make(map[string]int)},
		uinputFd: -1,
		global:   newWaylandEvdevKeyState(),
		control:  make(chan proxyCommand),
		done:     make(chan struct{}),
	}

	empty := map[string]hotkeyBinding{}
	proxy.bindings.Store(&empty)
	proxy.heldHotkeys = make(map[uint16]func())
	proxy.lifted = make(map[uint16]bool)
	proxy.dispatch = NewHotkeyDispatcher()

	return proxy
}

func bindTestChord(proxy *evdevProxy) chan struct{} {
	fired := make(chan struct{}, 4)

	proxy.setBindings(map[string]hotkeyBinding{
		canonicalChordSignature(testChord): {press: func() { fired <- struct{}{} }},
	})

	return fired
}

// waitFired reports whether the binding ran within a generous window. The
// callback runs on a goroutine, so a miss has to be waited out.
func waitFired(t *testing.T, fired chan struct{}) bool {
	t.Helper()

	select {
	case <-fired:
		return true
	case <-time.After(2 * time.Second):
		return false
	}
}

// collectKeys is a tap whose dispatched keys are sent to the returned channel.
func collectKeys(t *testing.T) (*EventTap, chan string) {
	t.Helper()

	keys := make(chan string, 16)
	tap := NewEventTap(func(key string) { keys <- key }, nil)
	t.Cleanup(tap.Destroy)

	return tap, keys
}

func nextKey(t *testing.T, keys chan string) string {
	t.Helper()

	select {
	case key := <-keys:
		return key
	case <-time.After(2 * time.Second):
		t.Fatal("no key was dispatched")

		return ""
	}
}

func noKey(t *testing.T, keys chan string) {
	t.Helper()

	select {
	case key := <-keys:
		t.Fatalf("dispatched %q, want nothing", key)
	case <-time.After(50 * time.Millisecond):
	}
}

// beginSession puts a session in force the way the run goroutine would.
func beginSession(proxy *evdevProxy, tap *EventTap) *evdevSession {
	session := newEvdevSession(tap)
	proxy.session = session
	session.begin(proxy)

	return session
}

func TestForwardRule_ReleaseFollowsPress(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		withholdPress bool
		seeded        bool
		wantPress     bool
		wantRepeat    bool
		wantRelease   bool
	}{
		{name: "idle: forwarded throughout", wantPress: true, wantRepeat: true, wantRelease: true},
		{name: "capturing: withheld throughout", withholdPress: true},
		{
			name:   "re-emitted by the proxy: the compositor saw the press, so it gets the release",
			seeded: true, withholdPress: true, wantRepeat: true, wantRelease: true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var rule forwardRule

			if testCase.seeded {
				rule.seed(evdevKeyA)
			} else if got := rule.press(evdevKeyA, testCase.withholdPress); got != testCase.wantPress {
				t.Errorf("press forwarded = %v, want %v", got, testCase.wantPress)
			}

			if got := rule.repeat(evdevKeyA); got != testCase.wantRepeat {
				t.Errorf("repeat forwarded = %v, want %v", got, testCase.wantRepeat)
			}

			if got := rule.release(evdevKeyA); got != testCase.wantRelease {
				t.Errorf("release forwarded = %v, want %v", got, testCase.wantRelease)
			}

			if rule.isDown(evdevKeyA) {
				t.Error("the key is still down after its release")
			}
		})
	}
}

func TestForwardRule_TwoKeyboards(t *testing.T) {
	t.Parallel()

	var rule forwardRule

	rule.press(evdevKeyA, false)
	rule.press(evdevKeyA, true) // the second keyboard, during a mode

	if rule.release(evdevKeyA) {
		t.Error("the first release was forwarded while the other keyboard still holds the key")
	}

	if !rule.isDown(evdevKeyA) {
		t.Error("the key is up after one of two holds ended")
	}

	if !rule.release(evdevKeyA) {
		t.Error("the last release was withheld")
	}
}

func TestForwardRule_OutOfRange(t *testing.T) {
	t.Parallel()

	var rule forwardRule

	rule.press(evdevKeyCodeCount, false)

	if rule.isDown(evdevKeyCodeCount) {
		t.Fatal("a code past KEY_MAX was recorded")
	}
}

func TestEvdevProxy_HeldChord(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	pressed := make(chan struct{}, 4)
	released := make(chan struct{}, 4)

	proxy.setBindings(map[string]hotkeyBinding{
		canonicalChordSignature(testChord): {
			press:   func() { pressed <- struct{}{} },
			release: func() { released <- struct{}{} },
		},
	})

	proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValuePress))
	proxy.handle(keyEvent(evdevKeySemicolon, evdevValuePress))

	if !waitFired(t, pressed) {
		t.Fatal("the chord did not match")
	}

	proxy.handle(keyEvent(evdevKeySemicolon, evdevValueRepeat))
	proxy.handle(keyEvent(evdevKeySemicolon, evdevValueRepeat))

	select {
	case <-pressed:
		t.Fatal(
			"a repeat fired the press again; the binder would restart its repeat from the delay",
		)
	case <-released:
		t.Fatal("the release fired while the key was still down")
	case <-time.After(50 * time.Millisecond):
	}

	// The modifier comes up first, so the key's release belongs to the key.
	proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValueRelease))
	proxy.handle(keyEvent(evdevKeySemicolon, evdevValueRelease))

	if !waitFired(t, released) {
		t.Fatal("the key came up and no release fired; the binder would repeat forever")
	}
}

func TestEvdevProxy_WithholdsChord(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	fired := bindTestChord(proxy)

	proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValuePress))
	proxy.handle(keyEvent(evdevKeySemicolon, evdevValuePress))

	if !waitFired(t, fired) {
		t.Fatal("the chord did not match")
	}

	if !proxy.rule.isDown(evdevKeyLeftMeta) {
		t.Error(
			"the chord's modifier was withheld; the compositor saw its press and is owed its release",
		)
	}

	if proxy.rule.isDown(evdevKeySemicolon) {
		t.Error("the chord's key was forwarded; the focused app received the activation chord")
	}

	if forwarded := proxy.rule.release(evdevKeySemicolon); forwarded {
		t.Error("the key's release was forwarded after its press was withheld")
	}

	if forwarded := proxy.rule.release(evdevKeyLeftMeta); !forwarded {
		t.Error("the modifier's release was withheld after its press was forwarded")
	}
}

// A bare modifier tap is a launcher shortcut on KDE and GNOME and a release bind
// on Hyprland.
func TestEvdevProxy_WithheldUnderModifier(t *testing.T) {
	t.Parallel()

	type emitted struct {
		code  uint16
		value int32
	}

	cancelTap := []emitted{{evdevKeyF15, evdevValuePress}, {evdevKeyF15, evdevValueRelease}}

	tests := []struct {
		name   string
		events []waylandEvdevEvent
		want   []emitted
	}{
		{
			name: "hotkey chord under Super",
			events: []waylandEvdevEvent{
				keyEvent(evdevKeyLeftMeta, evdevValuePress),
				keyEvent(evdevKeySemicolon, evdevValuePress),
			},
			want: cancelTap,
		},
		{
			name: "hotkey chord with F15 held taps F14",
			events: []waylandEvdevEvent{
				keyEvent(evdevKeyF15, evdevValuePress),
				keyEvent(evdevKeyLeftMeta, evdevValuePress),
				keyEvent(evdevKeySemicolon, evdevValuePress),
			},
			want: []emitted{{evdevKeyF14, evdevValuePress}, {evdevKeyF14, evdevValueRelease}},
		},
		{
			name: "hotkey chord with F15 and F14 held taps F16",
			events: []waylandEvdevEvent{
				keyEvent(evdevKeyF15, evdevValuePress),
				keyEvent(evdevKeyF14, evdevValuePress),
				keyEvent(evdevKeyLeftMeta, evdevValuePress),
				keyEvent(evdevKeySemicolon, evdevValuePress),
			},
			want: []emitted{{evdevKeyF16, evdevValuePress}, {evdevKeyF16, evdevValueRelease}},
		},
		{
			name: "hotkey chord with every tap key held taps nothing",
			events: []waylandEvdevEvent{
				keyEvent(evdevKeyF15, evdevValuePress),
				keyEvent(evdevKeyF14, evdevValuePress),
				keyEvent(evdevKeyF16, evdevValuePress),
				keyEvent(evdevKeyLeftMeta, evdevValuePress),
				keyEvent(evdevKeySemicolon, evdevValuePress),
			},
			want: nil,
		},
		{
			name: "unbound key under Super is forwarded",
			events: []waylandEvdevEvent{
				keyEvent(evdevKeyLeftMeta, evdevValuePress),
				keyEvent(evdevKeyJ, evdevValuePress),
			},
			want: nil,
		},
		{
			name: "Super alone",
			events: []waylandEvdevEvent{
				keyEvent(evdevKeyLeftMeta, evdevValuePress),
				keyEvent(evdevKeyLeftMeta, evdevValueRelease),
			},
			want: nil,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			proxy := newTestProxy()
			bindTestChord(proxy)

			var got []emitted

			proxy.emitted = func(code uint16, value int32) {
				got = append(got, emitted{code, value})
			}

			for _, event := range test.events {
				proxy.handle(event)
			}

			if !slices.Equal(got, test.want) {
				t.Fatalf("proxy emitted %v, want %v", got, test.want)
			}
		})
	}
}

func TestEvdevProxy_SessionUnderModifier(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	tap, _ := collectKeys(t)
	beginSession(proxy, tap)

	taps := 0

	proxy.emitted = func(code uint16, _ int32) {
		if code == evdevKeyF15 {
			taps++
		}
	}

	proxy.handle(keyEvent(evdevKeyJ, evdevValuePress))
	proxy.handle(keyEvent(evdevKeyJ, evdevValueRelease))

	if taps != 0 {
		t.Fatalf("a key withheld under no modifier emitted %d cancel events", taps)
	}

	proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValuePress))
	proxy.handle(keyEvent(evdevKeyJ, evdevValuePress))

	if taps != 2 {
		t.Fatalf(
			"a key withheld under Super emitted %d cancel events, want a press and a release",
			taps,
		)
	}
}

func TestEvdevProxy_RepeatedChord(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	fired := bindTestChord(proxy)

	for attempt := 1; attempt <= 3; attempt++ {
		proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValuePress))
		proxy.handle(keyEvent(evdevKeySemicolon, evdevValuePress))
		proxy.handle(keyEvent(evdevKeySemicolon, evdevValueRelease))
		proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValueRelease))

		if !waitFired(t, fired) {
			t.Fatalf("the chord did not match on attempt %d", attempt)
		}

		if proxy.global.modifiers.cmd != 0 {
			t.Fatalf(
				"cmd count is %d after attempt %d, want 0",
				proxy.global.modifiers.cmd,
				attempt,
			)
		}
	}
}

func TestEvdevProxy_SessionOtherKeyboard(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	tap, keys := collectKeys(t)
	tap.SetStickyModifierToggle(true)

	proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValuePress))
	proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValuePress))
	session := beginSession(proxy, tap)

	proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValueRelease))

	if !session.forwardedModifiers[evdevKeyLeftMeta] {
		t.Fatal("the chord's modifier was dropped while another keyboard still holds it")
	}

	if tap.stickyDetectionArmed() {
		t.Fatal("sticky detection armed while another keyboard still holds the chord's modifier")
	}

	proxy.handle(keyEvent(evdevKeyA, evdevValuePress))

	if got := nextKey(t, keys); got != "Cmd+a" {
		t.Fatalf("dispatched %q with the modifier still held elsewhere, want %q", got, "Cmd+a")
	}

	proxy.handle(keyEvent(evdevKeyA, evdevValueRelease))
	nextKey(t, keys) // the key-up event

	proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValueRelease))
	noKey(t, keys)

	if len(session.forwardedModifiers) != 0 {
		t.Error("the chord's modifier is still counted after its last release")
	}

	if !tap.stickyDetectionArmed() {
		t.Error("sticky detection did not arm once the last keyboard let go")
	}
}

func TestEvdevProxy_SessionUnderChord(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	tap, keys := collectKeys(t)
	tap.SetStickyModifierToggle(true)

	// The chord matched and the mode opens while Super is still down.
	proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValuePress))
	session := beginSession(proxy, tap)

	if tap.stickyDetectionArmed() {
		t.Fatal("sticky detection armed while the activation chord's modifier is still down")
	}

	proxy.handle(keyEvent(evdevKeyA, evdevValuePress))

	if got := nextKey(t, keys); got != "Cmd+a" {
		t.Fatalf("dispatched %q under the held activation modifier, want %q", got, "Cmd+a")
	}

	if proxy.rule.isDown(evdevKeyA) {
		t.Error("a press during the session was forwarded to the compositor")
	}

	proxy.handle(keyEvent(evdevKeyA, evdevValueRelease))
	nextKey(t, keys) // the key-up event

	proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValueRelease))
	noKey(t, keys)

	proxy.handle(keyEvent(evdevKeyA, evdevValuePress))

	if got := nextKey(t, keys); got != "a" {
		t.Fatalf("dispatched %q once the activation chord came up, want %q", got, "a")
	}

	if len(session.forwardedModifiers) != 0 {
		t.Error("the chord's modifier is still counted after its release")
	}

	if !tap.stickyDetectionArmed() {
		t.Error("sticky detection did not arm once the activation chord came up")
	}

	// From here a modifier tap is a sticky toggle.
	proxy.handle(keyEvent(evdevKeyLeftShift, evdevValuePress))
	proxy.handle(keyEvent(evdevKeyLeftShift, evdevValueRelease))

	if got := nextKey(t, keys); got != "__modifier_shift_down" {
		t.Fatalf("dispatched %q for a shift press, want a sticky toggle", got)
	}

	if got := nextKey(t, keys); got != "__modifier_shift_up" {
		t.Fatalf("dispatched %q for a shift release, want a sticky toggle", got)
	}
}

// Issue #1665 (Super toggling grid on Hyprland).
func TestEvdevProxy_SessionModifierTap(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	tap, keys := collectKeys(t)
	tap.SetStickyModifierToggle(true)
	beginSession(proxy, tap)

	proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValuePress))

	if !proxy.rule.isDown(evdevKeyLeftMeta) {
		t.Fatal("a modifier pressed during the session was withheld from the compositor")
	}

	if got := nextKey(t, keys); got != "__modifier_cmd_down" {
		t.Fatalf("dispatched %q for a forwarded Super press, want a sticky toggle", got)
	}

	proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValueRelease))

	if proxy.rule.isDown(evdevKeyLeftMeta) {
		t.Fatal("the modifier's release did not follow its press to the compositor")
	}

	if got := nextKey(t, keys); got != "__modifier_cmd_up" {
		t.Fatalf("dispatched %q for a forwarded Super release, want a sticky toggle", got)
	}
}

// A lone modifier tap in a mode is a sticky toggle when sticky modifiers are
// on, so the compositor must not read it as its own bare modifier shortcut.
func TestEvdevProxy_SessionLoneModifier(t *testing.T) {
	t.Parallel()

	type emitted struct {
		code  uint16
		value int32
	}

	cancelTap := []emitted{{evdevKeyF15, evdevValuePress}, {evdevKeyF15, evdevValueRelease}}

	tests := []struct {
		name   string
		sticky bool
		// heldBefore holds Super from before the mode, as an activation chord.
		heldBefore bool
		want       []emitted
	}{
		{"sticky on", true, false, cancelTap},
		{"sticky off", false, false, nil},
		{"held from before the mode", true, true, nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			proxy := newTestProxy()
			tap, _ := collectKeys(t)
			tap.SetStickyModifierToggle(test.sticky)

			if test.heldBefore {
				proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValuePress))
			}

			beginSession(proxy, tap)

			var got []emitted

			proxy.emitted = func(code uint16, value int32) {
				got = append(got, emitted{code, value})
			}

			if !test.heldBefore {
				proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValuePress))
			}

			proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValueRelease))

			if !slices.Equal(got, test.want) {
				t.Fatalf("proxy emitted %v, want %v", got, test.want)
			}
		})
	}
}

// Left and right keys of one modifier are one hold, so a short tap of one
// while the other is held long is not a sticky toggle of its own.
func TestEvdevProxy_SessionBothSides(t *testing.T) {
	t.Parallel()

	shiftDown := keyvocab.ModifierToggleEvent(evdevModifierShift, true)
	shiftUp := keyvocab.ModifierToggleEvent(evdevModifierShift, false)

	proxy := newTestProxy()
	tap, keys := collectKeys(t)
	tap.SetStickyModifierToggle(true)
	beginSession(proxy, tap)

	proxy.handle(keyEvent(evdevKeyLeftShift, evdevValuePress))
	proxy.handle(keyEvent(evdevKeyRightShift, evdevValuePress))
	proxy.handle(keyEvent(evdevKeyRightShift, evdevValueRelease))

	if got := nextKey(t, keys); got != shiftDown {
		t.Fatalf("dispatched %q for the first shift press, want a sticky toggle", got)
	}

	noKey(t, keys)

	proxy.handle(keyEvent(evdevKeyLeftShift, evdevValueRelease))

	if got := nextKey(t, keys); got != shiftUp {
		t.Fatalf("dispatched %q for the last shift release, want a sticky toggle", got)
	}
}

// TestEvdevProxy_SessionModeSwitch checks a mode switch, which disarms sticky
// detection, still counts the first modifier tap in the new mode.
func TestEvdevProxy_SessionModeSwitch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// held is the modifier down through the switch, 0 for none.
		held uint16
	}{
		{name: "nothing held"},
		{name: "switch chord held", held: evdevKeyLeftMeta},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			proxy := newTestProxy()
			tap, keys := collectKeys(t)
			tap.SetStickyModifierToggle(true)
			beginSession(proxy, tap)

			if test.held != 0 {
				proxy.handle(keyEvent(test.held, evdevValuePress))
				nextKey(t, keys) // the old mode's sticky toggle
			}

			tap.SetStickyModifierToggle(true)

			if test.held != 0 {
				// A tap under the switch chord is not a sticky toggle.
				proxy.handle(keyEvent(evdevKeyLeftShift, evdevValuePress))
				proxy.handle(keyEvent(evdevKeyLeftShift, evdevValueRelease))
				noKey(t, keys)

				proxy.handle(keyEvent(test.held, evdevValueRelease))
				noKey(t, keys)
			}

			proxy.handle(keyEvent(evdevKeyLeftShift, evdevValuePress))
			proxy.handle(keyEvent(evdevKeyLeftShift, evdevValueRelease))

			if got := nextKey(t, keys); got != "__modifier_shift_down" {
				t.Fatalf("dispatched %q for a shift press, want a sticky toggle", got)
			}

			if got := nextKey(t, keys); got != "__modifier_shift_up" {
				t.Fatalf("dispatched %q for a shift release, want a sticky toggle", got)
			}
		})
	}
}

func TestEvdevProxy_SessionStrayRelease(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	tap, keys := collectKeys(t)

	proxy.handle(keyEvent(evdevKeyA, evdevValuePress))
	beginSession(proxy, tap)

	// Held before the session, so forwarded, and the release follows.
	proxy.handle(keyEvent(evdevKeyA, evdevValueRepeat))
	proxy.handle(keyEvent(evdevKeyA, evdevValueRelease))
	noKey(t, keys)

	proxy.handle(keyEvent(evdevKeyB, evdevValuePress))

	if got := nextKey(t, keys); got != "b" {
		t.Fatalf("dispatched %q, want %q", got, "b")
	}

	proxy.handle(keyEvent(evdevKeyB, evdevValueRepeat))

	if got := nextKey(t, keys); got != "b" {
		t.Fatalf("dispatched %q for a repeat, want %q", got, "b")
	}

	proxy.handle(keyEvent(evdevKeyB, evdevValueRelease))

	if got := nextKey(t, keys); got != "__keyup_b" {
		t.Fatalf("dispatched %q for the release, want a key-up", got)
	}

	if proxy.rule.isDown(evdevKeyB) {
		t.Error("a withheld key is recorded as forwarded")
	}
}

func TestEvdevProxy_SessionStrayRepeat(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	tap, keys := collectKeys(t)

	beginSession(proxy, tap)

	proxy.handle(keyEvent(evdevKeyU, evdevValueRepeat))
	noKey(t, keys)
}

func TestEvdevProxy_Passthrough(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	tap, keys := collectKeys(t)
	tap.SetModifierPassthrough(true, nil)
	tap.SetPassthroughCallback(func() { keys <- "passthrough" })

	beginSession(proxy, tap)

	proxy.handle(keyEvent(evdevKeyLeftCtrl, evdevValuePress))

	if !proxy.rule.isDown(evdevKeyLeftCtrl) {
		t.Fatal("a modifier pressed during the session was withheld from the compositor")
	}

	proxy.handle(keyEvent(evdevKeyC, evdevValuePress))

	if got := nextKey(t, keys); got != "passthrough" {
		t.Fatalf("got %q, want the passthrough callback and no dispatch", got)
	}

	if !proxy.rule.isDown(evdevKeyLeftCtrl) || !proxy.rule.isDown(evdevKeyC) {
		t.Fatal("the passed-through chord is not recorded as forwarded")
	}

	// Repeats and releases follow the press out. None go to the mode.
	proxy.handle(keyEvent(evdevKeyC, evdevValueRepeat))
	proxy.handle(keyEvent(evdevKeyC, evdevValueRelease))
	proxy.handle(keyEvent(evdevKeyLeftCtrl, evdevValueRelease))
	noKey(t, keys)

	if proxy.rule.isDown(evdevKeyLeftCtrl) || proxy.rule.isDown(evdevKeyC) {
		t.Error("the passed-through chord is still down after its releases")
	}
}

// A remapper's output keyboard also sends mouse motion and buttons.
func TestEvdevProxy_PointerEvents(t *testing.T) {
	t.Parallel()

	const btnLeft uint16 = 0x110

	proxy := newTestProxy()
	fired := bindTestChord(proxy)
	tap, keys := collectKeys(t)
	beginSession(proxy, tap)

	proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValuePress))
	proxy.handle(keyEvent(btnLeft, evdevValuePress))
	proxy.handle(waylandEvdevEvent{eventType: evdevEventRel, code: 0, value: 3})
	proxy.handle(waylandEvdevEvent{eventType: evdevEventSyn})
	proxy.handle(keyEvent(btnLeft, evdevValueRelease))
	proxy.handle(waylandEvdevEvent{eventType: evdevEventSyn})

	if proxy.rule.isDown(btnLeft) {
		t.Error("a mouse button was counted as a forwarded key")
	}

	if proxy.global.pressed[btnLeft] {
		t.Error("a mouse button was tracked as a held key")
	}

	if waitFired(t, fired) {
		t.Error("a binding fired on pointer events")
	}

	noKey(t, keys)

	if proxy.pointerFrame {
		t.Error("the pointer frame was left open after its sync report")
	}
}

func TestEvdevProxy_FailOpen(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	proxy.forwarding.Store(true)
	proxy.capture.grab = true

	tap, keys := collectKeys(t)
	session := beginSession(proxy, tap)

	proxy.failOpen(errWaylandEvdevProxyStopped)

	if proxy.forwarding.Load() {
		t.Error("the proxy still reports forwarding after a failed write")
	}

	if proxy.capture.grab {
		t.Error("the capture would still grab a keyboard that arrives later")
	}

	select {
	case <-session.ended:
	default:
		t.Error(
			"the mode session was left attached to a proxy whose keyboards now reach the app too",
		)
	}

	proxy.handle(keyEvent(evdevKeyA, evdevValuePress))
	noKey(t, keys)

	err := proxy.startSession(newEvdevSession(nil))
	if err == nil {
		t.Error("a session was accepted with nothing to re-emit keys through")
	}
}

func TestEvdevProxy_FailOpenReleasesKeys(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()

	// No session is capturing, so the chord is forwarded.
	proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValuePress))
	proxy.handle(keyEvent(evdevKeyJ, evdevValuePress))

	if !proxy.rule.isDown(evdevKeyLeftMeta) || !proxy.rule.isDown(evdevKeyJ) {
		t.Fatal("the chord was not forwarded before the proxy failed open")
	}

	proxy.forwarding.Store(true)
	proxy.capture.grab = true
	proxy.failOpen(errWaylandEvdevProxyGrabbed)

	for _, code := range []uint16{evdevKeyLeftMeta, evdevKeyJ} {
		if proxy.rule.isDown(code) {
			t.Errorf("key %d is still down on the proxy keyboard after it failed open", code)
		}
	}

	// Later physical releases belong to the physical device.
	if proxy.rule.release(evdevKeyJ) || proxy.rule.release(evdevKeyLeftMeta) {
		t.Error("a release was forwarded for a key the fail-open already released")
	}
}

func TestEvdevProxy_StartSessionYielded(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	proxy.forwarding.Store(true)
	proxy.capture.grab = true
	proxy.capture.files = []*os.File{nil}
	proxy.capture.yielded["/dev/input/none"] = 1

	err := proxy.startSession(newEvdevSession(nil))
	if !errors.Is(err, errWaylandEvdevYielded) {
		t.Fatalf("startSession error = %v, want the keyboards reported as yielded", err)
	}

	if proxy.capture.sessionActive {
		t.Error("a refused session was recorded as capturing keys")
	}
}

// A new keyboard is yielded only while a remapper runs, and a yield refuses
// sessions.
func TestEvdevProxy_NewKeyboard(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		devices map[*os.File]trackedDevice
		yields  bool
	}{
		{
			name:    "a remapper runs",
			devices: map[*os.File]trackedDevice{{}: {virtual: true}},
			yields:  true,
		},
		{
			name:    "only physical keyboards",
			devices: map[*os.File]trackedDevice{{}: {}},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			proxy := newTestProxy()
			proxy.capture.grab = true
			proxy.capture.devices = testCase.devices
			// Closed, so nothing is grabbed after the wait.
			proxy.capture.stopCh = make(chan struct{})
			close(proxy.capture.stopCh)

			// Not in sysfs, so it reads as physical.
			if got := proxy.capture.yieldNewKeyboard("/dev/input/none"); got != testCase.yields {
				t.Errorf("yieldNewKeyboard = %v, want %v", got, testCase.yields)
			}

			refused := errors.Is(proxy.capture.beginSession(), errWaylandEvdevYielded)
			if refused != testCase.yields {
				t.Errorf("session refused = %v, want %v", refused, testCase.yields)
			}
		})
	}
}

// A keyboard yielded during a mode sends its keys to the compositor, so the mode
// has to leave the proxy. A key held at that moment is released for the mode.
func TestEvdevProxy_NewKeyboardInSession(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	proxy.forwarding.Store(true)
	proxy.capture.grab = true
	proxy.capture.files = []*os.File{nil}
	proxy.capture.devices = map[*os.File]trackedDevice{{}: {virtual: true}}
	proxy.capture.sessionLost = make(chan struct{}, 1)
	proxy.capture.events = make(chan waylandEvdevEvent)
	// Closed, so nothing is grabbed after the wait.
	proxy.capture.stopCh = make(chan struct{})
	close(proxy.capture.stopCh)

	go proxy.run()
	defer close(proxy.capture.events)

	tap, keys := collectKeys(t)
	session := newEvdevSession(tap)

	err := proxy.startSession(session)
	if err != nil {
		t.Fatalf("startSession: %v", err)
	}

	proxy.capture.events <- keyEvent(evdevKeyJ, evdevValuePress)

	nextKey(t, keys)

	proxy.capture.yieldNewKeyboard("/dev/input/none")

	select {
	case <-session.ended:
	case <-time.After(time.Second):
		t.Fatal("the session kept running after a keyboard was yielded")
	}

	if got, want := nextKey(t, keys), keyvocab.KeyUpEvent("j"); got != want {
		t.Errorf("dispatched %q for the held key, want %q", got, want)
	}
}

func TestEvdevProxy_ProbeOwnDevices(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		held func(proxy *evdevProxy) *proxyNode
	}{
		{
			name: "the keyboard proxy is held",
			held: func(proxy *evdevProxy) *proxyNode { return proxy.keyboardNode },
		},
		{
			name: "the pointer proxy is held",
			held: func(proxy *evdevProxy) *proxyNode { return proxy.pointerNode },
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			proxy := newTestProxy()
			proxy.forwarding.Store(true)
			proxy.capture.grab = true
			proxy.keyboardNode = &proxyNode{}
			proxy.pointerNode = &proxyNode{}

			taken := false
			probes := 0
			proxy.heldByAnother = func(node *proxyNode) bool {
				probes++

				return taken && node == testCase.held(proxy)
			}

			proxy.probeOwnDevices()

			if !proxy.forwarding.Load() {
				t.Fatal("a probe that found both nodes free failed open")
			}

			taken = true

			proxy.probeOwnDevices()

			if proxy.forwarding.Load() {
				t.Error("the proxy still forwards with another process holding its device")
			}

			if proxy.capture.grab {
				t.Error("the capture would still grab a keyboard that arrives later")
			}

			err := proxy.startSession(newEvdevSession(nil))
			if err == nil {
				t.Error("a session was accepted with the keyboards released")
			}

			before := probes

			proxy.probeOwnDevices()

			if probes != before {
				t.Error("a proxy that has let go keeps probing its devices")
			}
		})
	}
}

func TestGlobalHotkeyListener_Stop(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	listener := NewGlobalHotkeyListener(nil)
	listener.SetBinding(testChord, func() {}, nil)

	listener.mu.Lock()
	listener.proxy = proxy
	listener.running = true
	listener.publishLocked()
	listener.mu.Unlock()

	if len(*proxy.bindings.Load()) != 1 {
		t.Fatal("the running listener published no bindings")
	}

	listener.Stop()

	if len(*proxy.bindings.Load()) != 0 {
		t.Error("a stopped listener left its bindings on the proxy")
	}

	if listener.IsRunning() {
		t.Error("the listener still reports itself running after Stop")
	}
}

func TestEvdevProxy_LiftsModifiers(t *testing.T) {
	t.Parallel()

	type emitted struct {
		code  uint16
		value int32
	}

	tests := []struct {
		name          string
		releaseDuring []uint16
		wantRestore   []emitted
		wantForwarded map[uint16]bool
	}{
		{
			name: "both modifiers still held are pressed again",
			wantRestore: []emitted{
				{evdevKeyLeftAlt, evdevValuePress},
				{evdevKeyLeftMeta, evdevValuePress},
				{evdevKeyF15, evdevValuePress},
				{evdevKeyF15, evdevValueRelease},
			},
			wantForwarded: map[uint16]bool{evdevKeyLeftAlt: true, evdevKeyLeftMeta: true},
		},
		{
			name:          "a modifier let go of during the action stays up",
			releaseDuring: []uint16{evdevKeyLeftMeta},
			wantRestore: []emitted{
				{evdevKeyLeftAlt, evdevValuePress},
				{evdevKeyF15, evdevValuePress},
				{evdevKeyF15, evdevValueRelease},
			},
			wantForwarded: map[uint16]bool{evdevKeyLeftAlt: true},
		},
		{
			name:          "nothing held any more, nothing pressed again",
			releaseDuring: []uint16{evdevKeyLeftAlt, evdevKeyLeftMeta},
			wantRestore:   nil,
			wantForwarded: map[uint16]bool{},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			proxy := newTestProxy()

			var got []emitted

			proxy.emitted = func(code uint16, value int32) {
				got = append(got, emitted{code, value})
			}

			proxy.handle(keyEvent(evdevKeyLeftAlt, evdevValuePress))
			proxy.handle(keyEvent(evdevKeyLeftMeta, evdevValuePress))

			if !proxy.liftHeldModifiers() {
				t.Fatal("nothing lifted with two modifiers held")
			}

			wantLift := []emitted{
				{evdevKeyLeftAlt, evdevValueRelease},
				{evdevKeyLeftMeta, evdevValueRelease},
			}
			if !slices.Equal(got, wantLift) {
				t.Fatalf("lift emitted %v, want %v", got, wantLift)
			}

			if proxy.liftHeldModifiers() {
				t.Fatal("a second lift released modifiers already lifted")
			}

			for _, code := range test.releaseDuring {
				proxy.handle(keyEvent(code, evdevValueRelease))
			}

			got = nil

			proxy.restoreLiftedModifiers()

			if !slices.Equal(got, test.wantRestore) {
				t.Fatalf("restore emitted %v, want %v", got, test.wantRestore)
			}

			for _, code := range []uint16{evdevKeyLeftAlt, evdevKeyLeftMeta} {
				if proxy.rule.isDown(code) != test.wantForwarded[code] {
					t.Errorf("key %d forwarded-down = %v after restore, want %v",
						code, proxy.rule.isDown(code), test.wantForwarded[code])
				}
			}

			if len(proxy.lifted) != 0 {
				t.Errorf("%d modifiers still counted as lifted after restore", len(proxy.lifted))
			}
		})
	}
}

func TestEvdevProxy_LiftsNothing(t *testing.T) {
	t.Parallel()

	proxy := newTestProxy()
	proxy.emitted = func(code uint16, _ int32) {
		t.Errorf("emitted key %d with nothing to lift", code)
	}

	proxy.handle(keyEvent(evdevKeyA, evdevValuePress))

	if proxy.liftHeldModifiers() {
		t.Fatal("lifted with no modifier held")
	}

	proxy.restoreLiftedModifiers()
}

func TestEvdevProxy_KeyboardGone(t *testing.T) {
	t.Parallel()

	device, unplug, pipeErr := os.Pipe()
	if pipeErr != nil {
		t.Fatalf("os.Pipe() error = %v", pipeErr)
	}

	proxy := newTestProxy()
	capture := proxy.capture
	capture.events = make(chan waylandEvdevEvent, 8)
	capture.stopCh = make(chan struct{})
	// Mark it as released on purpose so its reader doesn't rescan /dev/input on
	// exit.
	capture.devices = map[*os.File]trackedDevice{device: {released: true}}
	capture.files = []*os.File{device}

	capture.startReader(device)
	writeInputEvent(t, unplug, evdevEventKey, evdevKeyLeftMeta, evdevValuePress)
	_ = unplug.Close()

	capture.done.Wait()
	close(capture.events)

	for event := range capture.events {
		proxy.handle(event)
	}

	if proxy.rule.isDown(evdevKeyLeftMeta) {
		t.Fatal("Super is still down on the proxy keyboard after its keyboard went away")
	}

	tap, keys := collectKeys(t)
	beginSession(proxy, tap)

	proxy.handle(keyEvent(evdevKeyJ, evdevValuePress))

	if got := nextKey(t, keys); got != "j" {
		t.Errorf("a mode after the keyboard went away dispatched %q, want %q", got, "j")
	}
}

// writeInputEvent writes one struct input_event as the kernel lays it out on a
// 64-bit system: a zero timestamp, then type, code and value.
func writeInputEvent(t *testing.T, file *os.File, eventType, code uint16, value int32) {
	t.Helper()

	var event [24]byte

	binary.NativeEndian.PutUint16(event[16:], eventType)
	binary.NativeEndian.PutUint16(event[18:], code)
	binary.NativeEndian.PutUint32(event[20:], uint32(value))

	_, writeErr := file.Write(event[:])
	if writeErr != nil {
		t.Fatalf("writing an input event: %v", writeErr)
	}
}
