//go:build linux

package linux

import (
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/eventtap/tap"
	"github.com/y3owk1n/neru/internal/adapter/platform"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/keyvocab"
)

type pendingSyntheticModifierEvent struct {
	modifier  string
	isDown    bool
	expiresAt time.Time
}

const syntheticModifierSuppressionWindow = 250 * time.Millisecond

const dispatchChBufferSize = 256

// linuxModifierState counts held keys per modifier group. A count goes
// negative when a grab starts with a modifier held, and allZero allows that.
type linuxModifierState struct {
	shift int
	ctrl  int
	alt   int
	cmd   int
}

func (s *linuxModifierState) update(modifier string, isDown bool) {
	delta := 1
	if !isDown {
		delta = -1
	}

	// A release whose press came before the grab doesn't go below zero.
	switch modifier {
	case evdevModifierShift:
		s.shift = max(0, s.shift+delta)
	case evdevModifierCtrl:
		s.ctrl = max(0, s.ctrl+delta)
	case evdevModifierAlt:
		s.alt = max(0, s.alt+delta)
	case evdevModifierCmd:
		s.cmd = max(0, s.cmd+delta)
	}
}

// held reports whether any key of modifier is down. Left and right count as
// one, so a sticky toggle reads the first press and the last release.
func (s *linuxModifierState) held(modifier string) bool {
	switch modifier {
	case evdevModifierShift:
		return s.shift > 0
	case evdevModifierCtrl:
		return s.ctrl > 0
	case evdevModifierAlt:
		return s.alt > 0
	case evdevModifierCmd:
		return s.cmd > 0
	}

	return false
}

// capAt lowers each count to at most limit's, so keys released out of sight
// drop out and nothing new is added.
func (s *linuxModifierState) capAt(limit linuxModifierState) {
	s.shift = min(s.shift, limit.shift)
	s.ctrl = min(s.ctrl, limit.ctrl)
	s.alt = min(s.alt, limit.alt)
	s.cmd = min(s.cmd, limit.cmd)
}

// minus returns each count less other's, never below zero.
func (s *linuxModifierState) minus(other linuxModifierState) linuxModifierState {
	return linuxModifierState{
		shift: max(s.shift-other.shift, 0),
		ctrl:  max(s.ctrl-other.ctrl, 0),
		alt:   max(s.alt-other.alt, 0),
		cmd:   max(s.cmd-other.cmd, 0),
	}
}

func (s *linuxModifierState) allZero() bool {
	return s.shift <= 0 && s.ctrl <= 0 && s.alt <= 0 && s.cmd <= 0
}

// EventTap intercepts keyboard events on Linux.
type EventTap struct {
	logger *zap.Logger
	// keyTimer logs per-key handling time at debug level.
	keyTimer tap.KeyTimer

	mu                   sync.RWMutex
	callback             tap.Callback
	typedCallback        func(key, text string)
	passthroughCallback  tap.PassthroughCallback
	hotkeys              []string
	stickyModifierToggle bool
	enabled              bool

	// Modifier passthrough state. Only the Wayland evdev backend reads it
	// (evdevSession.handlePress), since only the proxy keyboard can re-emit
	// an unbound chord. Chords are canonical (tap.CanonicalChord).
	passthroughEnabled   bool
	passthroughBlacklist map[string]struct{}
	interceptedChords    map[string]struct{}

	// Sticky modifier events dispatch only after every modifier held at
	// arming is released, as on macOS. SetStickyModifierToggle(true) disarms.
	stickyModifierDetectionArmed bool

	syntheticModifierEvents []pendingSyntheticModifierEvent

	stopCh chan struct{}
	doneCh chan struct{}

	// dispatchCh runs the callback off the tap goroutine, as on macOS, so a
	// key that exits the mode can't deadlock waiting for the tap to stop.
	dispatchCh chan dispatchedKey
	dispatchWg sync.WaitGroup
	destroyed  bool

	// dispatchEpoch is bumped on every Disable so dispatchLoop drops what was
	// buffered before it.
	dispatchEpoch atomic.Uint64

	// overlayPassiveOnce tells the Wayland overlay once to stop taking
	// keyboard focus after the evdev proxy takes the keys.
	overlayPassiveOnce sync.Once

	// dropWarned limits a full dispatch channel to one warning per overflow.
	dropWarned atomic.Bool

	// x11Grabbed is true from the X11 grab until its run ends, yields included.
	// YieldKeyboard asks the tap to let go through yieldCh.
	x11Grabbed atomic.Bool
	yieldCh    chan x11Yield

	// overlayCapture is true while the Wayland fallback holds the keyboard
	// through the overlay surface.
	overlayCapture atomic.Bool
}

