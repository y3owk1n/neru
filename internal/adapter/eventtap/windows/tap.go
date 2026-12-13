//go:build windows

package windows

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/eventtap/tap"
	winplatform "github.com/y3owk1n/neru/internal/adapter/platform/windows"
	"github.com/y3owk1n/neru/internal/domain/keyvocab"
)

// dispatchChBufferSize bounds the hook thread's queue. Same as Linux.
const dispatchChBufferSize = 256

// dispatchEvent is a key for the handler or a passthrough notification.
// Both share one queue to keep their order.
type dispatchEvent struct {
	key string
	// text is the character the key types, "" for none (tap.TypedKeySource).
	text        string
	passthrough tap.PassthroughCallback
	epoch       uint64
	// read is when the hook read the key, zero if untimed.
	read time.Duration
}

// EventTap is a keyboard event interceptor on Windows.
type EventTap struct {
	logger *zap.Logger
	// keyTimer logs per-key handling time at debug level.
	keyTimer tap.KeyTimer

	mu                   sync.RWMutex
	callback             tap.Callback
	typedCallback        func(key, text string)
	passthroughCallback  tap.PassthroughCallback
	hotkeys              map[string]struct{} // comparison form
	stickyModifierToggle bool
	enabled              bool

	// Modifier passthrough state, read by handleKey. Chords are canonical
	// (tap.CanonicalChord).
	passthroughEnabled   bool
	passthroughBlacklist map[string]struct{}
	interceptedChords    map[string]struct{}

	// postedModifiers are sticky modifiers PostModifierEvent holds down, which
	// the hook reads into every chord. heldModifiers are the ones the user
	// holds, so a modifier both posted and held stays in the chord. Sets, since
	// key down autorepeats and left and right keys aren't told apart.
	postedModifiers map[string]struct{}
	heldModifiers   map[string]struct{}

	hook *winplatform.KeyboardHook

	// dispatchCh sends events from the hook thread to dispatchLoop, the only
	// goroutine calling the handler. Windows silently removes a WH_KEYBOARD_LL
	// hook that overruns LowLevelHooksTimeout, so the hook only enqueues.
	// Destroy closes stopDispatch. dispatchCh is never closed, so a key during
	// teardown gets dropped and can't panic.
	dispatchCh   chan dispatchEvent
	stopDispatch chan struct{}
	stopOnce     sync.Once
	dispatchWg   sync.WaitGroup

	// dispatchEpoch is stamped on each queued event and bumped on Disable.
	// dispatchLoop drops events from an older epoch.
	dispatchEpoch atomic.Uint64

	// dropWarned limits a full dispatch queue to one warning per overflow.
	dropWarned atomic.Bool
}

// NewEventTap creates a new event tap.
func NewEventTap(callback tap.Callback, logger *zap.Logger) *EventTap {
	if logger == nil {
		logger = zap.NewNop()
	}

	logger = logger.Named("eventtap")

	eventTap := &EventTap{
		logger:       logger,
		keyTimer:     tap.NewKeyTimer(logger),
		callback:     callback,
		dispatchCh:   make(chan dispatchEvent, dispatchChBufferSize),
		stopDispatch: make(chan struct{}),
	}

	eventTap.dispatchWg.Go(eventTap.dispatchLoop)

	return eventTap
}

// Enable enables the event tap.
func (et *EventTap) Enable() {
	et.mu.Lock()
	if et.enabled {
		et.mu.Unlock()

		return
	}

	et.enabled = true
	et.heldModifiers = nil
	et.mu.Unlock()

	hook, err := winplatform.StartKeyboardHook(et.handleKey)
	if err != nil {
		et.logger.Error("Failed to start keyboard hook", zap.Error(err))
		et.mu.Lock()
		et.enabled = false
		et.mu.Unlock()

		return
	}

	et.mu.Lock()
	et.hook = hook
	hook.SetMaskModifierTaps(et.stickyModifierToggle)
	et.mu.Unlock()
}

// Disable disables the event tap.
func (et *EventTap) Disable() {
	et.mu.Lock()
	if !et.enabled {
		et.mu.Unlock()

		return
	}

	hook := et.hook
	et.hook = nil
	et.enabled = false
	et.heldModifiers = nil
	et.mu.Unlock()

	if hook != nil {
		hook.Stop()
	}

	// Anything queued belongs to the mode that just exited. The bump handles an
	// event dispatchLoop already took, and the drain empties the rest. Disable
	// can run on the dispatcher, so neither step may wait on it.
	et.dispatchEpoch.Add(1)

	for {
		select {
		case <-et.dispatchCh:
		default:
			return
		}
	}
}

// Destroy disables the tap and stops its dispatcher, waiting for an in-flight
// key. Safe to call more than once.
func (et *EventTap) Destroy() {
	et.Disable()

	et.stopOnce.Do(func() {
		close(et.stopDispatch)
	})

	et.dispatchWg.Wait()
}

