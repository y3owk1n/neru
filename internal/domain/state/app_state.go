package state

import (
	"sync"

	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/event"
)

// ModeExitReason indicates how the most recent mode was exited.
type ModeExitReason int

const (
	// ModeExitReasonNone is the initial state, before any exit.
	ModeExitReasonNone ModeExitReason = iota
	// ModeExitReasonCompleted means the user made a deliberate selection.
	ModeExitReasonCompleted
	// ModeExitReasonCancelled means the user dismissed the mode without selecting.
	ModeExitReasonCancelled
	// ModeExitReasonSwitched means the mode closed because another one opened.
	ModeExitReasonSwitched
)

// AppState holds core app state: enabled status, current mode and
// operational flags.
type AppState struct {
	mu sync.RWMutex

	// Core state
	enabled              bool
	currentMode          domain.Mode
	customModeName       string
	hiddenForScreenShare bool
	scrollInverted       bool
	modeExitReason       ModeExitReason
	modeExitReasonValid  bool

	// Callbacks, keyed for O(1) unsubscribe. All maps share nextCallbackID so
	// IDs are unique, and an Off* call with another map's ID does nothing.
	enabledStateCallbacks      map[uint64]func(bool)
	screenShareStateCallbacks  map[uint64]func(bool)
	scrollInvertStateCallbacks map[uint64]func(bool)
	nextCallbackID             uint64

	// events gets screen share and scroll invert switches, published under mu
	// so subscribers see them in apply order.
	events *event.Bus

	// Operational flags
	hotkeysRegistered        bool
	hotkeysTaken             int
	hotkeysRequested         int
	screenChangeProcessing   bool
	screenChangePendingRetry bool
	hotkeyRefreshPending     bool
}

// NewAppState creates a new AppState with default values.
func NewAppState() *AppState {
	return &AppState{
		enabled:                    true,
		currentMode:                domain.ModeIdle,
		hiddenForScreenShare:       false,
		scrollInverted:             false,
		enabledStateCallbacks:      make(map[uint64]func(bool)),
		screenShareStateCallbacks:  make(map[uint64]func(bool)),
		scrollInvertStateCallbacks: make(map[uint64]func(bool)),
		nextCallbackID:             1, // 0 means no subscription
	}
}

// IsEnabled returns whether the application is enabled.
func (s *AppState) IsEnabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.enabled
}

// SetEnabled sets the enabled state of the application.
func (s *AppState) SetEnabled(enabled bool) {
	s.SetEnabledAnnounced(enabled, nil)
}

// SetEnabledAnnounced is SetEnabled, but calls announce under the same lock
// just before the change, so readers never see the announcement without the
// state. announce must not call back into s. Nil is skipped.
func (s *AppState) SetEnabledAnnounced(enabled bool, announce func()) {
	s.mu.Lock()

	if announce != nil {
		announce()
	}

	oldEnabled := s.enabled
	s.enabled = enabled
	// Copy callbacks to slice for iteration outside lock
	callbacks := make([]func(bool), 0, len(s.enabledStateCallbacks))
	for _, cb := range s.enabledStateCallbacks {
		callbacks = append(callbacks, cb)
	}

	s.mu.Unlock()

	// Notify all callbacks if state actually changed
	if oldEnabled != enabled {
		for _, callback := range callbacks {
			// Call callback outside of lock to avoid deadlocks
			go callback(enabled)
		}
	}
}

// OnEnabledStateChanged registers a callback for when the enabled state changes.
// Returns a subscription ID that can be used to unsubscribe later.
func (s *AppState) OnEnabledStateChanged(callback func(bool)) uint64 {
	if callback == nil {
		return 0
	}

	s.mu.Lock()

	nextCallbackID := s.nextCallbackID
	s.nextCallbackID++
	s.enabledStateCallbacks[nextCallbackID] = callback
	currentState := s.enabled

	s.mu.Unlock()

	// Fire initial callback via goroutine for consistency with SetEnabled
	go callback(currentState)

	return nextCallbackID
}