// dispatchedKey is a key for the handler or a passthrough callback. Both share
// one queue to keep their order. text is the character the key types, "" for
// none. read is when the tap read it, zero if untimed.
type dispatchedKey struct {
	key         string
	text        string
	passthrough tap.PassthroughCallback
	read        time.Duration
}

// NewEventTap creates a new EventTap.
func NewEventTap(callback tap.Callback, logger *zap.Logger) *EventTap {
	tap := &EventTap{
		logger:   logger,
		keyTimer: tap.NewKeyTimer(logger),
		callback: callback,
	}
	tap.dispatchCh = make(chan dispatchedKey, dispatchChBufferSize)
	tap.yieldCh = make(chan x11Yield)
	tap.dispatchWg.Add(1)

	go tap.dispatchLoop()

	return tap
}

// Enable starts intercepting keyboard events.
func (et *EventTap) Enable() {
	et.mu.Lock()
	if et.enabled || et.destroyed {
		et.mu.Unlock()

		return
	}

	et.stopCh = make(chan struct{})
	et.doneCh = make(chan struct{})
	et.enabled = true
	et.mu.Unlock()

	go et.run()
}

// Disable stops intercepting keyboard events.
func (et *EventTap) Disable() {
	et.mu.Lock()
	if !et.enabled {
		et.mu.Unlock()

		return
	}

	stopCh := et.stopCh
	doneCh := et.doneCh
	et.enabled = false
	et.mu.Unlock()

	close(stopCh)

	<-doneCh

	// Discard any event dispatchLoop picked up before the drain.
	et.dispatchEpoch.Add(1)

	// The reader has exited, so anything buffered predates the stop.
	for {
		select {
		case <-et.dispatchCh:
		default:
			return
		}
	}
}

// Destroy stops and cleans up the EventTap. Later calls are no-ops.
func (et *EventTap) Destroy() {
	et.mu.Lock()
	if et.destroyed {
		et.mu.Unlock()

		return
	}

	et.destroyed = true
	et.mu.Unlock()

	et.Disable()

	// Closing dispatchCh stops the dispatch goroutine.
	close(et.dispatchCh)
	et.dispatchWg.Wait()
}

// SetHandler sets the callback for key events.
func (et *EventTap) SetHandler(handler func(key string)) {
	et.mu.Lock()
	defer et.mu.Unlock()

	et.callback = handler
}

// SetTypedHandler sets a callback that also gets the character each key
// types. It replaces the SetHandler callback while set.
func (et *EventTap) SetTypedHandler(handler func(key, text string)) {
	et.mu.Lock()
	defer et.mu.Unlock()

	et.typedCallback = handler
}

// SetHotkeys configures the hotkey list.
func (et *EventTap) SetHotkeys(hotkeys []string) {
	et.mu.Lock()
	defer et.mu.Unlock()

	et.hotkeys = append([]string(nil), hotkeys...)
}

// SetModifierPassthrough toggles modifier passthrough and records the chords
// Neru keeps consuming even when unbound. Only the Wayland evdev backend uses it.
func (et *EventTap) SetModifierPassthrough(enabled bool, blacklist []string) {
	set := tap.CanonicalChordSet(blacklist)

	et.mu.Lock()
	et.passthroughEnabled = enabled
	et.passthroughBlacklist = set
	et.mu.Unlock()
}

// SetInterceptedModifierKeys records the modifier chords the active mode still
// wants Neru to consume while passthrough is enabled.
func (et *EventTap) SetInterceptedModifierKeys(keys []string) {
	set := tap.CanonicalChordSet(keys)

	et.mu.Lock()
	et.interceptedChords = set
	et.mu.Unlock()
}

// SetPassthroughCallback sets the callback for passthrough mode.
func (et *EventTap) SetPassthroughCallback(cb tap.PassthroughCallback) {
	et.mu.Lock()
	defer et.mu.Unlock()

	et.passthroughCallback = cb
}

// SetStickyModifierToggle enables/disables sticky modifier toggle.
func (et *EventTap) SetStickyModifierToggle(enabled bool) {
	et.mu.Lock()
	defer et.mu.Unlock()

	et.stickyModifierToggle = enabled
	if enabled {
		// Stay disarmed until every pre-held modifier is released, so the
		// activation chord doesn't count as a sticky toggle.
		et.stickyModifierDetectionArmed = false
	} else {
		et.stickyModifierDetectionArmed = true
	}
}

// PostModifierEvent posts a modifier key event.
func (et *EventTap) PostModifierEvent(modifier string, isDown bool) {
	modifier = keyvocab.CanonicalModifier(modifier)
	if modifier == "" {
		return
	}

	// XTest modifier events re-enter the X11 tap, so book them to skip their
	// __modifier_ events. Wayland virtual keyboard modifiers produce no event,
	// so booking one there would eat a real press. Uses the same detector as
	// postLinuxModifierEvent.
	onWayland := platform.DetectLinuxBackend().IsWayland()
	if !onWayland {
		et.rememberSyntheticModifierEvent(modifier, isDown)
	}

	if !postLinuxModifierEvent(modifier, isDown) {
		if !onWayland {
			et.consumeSyntheticModifierEvent(modifier, isDown)
		}
	}
}