// SetHotkeys sets the global [hotkeys] chords registered with RegisterHotKey.
// handleKey hands these back to Windows. Primary resolves here, so
// UsePrimaryModifier runs first.
func (et *EventTap) SetHotkeys(hotkeys []string) {
	set := make(map[string]struct{}, len(hotkeys))
	for _, hotkey := range hotkeys {
		if normalized := keyvocab.NormalizeKeyForComparison(hotkey); normalized != "" {
			set[normalized] = struct{}{}
		}
	}

	et.mu.Lock()
	defer et.mu.Unlock()

	et.hotkeys = set
}

// SetModifierPassthrough toggles modifier passthrough and records the chords
// Neru keeps consuming even when unbound.
func (et *EventTap) SetModifierPassthrough(enabled bool, blacklist []string) {
	set := tap.CanonicalChordSet(blacklist)

	et.mu.Lock()
	defer et.mu.Unlock()

	et.passthroughEnabled = enabled
	et.passthroughBlacklist = set
}

// SetInterceptedModifierKeys records the modifier chords the active mode still
// wants Neru to consume while passthrough is enabled.
func (et *EventTap) SetInterceptedModifierKeys(keys []string) {
	set := tap.CanonicalChordSet(keys)

	et.mu.Lock()
	defer et.mu.Unlock()

	et.interceptedChords = set
}

// SetPassthroughCallback sets the passthrough callback.
func (et *EventTap) SetPassthroughCallback(cb tap.PassthroughCallback) {
	et.mu.Lock()
	defer et.mu.Unlock()

	et.passthroughCallback = cb
}

// SetStickyModifierToggle enables or disables sticky modifier toggle detection.
func (et *EventTap) SetStickyModifierToggle(enabled bool) {
	et.mu.Lock()
	defer et.mu.Unlock()

	et.stickyModifierToggle = enabled

	if et.hook != nil {
		et.hook.SetMaskModifierTaps(enabled)
	}
}

// PostModifierEvent injects a modifier press or release. Injected keys are
// tagged, so the hook passes them on without reading a toggle.
func (et *EventTap) PostModifierEvent(modifier string, isDown bool) {
	modifier = keyvocab.CanonicalModifier(modifier)
	if modifier == "" {
		return
	}

	err := winplatform.PostModifierKey(modifier, isDown)
	if err != nil {
		et.logger.Warn("Failed to post modifier event", zap.Error(err))

		return
	}

	et.notePostedModifier(modifier, isDown)
}

// SetKeyboardLayout forces the layout keys are named in by its identifier, or
// goes back to automatic for "". Returns false if no installed layout matches.
func (et *EventTap) SetKeyboardLayout(layoutID string) bool {
	return winplatform.SetReferenceKeyboardLayout(layoutID)
}

// IsEnabled returns whether the event tap is enabled.
func (et *EventTap) IsEnabled() bool {
	et.mu.RLock()
	defer et.mu.RUnlock()

	return et.enabled
}

// SetHandler sets the key handler.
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

// EnableWithContext enables the event tap with context.
func (et *EventTap) EnableWithContext(_ context.Context) error {
	et.Enable()

	return nil
}

// DisableWithContext disables the event tap with context.
func (et *EventTap) DisableWithContext(_ context.Context) error {
	et.Disable()

	return nil
}

// notePostedModifier records a modifier the tap posted down or up.
func (et *EventTap) notePostedModifier(modifier string, isDown bool) {
	et.mu.Lock()
	defer et.mu.Unlock()

	if !isDown {
		delete(et.postedModifiers, modifier)

		return
	}

	if et.postedModifiers == nil {
		et.postedModifiers = make(map[string]struct{})
	}

	et.postedModifiers[modifier] = struct{}{}
}

// noteHeldModifier records a modifier the user pressed or released, and
// reports a down for one already held (Windows autorepeat).
func (et *EventTap) noteHeldModifier(modifier string, isDown bool) bool {
	et.mu.Lock()
	defer et.mu.Unlock()

	if !isDown {
		delete(et.heldModifiers, modifier)

		return false
	}

	if _, held := et.heldModifiers[modifier]; held {
		return true
	}

	if et.heldModifiers == nil {
		et.heldModifiers = make(map[string]struct{})
	}

	et.heldModifiers[modifier] = struct{}{}

	return false
}

// physicalChord returns chord without modifiers only the tap holds.
func (et *EventTap) physicalChord(chord string) string {
	et.mu.RLock()
	defer et.mu.RUnlock()

	if len(et.postedModifiers) == 0 {
		return chord
	}

	parts := strings.Split(chord, "+")
	kept := parts[:0]

	for i, part := range parts {
		if i < len(parts)-1 {
			mod := keyvocab.CanonicalModifier(part)
			_, posted := et.postedModifiers[mod]
			_, held := et.heldModifiers[mod]

			if posted && !held {
				continue
			}
		}

		kept = append(kept, part)
	}

	return strings.Join(kept, "+")
}

// isRegisteredHotkey reports whether key is a registered global hotkey,
// compared normalized so "Primary+G" matches "Ctrl+G".
func (et *EventTap) isRegisteredHotkey(key string) bool {
	normalized := keyvocab.NormalizeKeyForComparison(key)

	et.mu.RLock()
	defer et.mu.RUnlock()

	_, ok := et.hotkeys[normalized]

	return ok
}