// OffEnabledStateChanged unsubscribes a callback using the ID returned by OnEnabledStateChanged.
// If the ID is invalid (already unsubscribed or never existed), this is a no-op.
//
// A callback may still fire once after this if SetEnabled ran just before, so
// callbacks should be idempotent.
func (s *AppState) OffEnabledStateChanged(id uint64) {
	s.mu.Lock()
	delete(s.enabledStateCallbacks, id)
	s.mu.Unlock()
}

// ToggleEnabled atomically toggles the enabled state and notifies callbacks.
// Avoids the race of IsEnabled() then SetEnabled().
func (s *AppState) ToggleEnabled() {
	s.mu.Lock()
	oldEnabled := s.enabled
	s.enabled = !oldEnabled
	newEnabled := s.enabled

	// Copy callbacks to slice for iteration outside lock
	callbacks := make([]func(bool), 0, len(s.enabledStateCallbacks))
	for _, cb := range s.enabledStateCallbacks {
		callbacks = append(callbacks, cb)
	}

	s.mu.Unlock()

	// State always changes in a toggle, notify all callbacks
	for _, callback := range callbacks {
		go callback(newEnabled)
	}
}

// Enable enables the application.
func (s *AppState) Enable() {
	s.SetEnabled(true)
}

// Disable disables the application.
func (s *AppState) Disable() {
	s.SetEnabled(false)
}

// IsHiddenForScreenShare returns whether the overlay is hidden from screen sharing.
func (s *AppState) IsHiddenForScreenShare() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.hiddenForScreenShare
}

// PublishTo sets the bus for screen share and scroll invert switches. Call it
// before either switches.
func (s *AppState) PublishTo(bus *event.Bus) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.events = bus
}

// SetHiddenForScreenShare sets whether the overlay should be hidden from screen sharing.
func (s *AppState) SetHiddenForScreenShare(hidden bool) {
	s.mu.Lock()
	oldHidden := s.hiddenForScreenShare
	s.hiddenForScreenShare = hidden

	if oldHidden != hidden {
		s.events.Publish(event.Event{Name: event.ScreenShareHide, On: hidden})
	}
	// Copy callbacks to slice for iteration outside lock
	callbacks := make([]func(bool), 0, len(s.screenShareStateCallbacks))
	for _, cb := range s.screenShareStateCallbacks {
		callbacks = append(callbacks, cb)
	}

	s.mu.Unlock()

	// Notify all callbacks if state actually changed
	if oldHidden != hidden {
		for _, callback := range callbacks {
			// Call callback outside of lock to avoid deadlocks
			go callback(hidden)
		}
	}
}

// ToggleHiddenForScreenShare atomically toggles the screen share hidden state and notifies callbacks.
// Avoids the race of IsHiddenForScreenShare() then SetHiddenForScreenShare().
func (s *AppState) ToggleHiddenForScreenShare() bool {
	s.mu.Lock()
	oldHidden := s.hiddenForScreenShare
	s.hiddenForScreenShare = !oldHidden
	newHidden := s.hiddenForScreenShare
	s.events.Publish(event.Event{Name: event.ScreenShareHide, On: newHidden})

	// Copy callbacks to slice for iteration outside lock
	callbacks := make([]func(bool), 0, len(s.screenShareStateCallbacks))
	for _, cb := range s.screenShareStateCallbacks {
		callbacks = append(callbacks, cb)
	}

	s.mu.Unlock()

	// State always changes in a toggle, notify all callbacks
	for _, callback := range callbacks {
		go callback(newHidden)
	}

	return newHidden
}

