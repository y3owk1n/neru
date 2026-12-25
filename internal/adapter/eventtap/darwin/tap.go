//go:build darwin

package darwin

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#include "../../platform/darwin/eventtap.h"
#include <stdlib.h>

extern void eventTapCallbackBridge(char* key, void* userData);
extern void eventTapTypedCallbackBridge(char* key, char* text, void* userData);
extern void eventTapPassthroughBridge(void* userData);
*/
import "C"

import (
	"sync"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap/tap"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
)

type callbackEventKind uint8

const (
	callbackEventKey callbackEventKind = iota
	callbackEventPassthrough
)

type callbackEvent struct {
	kind callbackEventKind
	key  string
	// text is the character the key types, "" for none (tap.TypedKeySource).
	text                string
	passthroughCallback tap.PassthroughCallback
	// stamp times the key to the screen when debug logging is on.
	stamp darwin.KeyStamp
}

// unboundedQueue is an unbounded event queue. push never blocks. The consumer
// drains it with next().
type unboundedQueue struct {
	mu    sync.Mutex
	cond  *sync.Cond
	queue []callbackEvent
	done  bool
}

func newUnboundedQueue() *unboundedQueue {
	q := &unboundedQueue{}
	q.cond = sync.NewCond(&q.mu)

	return q
}

func (q *unboundedQueue) push(event callbackEvent) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.done {
		return
	}
	q.queue = append(q.queue, event)
	q.cond.Signal()
}

func (q *unboundedQueue) next() (callbackEvent, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.queue) == 0 && !q.done {
		q.cond.Wait()
	}
	if len(q.queue) > 0 {
		event := q.queue[0]
		q.queue[0] = callbackEvent{} // allow GC
		q.queue = q.queue[1:]

		return event, true
	}

	return callbackEvent{}, false
}

func (q *unboundedQueue) close() {
	q.mu.Lock()
	q.done = true
	q.cond.Broadcast()
	q.mu.Unlock()
}

// EventTap is a keyboard event interceptor that captures global key presses.
type EventTap struct {
	handle C.EventTap
	logger *zap.Logger

	callbackMu          sync.RWMutex
	callback            tap.Callback
	typedCallback       func(key, text string)
	passthroughCallback tap.PassthroughCallback

	queue        *unboundedQueue
	stopDispatch chan struct{}
	stopOnce     sync.Once
	dispatchWg   sync.WaitGroup
}

// NewEventTap creates a global keyboard event tap. Returns nil if it can't,
// usually for lack of Accessibility permission.
func NewEventTap(callback tap.Callback, logger *zap.Logger) *EventTap {
	if logger == nil {
		logger = zap.NewNop()
	}

	logger = logger.Named("eventtap")

	eventTap := &EventTap{
		callback:     callback,
		logger:       logger,
		queue:        newUnboundedQueue(),
		stopDispatch: make(chan struct{}),
	}

	eventTap.handle = C.NeruCreateEventTap(
		C.EventTapCallback(C.eventTapCallbackBridge),
		C.EventTapTypedCallback(C.eventTapTypedCallbackBridge),
		nil,
	)
	if eventTap.handle == nil {
		logger.Warn("Failed to create event tap, check Accessibility permissions")

		return nil
	}

	eventTap.startDispatcher()

	globalEventTapMu.Lock()
	globalEventTap = eventTap
	globalEventTapMu.Unlock()

	return eventTap
}

// Enable starts capturing keys.
func (et *EventTap) Enable() {
	if et.handle != nil {
		C.NeruEnableEventTap(et.handle)
		et.logger.Debug("Event tap enabled")
	} else {
		et.logger.Warn("Cannot enable nil event tap")
	}
}

// SetHotkeys sets the hotkeys the tap intercepts. Everything else passes
// through.
func (et *EventTap) SetHotkeys(hotkeys []string) {
	if et.handle == nil {
		et.logger.Warn("Cannot set hotkeys on nil event tap")

		return
	}

	cHotkeys := make([]*C.char, len(hotkeys))
	for index, hotkey := range hotkeys {
		if hotkey != "" {
			cHotkeys[index] = C.CString(hotkey)

			defer C.free(unsafe.Pointer(cHotkeys[index]))
		} else {
			cHotkeys[index] = nil
		}
	}

	cHotkeysPtr := (**C.char)(nil)
	if len(cHotkeys) > 0 {
		cHotkeysPtr = &cHotkeys[0]
	}

	C.NeruSetEventTapHotkeys(et.handle, cHotkeysPtr, C.int(len(cHotkeys)))
	et.logger.Debug("Event tap hotkeys set", zap.Int("count", len(hotkeys)))
}

