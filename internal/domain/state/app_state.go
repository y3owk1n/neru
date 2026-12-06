package state

import (
	"sync"

	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/event"
)

// ModeExitReason indicates how the most recent mode was exited.
type ModeExitReason int

const (
	// ModeExitReasonNone is the initial state, before any exit has been observed.
	ModeExitReasonNone ModeExitReason = iota
	// ModeExitReasonCompleted means the user made a deliberate selection.
	ModeExitReasonCompleted
	// ModeExitReasonCancelled means the user dismissed the mode without selecting.
	ModeExitReasonCancelled
	// ModeExitReasonSwitched means the mode closed because another one opened.
	ModeExitReasonSwitched
)

// AppState manages the core application state including enabled status,
// current mode, and various operational flags.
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

	// Callbacks, stored as maps for O(1) unsubscribe.
	// Note: All callback maps share a single nextCallbackID counter to ensure
	// globally unique subscription IDs. Each Off* method only unsubscribes from
	// its corresponding map, so misdirected unsubscribes are safely ignored.
	enabledStateCallbacks      map[uint64]func(bool)
	screenShareStateCallbacks  map[uint64]func(bool)
	scrollInvertStateCallbacks map[uint64]func(bool)
	nextCallbackID             uint64

	// events announces the screen-share and scroll-invert switches. Each is
	// published under mu, so two racing switches reach subscribers in the
	// order they applied.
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
		nextCallbackID:             1, // Start at 1 so 0 can be used as nil sentinel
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

// SetEnabledAnnounced sets the enabled state as SetEnabled does, calling
// announce under the same lock just before the change, so no reader sees what
// announce published without the state it announced. announce must not call
// back into s. A nil announce is skipped.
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
// Note: Due to the snapshot-then-invoke pattern in SetEnabled, a callback may fire
// once after unsubscription if SetEnabled was called before OffEnabledStateChanged.
// Callbacks should be idempotent to handle this gracefully.
func (s *AppState) OffEnabledStateChanged(id uint64) {
	s.mu.Lock()
	delete(s.enabledStateCallbacks, id)
	s.mu.Unlock()
}

// ToggleEnabled atomically toggles the enabled state and notifies callbacks.
// This avoids the check-then-act race of calling IsEnabled() + SetEnabled().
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

// PublishTo sets the bus the screen-share and scroll-invert switches are
// published on. Call it before anything switches either.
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
// This avoids the check-then-act race of calling IsHiddenForScreenShare() + SetHiddenForScreenShare().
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
// This avoids the check-then-act race of calling IsScrollInverted() + SetScrollInverted().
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

	// The declared name belongs to a ModeCustom session and to nothing else.
	// A declared mode names itself before entering, and any other mode
	// clears it on the way in.
	if mode != domain.ModeCustom {
		s.customModeName = ""
	}

	s.currentMode = mode
}

// SetCustomModeName records which declared mode a ModeCustom session is in.
// It is called before SetMode(ModeCustom), because entering the mode settles
// the keymap and the keymap of a declared mode is looked up by this name.
func (s *AppState) SetCustomModeName(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.customModeName = name
}

// CustomModeName returns the declared mode a ModeCustom session is in, and
// the empty string outside one.
func (s *AppState) CustomModeName() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.customModeName
}

// ModeName returns the current mode as a user reads it: a built-in mode's own
// name, or the declared name of the custom mode that is open. It is what the
// status report answers with, where "mode" alone would name nothing.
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

// PendingModeExitReason reads the exit reason without consuming it, for an
// observer that must not take the value from wait_for_mode_exit. Returns
// ModeExitReasonNone if no valid reason was recorded.
func (s *AppState) PendingModeExitReason() ModeExitReason {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if !s.modeExitReasonValid {
		return ModeExitReasonNone
	}

	return s.modeExitReason
}

// ConsumeModeExitReason atomically reads and resets the exit reason.
// Returns ModeExitReasonNone if no valid reason was recorded.
// This ensures each consumer (e.g. wait_for_mode_exit --bail) sees the
// value exactly once and stale values don't leak between chains.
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

// TrySetScreenChangeProcessing atomically sets the processing flag to true only if it's
// currently false. If processing is already in progress, it sets a pending-retry flag so
// the caller knows to re-run after the current processing completes.
// Returns true if the flag was successfully set (caller should proceed), false if
// processing is already in progress (pending-retry flag has been set).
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

// ResetScreenChangeProcessing unconditionally clears both the processing
// and pending-retry flags. It is intended only for panic-recovery paths
// where the normal Finish protocol cannot complete.
func (s *AppState) ResetScreenChangeProcessing() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.screenChangeProcessing = false
	s.screenChangePendingRetry = false
}

// FinishScreenChangeProcessing checks whether a retry was requested while
// processing was in progress. If a retry is pending, the processing flag
// remains set (caller retains exclusive ownership) and the pending-retry
// flag is cleared, and the caller should re-process. If no retry is pending,
// the processing flag is cleared and the caller is done.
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