// OnScreenShareStateChanged registers a callback for when the screen share state changes.
// Returns a subscription ID that can be used to unsubscribe later.
func (s *AppState) OnScreenShareStateChanged(callback func(bool)) uint64 {
	if callback == nil {
		return 0
	}

	s.mu.Lock()

	nextCallbackID := s.nextCallbackID
	s.nextCallbackID++
	s.screenShareStateCallbacks[nextCallbackID] = callback
	currentState := s.hiddenForScreenShare

	s.mu.Unlock()

	// Fire initial callback via goroutine for consistency with SetHiddenForScreenShare
	go callback(currentState)

	return nextCallbackID
}

// OffScreenShareStateChanged unsubscribes a callback using the ID returned by OnScreenShareStateChanged.
func (s *AppState) OffScreenShareStateChanged(id uint64) {
	s.mu.Lock()
	delete(s.screenShareStateCallbacks, id)
	s.mu.Unlock()
}

// IsScrollInverted returns whether scroll direction inversion is enabled.
func (s *AppState) IsScrollInverted() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.scrollInverted
}

// SetScrollInverted sets whether scroll direction inversion is enabled.
func (s *AppState) SetScrollInverted(inverted bool) {
	s.mu.Lock()
	oldInverted := s.scrollInverted
	s.scrollInverted = inverted

	if oldInverted != inverted {
		s.events.Publish(event.Event{Name: event.ScrollInvert, On: inverted})
	}

	callbacks := make([]func(bool), 0, len(s.scrollInvertStateCallbacks))
	for _, cb := range s.scrollInvertStateCallbacks {
		callbacks = append(callbacks, cb)
	}

	s.mu.Unlock()

	if oldInverted != inverted {
		for _, callback := range callbacks {
			go callback(inverted)
		}
	}
}

// ToggleScrollInverted atomically toggles the scroll invert state and notifies callbacks.
// Avoids the race of IsScrollInverted() then SetScrollInverted().
func (s *AppState) ToggleScrollInverted() bool {
	s.mu.Lock()
	oldInverted := s.scrollInverted
	s.scrollInverted = !oldInverted
	newInverted := s.scrollInverted
	s.events.Publish(event.Event{Name: event.ScrollInvert, On: newInverted})

	// Copy callbacks to slice for iteration outside lock
	callbacks := make([]func(bool), 0, len(s.scrollInvertStateCallbacks))
	for _, cb := range s.scrollInvertStateCallbacks {
		callbacks = append(callbacks, cb)
	}

	s.mu.Unlock()

	// State always changes in a toggle, notify all callbacks
	for _, callback := range callbacks {
		go callback(newInverted)
	}

	return newInverted
}

// OnScrollInvertStateChanged registers a callback for when the scroll invert state changes.
// Returns a subscription ID that can be used to unsubscribe later.
func (s *AppState) OnScrollInvertStateChanged(callback func(bool)) uint64 {
	if callback == nil {
		return 0
	}

	s.mu.Lock()

	nextCallbackID := s.nextCallbackID
	s.nextCallbackID++
	s.scrollInvertStateCallbacks[nextCallbackID] = callback
	currentState := s.scrollInverted

	s.mu.Unlock()

	// Fire initial callback via goroutine for consistency with SetScrollInverted
	go callback(currentState)

	return nextCallbackID
}

// OffScrollInvertStateChanged unsubscribes a callback using the ID returned by OnScrollInvertStateChanged.
func (s *AppState) OffScrollInvertStateChanged(id uint64) {
	s.mu.Lock()
	delete(s.scrollInvertStateCallbacks, id)
	s.mu.Unlock()
}

// CurrentMode returns the current application mode.
func (s *AppState) CurrentMode() domain.Mode {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.currentMode
}

// SetMode sets the current application mode.
// When entering a non-idle mode, any stale exit reason is invalidated.
func (s *AppState) SetMode(mode domain.Mode) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if mode != domain.ModeIdle {
		s.modeExitReason = ModeExitReasonNone
		s.modeExitReasonValid = false
	}

	// Only ModeCustom keeps the declared name. It's set before entering.
	if mode != domain.ModeCustom {
		s.customModeName = ""
	}

	s.currentMode = mode
}