// SetModifierPassthrough sets whether unbound modifier shortcuts pass through
// to macOS, and which stay blocked.
func (et *EventTap) SetModifierPassthrough(enabled bool, blacklist []string) {
	if et.handle == nil {
		et.logger.Warn("Cannot set modifier passthrough on nil event tap")

		return
	}

	cKeys := make([]*C.char, len(blacklist))
	for index, key := range blacklist {
		if key != "" {
			cKeys[index] = C.CString(key)

			defer C.free(unsafe.Pointer(cKeys[index]))
		} else {
			cKeys[index] = nil
		}
	}

	cKeysPtr := (**C.char)(nil)
	if len(cKeys) > 0 {
		cKeysPtr = &cKeys[0]
	}

	enabledValue := 0
	if enabled {
		enabledValue = 1
	}

	C.NeruSetEventTapModifierPassthrough(
		et.handle,
		C.int(enabledValue),
		cKeysPtr,
		C.int(len(cKeys)),
	)
	et.logger.Debug(
		"Event tap modifier passthrough set",
		zap.Bool("enabled", enabled),
		zap.Int("blacklist_count", len(blacklist)),
	)
}

// SetInterceptedModifierKeys sets the modifier shortcuts the active mode still
// consumes.
func (et *EventTap) SetInterceptedModifierKeys(keys []string) {
	if et.handle == nil {
		et.logger.Warn("Cannot set intercepted modifier keys on nil event tap")

		return
	}

	cKeys := make([]*C.char, len(keys))
	for index, key := range keys {
		if key != "" {
			cKeys[index] = C.CString(key)

			defer C.free(unsafe.Pointer(cKeys[index]))
		} else {
			cKeys[index] = nil
		}
	}

	cKeysPtr := (**C.char)(nil)
	if len(cKeys) > 0 {
		cKeysPtr = &cKeys[0]
	}

	C.NeruSetEventTapInterceptedModifierKeys(et.handle, cKeysPtr, C.int(len(cKeys)))
	et.logger.Debug("Intercepted modifier keys set", zap.Int("count", len(keys)))
}

// SetPassthroughCallback sets a func called when a modifier shortcut passes
// through to macOS. nil clears it.
func (et *EventTap) SetPassthroughCallback(callback tap.PassthroughCallback) {
	if et.handle == nil {
		et.logger.Warn("Cannot set passthrough callback on nil event tap")

		return
	}

	et.callbackMu.Lock()
	defer et.callbackMu.Unlock()

	et.passthroughCallback = callback

	if callback != nil {
		C.NeruSetEventTapPassthroughCallback(
			et.handle,
			C.EventTapPassthroughCallback(C.eventTapPassthroughBridge),
		)
	} else {
		C.NeruSetEventTapPassthroughCallback(et.handle, nil)
	}
}

// SetStickyModifierToggle turns sticky modifier detection on or off. When on,
// Shift, Cmd, Alt and Ctrl are sent to the callback as "__modifier_<name>_down/up".
func (et *EventTap) SetStickyModifierToggle(enabled bool) {
	if et.handle == nil {
		et.logger.Warn("Cannot set sticky modifier toggle on nil event tap")

		return
	}

	cEnabled := C.int(0)
	if enabled {
		cEnabled = C.int(1)
	}

	C.NeruSetEventTapStickyModifierToggle(et.handle, cEnabled)
}

// SetKeyboardLayout sets the reference layout for key translation. Returns
// false if a given layout ID can't be resolved.
func (et *EventTap) SetKeyboardLayout(layoutID string) bool {
	return darwin.SetReferenceKeyboardLayout(layoutID)
}

// PostModifierEvent posts a synthetic modifier press or release. modifier is
// one of "cmd", "shift", "alt", "ctrl".
func (et *EventTap) PostModifierEvent(modifier string, isDown bool) {
	cModifier := C.CString(modifier)
	defer C.free(unsafe.Pointer(cModifier))

	cDown := C.int(0)
	if isDown {
		cDown = C.int(1)
	}

	C.NeruPostEventTapModifierEvent(cModifier, cDown)
}

// Disable stops capturing keys.
func (et *EventTap) Disable() {
	if et.handle != nil {
		C.NeruDisableEventTap(et.handle)
		et.logger.Debug("Event tap disabled")
	} else {
		et.logger.Warn("Cannot disable nil event tap")
	}
}

// Destroy disables and frees the tap, then clears the callbacks.
func (et *EventTap) Destroy() {
	// Clear the global first so C callbacks stop enqueuing during teardown.
	globalEventTapMu.Lock()
	if globalEventTap == et {
		globalEventTap = nil
	}
	globalEventTapMu.Unlock()

	et.stopDispatcher()

	if et.handle == nil {
		et.logger.Warn("Cannot destroy nil event tap")

		return
	}

	et.Disable()

	C.NeruDestroyEventTap(et.handle)
	et.handle = nil

	et.callbackMu.Lock()
	defer et.callbackMu.Unlock()

	et.callback = nil
	et.typedCallback = nil
	et.passthroughCallback = nil

	et.logger.Debug("Event tap destroyed")
}