// syntheticModifierNames maps each modifier bit to the tap's name for it.
// Must match the names x11ModifierName returns.
var syntheticModifierNames = []struct {
	bit  action.Modifiers
	name string
}{
	{action.ModShift, evdevModifierShift},
	{action.ModCtrl, evdevModifierCtrl},
	{action.ModAlt, evdevModifierAlt},
	{action.ModCmd, evdevModifierCmd},
}

// RememberSyntheticModifier books a modifier key event Neru is about to
// inject so the tap ignores it. The X11 mouse injection presses real modifier
// keys, which re-enter the grab and can latch a sticky modifier (#1484).
//
// Call it right before injecting, since the grab reads on another goroutine.
// Entries expire after syntheticModifierSuppressionWindow. Not needed on
// Wayland, where virtual keyboard modifiers produce no event.
func (et *EventTap) RememberSyntheticModifier(modifier action.Modifiers, isDown bool) {
	name := syntheticModifierName(modifier)
	if name == "" {
		// Unreachable while each planned key has one modifier. Debug
		// level since it's per keypress and the injection still works.
		if et.logger != nil && modifier != 0 {
			et.logger.Debug(
				"Injected modifier key names no single modifier; leaving it unannounced",
				zap.Stringer("modifiers", modifier),
			)
		}

		return
	}

	et.rememberSyntheticModifierEvent(name, isDown)
}

// syntheticModifierName returns the tap's name for modifier, or "" unless it
// is exactly one. A key event consumes one entry, so booking two would
// leave one behind to swallow a real press.
func syntheticModifierName(modifier action.Modifiers) string {
	var name string

	for _, known := range syntheticModifierNames {
		if !modifier.Has(known.bit) {
			continue
		}

		if name != "" {
			return ""
		}

		name = known.name
	}

	return name
}

// x11Yield is one YieldKeyboard request. The tap closes released after
// ungrabbing, and the caller closes sent when its keys are out.
type x11Yield struct {
	released chan struct{}
	sent     chan struct{}
}

// YieldKeyboard runs send with the X11 keyboard grab released and regrabs
// after. Keys pressed meanwhile go to the focused window. Without a grab
// (Wayland, or no mode open) send just runs.
func (et *EventTap) YieldKeyboard(send func() error) error {
	err := et.KeysReachApp()
	if err != nil {
		return err
	}

	if !et.x11Grabbed.Load() {
		return send()
	}

	et.mu.RLock()
	doneCh := et.doneCh
	et.mu.RUnlock()

	request := x11Yield{released: make(chan struct{}), sent: make(chan struct{})}

	select {
	case et.yieldCh <- request:
	case <-doneCh:
		return send()
	}

	defer close(request.sent)

	<-request.released

	return send()
}

// errTypedKeysComeBack refuses a typed key while the Wayland fallback holds
// the keyboard, where it would come straight back to Neru.
var errTypedKeysComeBack = derrors.New(
	derrors.CodeNotSupported,
	"typing into the app needs a readable /dev/input and a writable /dev/uinput",
)

// KeysReachApp reports whether a key typed now would reach the focused app.
// It fails while the Wayland fallback holds the keyboard through the overlay.
func (et *EventTap) KeysReachApp() error {
	if et.overlayCapture.Load() {
		return errTypedKeysComeBack
	}

	return nil
}

// IsEnabled returns whether interception is active.
func (et *EventTap) IsEnabled() bool {
	et.mu.RLock()
	defer et.mu.RUnlock()

	return et.enabled
}

// stickyArmDetection arms sticky modifier detection. The platform handler
// calls it once all pre-held modifiers are released.
func (et *EventTap) stickyArmDetection() {
	et.mu.Lock()
	defer et.mu.Unlock()

	et.stickyModifierDetectionArmed = true
}

func (et *EventTap) stickyDetectionArmed() bool {
	et.mu.RLock()
	defer et.mu.RUnlock()

	return et.stickyModifierDetectionArmed
}