func (et *EventTap) handleKey(key, text string, isUp bool) bool {
	// An unnamed key, such as a dead key, goes to the app so accents still
	// compose. It still ends a modifier tap.
	if key == "" {
		if !isUp {
			et.dispatchKey(keyvocab.UnnamedKeyEvent)
		}

		return false
	}

	if mod := keyvocab.CanonicalModifier(key); mod != "" {
		// Only the first down of a hold reaches the handler, so
		// tap_max_duration measures the whole hold.
		repeat := et.noteHeldModifier(mod, !isUp)

		if !repeat && et.stickyToggleEnabled() {
			et.dispatchKey(keyvocab.ModifierToggleEvent(mod, !isUp))
		}

		return false
	}

	if isUp {
		if keyUp := keyvocab.KeyUpEvent(key); keyUp != "" {
			et.dispatchKey(keyUp)
		}

		return false
	}

	normalized := keyvocab.NormalizeKey(key)

	// A Ctrl, Alt or Cmd chord goes to the app or to Neru, never both.
	if keyvocab.HasPassthroughModifier(normalized) {
		// Hand back chords registered with RegisterHotKey. It still fires during a mode,
		// and dispatching too would run the binding twice, since the handler
		// falls back to global hotkeys (settledKeymaps in
		// internal/app/modes/keymap.go). Same as platform/darwin/eventtap_darwin.m.
		//
		// Only a physically pressed chord counts. With Shift sticky, Ctrl+J
		// reads as Ctrl+Shift+J and must not fire that hotkey. It's dispatched,
		// and the handler strips the sticky part.
		if et.physicalChord(normalized) == normalized && et.isRegisteredHotkey(normalized) {
			return false
		}

		// Pass an unbound chord through as the real event. The hook forwards
		// per event, so nothing is replayed. Modifiers already went through.
		if et.shouldPassthroughChord(normalized) {
			et.firePassthroughCallback()

			return false
		}

		et.dispatchKey(normalized)

		return true
	}

	// Consume every other key down, as on macOS.
	et.dispatchTypedKey(normalized, text)

	return true
}

// shouldPassthroughChord reports whether an unbound modifier chord goes to
// the focused app, as on macOS. Needs passthrough on and the chord neither
// blacklisted nor intercepted. Caller checked it has Ctrl, Alt or Cmd.
func (et *EventTap) shouldPassthroughChord(chord string) bool {
	et.mu.RLock()
	defer et.mu.RUnlock()

	if !et.passthroughEnabled {
		return false
	}

	canonical := tap.CanonicalChord(chord)

	if _, ok := et.passthroughBlacklist[canonical]; ok {
		return false
	}

	if _, ok := et.interceptedChords[canonical]; ok {
		return false
	}

	return true
}

// firePassthroughCallback queues the passthrough callback, if any, behind
// earlier keys.
func (et *EventTap) firePassthroughCallback() {
	et.mu.RLock()
	callback := et.passthroughCallback
	et.mu.RUnlock()

	if callback != nil {
		et.enqueue(dispatchEvent{passthrough: callback})
	}
}

// dispatchKey queues a key for the dispatcher. Never blocks, since it runs on
// the hook thread.
func (et *EventTap) dispatchKey(key string) {
	et.dispatchTypedKey(key, "")
}

func (et *EventTap) dispatchTypedKey(key, text string) {
	if key != "" {
		et.enqueue(dispatchEvent{key: key, text: text, read: et.keyTimer.Stamp(key)})
	}
}

func (et *EventTap) enqueue(event dispatchEvent) {
	event.epoch = et.dispatchEpoch.Load()

	select {
	case <-et.stopDispatch:
	case et.dispatchCh <- event:
	default:
		if et.dropWarned.CompareAndSwap(false, true) {
			et.logger.Warn("Dispatch queue full, dropping events")
		}
	}
}

// dispatchLoop delivers queued events to the handler in order.
func (et *EventTap) dispatchLoop() {
	for {
		select {
		case <-et.stopDispatch:
			return
		case event := <-et.dispatchCh:
			et.deliver(event)

			// A drained queue re-arms the warning for the next overflow.
			if len(et.dispatchCh) == 0 && et.dropWarned.Load() {
				et.dropWarned.Store(false)
			}
		}
	}
}

func (et *EventTap) deliver(event dispatchEvent) {
	if et.dispatchEpoch.Load() != event.epoch {
		return
	}

	et.mu.RLock()
	callback := et.callback
	typedCallback := et.typedCallback
	et.mu.RUnlock()

	switch {
	case event.passthrough != nil:
		event.passthrough()
	case typedCallback != nil:
		began := et.keyTimer.Begin(event.read)
		typedCallback(event.key, event.text)
		et.keyTimer.End(event.read, began)
	case callback != nil:
		began := et.keyTimer.Begin(event.read)
		callback(event.key)
		et.keyTimer.End(event.read, began)
	}
}

func (et *EventTap) stickyToggleEnabled() bool {
	et.mu.RLock()
	defer et.mu.RUnlock()

	return et.stickyModifierToggle
}