// SetTypedHandler sets a callback that also gets the character each key
// types. It replaces the NewEventTap callback while set.
func (et *EventTap) SetTypedHandler(handler func(key, text string)) {
	et.callbackMu.Lock()
	defer et.callbackMu.Unlock()

	et.typedCallback = handler
}

// handleKeyCallback passes a key from the C tap to the callback, if set.
func (et *EventTap) handleKeyCallback(key, text string) {
	et.callbackMu.RLock()
	callback := et.callback
	typedCallback := et.typedCallback
	et.callbackMu.RUnlock()

	switch {
	case typedCallback != nil:
		typedCallback(key, text)
	case callback != nil:
		callback(key)
	}
}

func (et *EventTap) handlePassthroughCallback(callback tap.PassthroughCallback) {
	if callback != nil {
		callback()
	}
}

func (et *EventTap) startDispatcher() {
	et.dispatchWg.Go(func() {
		for {
			select {
			case <-et.stopDispatch:
				// Drain what's left before exiting.
				for {
					event, ok := et.queue.next()
					if !ok {
						return
					}
					switch event.kind {
					case callbackEventKey:
						et.handleKeyCallback(event.key, event.text)
					case callbackEventPassthrough:
						et.handlePassthroughCallback(event.passthroughCallback)
					}
				}
			default:
			}

			event, ok := et.queue.next()
			if !ok {
				return
			}
			switch event.kind {
			case callbackEventKey:
				et.handleKeyCallback(event.key, event.text)
				darwin.KeyHandled(event.stamp)
			case callbackEventPassthrough:
				et.handlePassthroughCallback(event.passthroughCallback)
			}
		}
	})
}

func (et *EventTap) stopDispatcher() {
	et.stopOnce.Do(func() {
		et.queue.close()
		close(et.stopDispatch)
	})

	et.dispatchWg.Wait()
}

func (et *EventTap) enqueueKey(key, text string, stamp darwin.KeyStamp) {
	select {
	case <-et.stopDispatch:
		return
	default:
	}

	et.queue.push(callbackEvent{
		kind:  callbackEventKey,
		key:   key,
		text:  text,
		stamp: stamp,
	})
}

func (et *EventTap) enqueuePassthrough(callback tap.PassthroughCallback) {
	if callback == nil {
		return
	}

	select {
	case <-et.stopDispatch:
		return
	default:
	}

	et.queue.push(callbackEvent{
		kind:                callbackEventPassthrough,
		passthroughCallback: callback,
	})
}

// globalEventTap routes events from the C bridge functions back to the Go
// EventTap. Access it under globalEventTapMu.
var (
	globalEventTap   *EventTap
	globalEventTapMu sync.RWMutex
)

// eventTapCallbackBridge receives keys from C and queues them for the
// dispatcher.
//
//export eventTapCallbackBridge
func eventTapCallbackBridge(key *C.char, _ unsafe.Pointer) {
	globalEventTapMu.RLock()
	eventTap := globalEventTap
	globalEventTapMu.RUnlock()

	if eventTap != nil && key != nil {
		goKey := C.GoString(key)
		eventTap.enqueueKey(goKey, "", darwin.TakeKeyStamp())
	}
}

// eventTapTypedCallbackBridge receives a Shift chord and the character it
// types from C and queues them for the dispatcher.
//
//export eventTapTypedCallbackBridge
func eventTapTypedCallbackBridge(key, text *C.char, _ unsafe.Pointer) {
	globalEventTapMu.RLock()
	eventTap := globalEventTap
	globalEventTapMu.RUnlock()

	if eventTap == nil || key == nil {
		return
	}

	goText := ""
	if text != nil {
		goText = printableText(C.GoString(text))
	}

	eventTap.enqueueKey(C.GoString(key), goText, darwin.TakeKeyStamp())
}

// printableText returns text if it is one printable rune other than space,
// else "". Shift+Tab translates to a tab, which vim would take for Tab.
func printableText(text string) string {
	r, size := utf8.DecodeRuneInString(text)
	if size != len(text) || r == ' ' || !unicode.IsPrint(r) {
		return ""
	}

	return text
}

// eventTapPassthroughBridge runs on the tap thread when a modifier shortcut
// passes through to macOS. It queues the callback so it stays in order with
// keys and doesn't block the tap thread.
//
//export eventTapPassthroughBridge
func eventTapPassthroughBridge(_ unsafe.Pointer) {
	globalEventTapMu.RLock()
	eventTap := globalEventTap
	globalEventTapMu.RUnlock()

	if eventTap != nil {
		eventTap.callbackMu.RLock()
		cb := eventTap.passthroughCallback
		eventTap.callbackMu.RUnlock()

		if cb != nil {
			eventTap.enqueuePassthrough(cb)
		}
	}
}