// shouldPassthroughChord reports whether an unbound modifier chord goes to
// the focused app, as on macOS. Needs passthrough on, Ctrl, Alt or Cmd in the
// chord (Shift alone stays in the mode), and not blacklisted or intercepted.
func (et *EventTap) shouldPassthroughChord(chord, text string) bool {
	// Check enabled first so the default off case skips the allocation.
	et.mu.RLock()
	enabled := et.passthroughEnabled
	et.mu.RUnlock()

	if !enabled || !keyvocab.HasPassthroughModifier(chord) {
		return false
	}

	// A binding may name the typed character (Shift+:). Deprecated, removed
	// in v2.
	names := [...]string{tap.CanonicalChord(chord), ""}
	if typed := keyvocab.TypedChord(chord, text); typed != "" {
		names[1] = tap.CanonicalChord(typed)
	}

	et.mu.RLock()
	defer et.mu.RUnlock()

	for _, name := range names {
		if name == "" {
			continue
		}

		if _, ok := et.passthroughBlacklist[name]; ok {
			return false
		}

		if _, ok := et.interceptedChords[name]; ok {
			return false
		}
	}

	return true
}

// firePassthroughCallback queues the passthrough callback, if any, behind
// earlier keys.
func (et *EventTap) firePassthroughCallback() {
	et.mu.RLock()
	cb := et.passthroughCallback
	et.mu.RUnlock()

	if cb != nil {
		et.enqueue(dispatchedKey{passthrough: cb})
	}
}

// run starts interception, evdev on Wayland and a keyboard grab on X11, picked
// by platform.DetectLinuxBackend (#1429). An unsupported backend runs the X11
// loop, which finds no DISPLAY and returns.
func (et *EventTap) run() {
	if platform.DetectLinuxBackend().IsWayland() {
		et.runWayland()
	} else {
		et.runX11()
	}
}

// dispatchKey enqueues a key for the dispatch goroutine, so the event-tap
// goroutine never blocks on the callback (see dispatchCh).
func (et *EventTap) dispatchKey(key string) {
	et.dispatchTypedKey(key, "")
}

// dispatchTypedKey is dispatchKey with the character the key types.
func (et *EventTap) dispatchTypedKey(key, text string) {
	if key == "" {
		return
	}

	et.enqueue(dispatchedKey{key: key, text: text, read: et.keyTimer.Stamp(key)})
}

func (et *EventTap) enqueue(dispatched dispatchedKey) {
	et.mu.RLock()
	destroyed := et.destroyed
	et.mu.RUnlock()

	if destroyed {
		return
	}

	select {
	case et.dispatchCh <- dispatched:
	default:
		if et.logger != nil && et.dropWarned.CompareAndSwap(false, true) {
			et.logger.Warn("Dispatch channel full, dropping keys")
		}
	}
}

// dispatchLoop runs queued keys and passthrough callbacks until dispatchCh
// closes.
func (et *EventTap) dispatchLoop() {
	defer et.dispatchWg.Done()

	for dispatched := range et.dispatchCh {
		epoch := et.dispatchEpoch.Load()

		et.mu.RLock()
		plain := et.callback
		typed := et.typedCallback
		et.mu.RUnlock()

		switch {
		case et.dispatchEpoch.Load() != epoch:
		case dispatched.passthrough != nil:
			dispatched.passthrough()
		case plain != nil || typed != nil:
			began := et.keyTimer.Begin(dispatched.read)

			if typed != nil {
				typed(dispatched.key, dispatched.text)
			} else {
				plain(dispatched.key)
			}

			et.keyTimer.End(dispatched.read, began)
		}

		// A drained channel re-arms the warning for the next overflow.
		if len(et.dispatchCh) == 0 && et.dropWarned.Load() {
			et.dropWarned.Store(false)
		}
	}
}

func (et *EventTap) stickyToggleEnabled() bool {
	et.mu.RLock()
	defer et.mu.RUnlock()

	return et.stickyModifierToggle
}

func (et *EventTap) rememberSyntheticModifierEvent(modifier string, isDown bool) {
	now := time.Now()

	et.mu.Lock()
	defer et.mu.Unlock()

	pending := make([]pendingSyntheticModifierEvent, 0, len(et.syntheticModifierEvents))
	for _, event := range et.syntheticModifierEvents {
		if now.Before(event.expiresAt) {
			pending = append(pending, event)
		}
	}

	pending = append(pending, pendingSyntheticModifierEvent{
		modifier:  modifier,
		isDown:    isDown,
		expiresAt: now.Add(syntheticModifierSuppressionWindow),
	})
	et.syntheticModifierEvents = pending
}

func (et *EventTap) consumeSyntheticModifierEvent(modifier string, isDown bool) bool {
	now := time.Now()

	et.mu.Lock()
	defer et.mu.Unlock()

	pending := make([]pendingSyntheticModifierEvent, 0, len(et.syntheticModifierEvents))
	consumed := false

	for _, event := range et.syntheticModifierEvents {
		if !now.Before(event.expiresAt) {
			continue
		}

		if !consumed && event.modifier == modifier && event.isDown == isDown {
			consumed = true

			continue
		}

		pending = append(pending, event)
	}

	et.syntheticModifierEvents = pending

	return consumed
}