// SetCustomModeName records which declared mode a ModeCustom session is in.
// Call it before SetMode(ModeCustom), since entering looks up the keymap by
// this name.
func (s *AppState) SetCustomModeName(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.customModeName = name
}

// CustomModeName returns the declared mode of a ModeCustom session, or "".
func (s *AppState) CustomModeName() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.customModeName
}

// ModeName returns the built-in mode name, or the declared name of an open
// custom mode. Used by the status report.
func (s *AppState) ModeName() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.currentMode == domain.ModeCustom && s.customModeName != "" {
		return s.customModeName
	}

	return domain.ModeString(s.currentMode)
}

// SetModeExitReason records how the current mode session exited. Must be
// called before the mode transitions to idle (before exitModeLocked).
func (s *AppState) SetModeExitReason(reason ModeExitReason) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.modeExitReason = reason
	s.modeExitReasonValid = true
}

// PendingModeExitReason reads the exit reason without consuming it, so
// observers don't steal it from wait_for_mode_exit. Returns
// ModeExitReasonNone if none was recorded.
func (s *AppState) PendingModeExitReason() ModeExitReason {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if !s.modeExitReasonValid {
		return ModeExitReasonNone
	}

	return s.modeExitReason
}

// ConsumeModeExitReason atomically reads and resets the exit reason, so a
// consumer like wait_for_mode_exit --bail sees it once and stale values don't
// leak between chains. Returns ModeExitReasonNone if none was recorded.
func (s *AppState) ConsumeModeExitReason() ModeExitReason {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.modeExitReasonValid {
		return ModeExitReasonNone
	}

	reason := s.modeExitReason
	s.modeExitReason = ModeExitReasonNone
	s.modeExitReasonValid = false

	return reason
}

// HotkeysRegistered returns whether hotkeys are currently registered.
func (s *AppState) HotkeysRegistered() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.hotkeysRegistered
}

// SetHotkeysRegistered sets the hotkeys registered flag.
func (s *AppState) SetHotkeysRegistered(registered bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.hotkeysRegistered = registered
}

// HotkeyCounts returns how many hotkeys the last registration took and how
// many it asked the platform for.
func (s *AppState) HotkeyCounts() (int, int) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.hotkeysTaken, s.hotkeysRequested
}

// SetHotkeyCounts records the result of a registration.
func (s *AppState) SetHotkeyCounts(taken, requested int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.hotkeysTaken = taken
	s.hotkeysRequested = requested
}

// TrySetScreenChangeProcessing sets the processing flag if it's clear and
// returns true, so the caller proceeds. If processing is already running it
// marks a retry and returns false.
func (s *AppState) TrySetScreenChangeProcessing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.screenChangeProcessing {
		s.screenChangePendingRetry = true

		return false
	}

	s.screenChangeProcessing = true

	return true
}

// ResetScreenChangeProcessing clears both the processing and retry flags.
// Only for panic recovery, where Finish can't run.
func (s *AppState) ResetScreenChangeProcessing() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.screenChangeProcessing = false
	s.screenChangePendingRetry = false
}

// FinishScreenChangeProcessing returns true if a retry was requested during
// processing. The caller then keeps ownership and should process again. On
// false the processing flag is cleared and the caller is done.
func (s *AppState) FinishScreenChangeProcessing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	retry := s.screenChangePendingRetry
	s.screenChangePendingRetry = false

	if !retry {
		s.screenChangeProcessing = false
	}

	return retry
}

// HotkeyRefreshPending returns whether a hotkey refresh is pending.
func (s *AppState) HotkeyRefreshPending() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.hotkeyRefreshPending
}

// SetHotkeyRefreshPending sets the hotkey refresh pending flag.
func (s *AppState) SetHotkeyRefreshPending(pending bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.hotkeyRefreshPending = pending
}
