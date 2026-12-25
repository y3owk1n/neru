//go:build darwin

package darwin

import (
	"runtime"
	"sync"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/logger"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

type callbackPair struct {
	press   ports.HotkeyCallback
	release ports.HotkeyCallback
	tap     unsafe.Pointer // handle on the shared hotkey CGEventTap
}

// Manager registers global hotkeys and dispatches their callbacks.
type Manager struct {
	callbacks map[ports.HotkeyID]callbackPair
	mu        sync.RWMutex
	logger    *zap.Logger
	nextID    ports.HotkeyID
}

// NewManager creates a hotkey manager.
func NewManager(logger *zap.Logger) *Manager {
	if logger == nil {
		logger = zap.NewNop()
	}

	manager := &Manager{
		callbacks: make(map[ports.HotkeyID]callbackPair),
		logger:    logger.Named("hotkeys"),
		nextID:    1,
	}

	// Free the C hotkey handles if the manager is collected without
	// UnregisterAll.
	runtime.SetFinalizer(manager, func(manager *Manager) {
		manager.mu.Lock()
		for _, pair := range manager.callbacks {
			darwin.DestroyHotkeyTap(pair.tap)
		}

		manager.callbacks = nil
		manager.mu.Unlock()
	})

	return manager
}

// Register adds a global hotkey such as "Cmd+Shift+X" that runs callback on
// press.
func (m *Manager) Register(
	keyString string,
	callback ports.HotkeyCallback,
) (ports.HotkeyID, error) {
	return m.RegisterWithRelease(keyString, callback, nil)
}

// RegisterWithRelease adds a new global hotkey with press and optional release callbacks.
func (m *Manager) RegisterWithRelease(
	keyString string,
	pressCallback ports.HotkeyCallback,
	releaseCallback ports.HotkeyCallback,
) (ports.HotkeyID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	keyCode, modifiers, ok := darwin.ParseKeyString(keyString)
	if !ok {
		return 0, derrors.Newf(
			derrors.CodeInvalidInput,
			"failed to parse key string: %s",
			keyString,
		)
	}

	hotkeyID := m.nextID
	m.nextID++

	tap := darwin.CreateHotkeyTap(int(hotkeyID), keyCode, modifiers)
	if tap == nil {
		return 0, derrors.Newf(
			derrors.CodeHotkeyRegisterFailed,
			"failed to register hotkey %s, check Accessibility permissions",
			keyString,
		)
	}

	m.callbacks[hotkeyID] = callbackPair{
		press:   pressCallback,
		release: releaseCallback,
		tap:     tap,
	}

	return hotkeyID, nil
}

// Unregister removes a registered hotkey by ID.
func (m *Manager) Unregister(hotkeyID ports.HotkeyID) {
	m.mu.Lock()
	defer m.mu.Unlock()

	pair, ok := m.callbacks[hotkeyID]
	if ok {
		darwin.DestroyHotkeyTap(pair.tap)
		delete(m.callbacks, hotkeyID)
	}

	m.logger.Debug("Unregistered hotkey", zap.Int("id", int(hotkeyID)))
}

// UnregisterAll removes every registered hotkey.
func (m *Manager) UnregisterAll() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, pair := range m.callbacks {
		darwin.DestroyHotkeyTap(pair.tap)
	}

	m.logger.Debug("Unregistered all hotkeys", zap.Int("count", len(m.callbacks)))

	m.callbacks = make(map[ports.HotkeyID]callbackPair)
}

// handleCallback runs the callback for a hotkey event from the C bridge.
func (m *Manager) handleCallback(hotkeyID ports.HotkeyID, eventKind darwin.HotkeyEventKind) {
	m.mu.RLock()
	callbacks, ok := m.callbacks[hotkeyID]
	m.mu.RUnlock()

	if !ok {
		m.logger.Debug("No callback registered for hotkey", zap.Int("id", int(hotkeyID)))

		return
	}

	switch eventKind {
	case darwin.HotkeyEventReleased:
		if callbacks.release != nil {
			m.logger.Debug("Hotkey released", zap.Int("id", int(hotkeyID)))
			callbacks.release()
		}
	case darwin.HotkeyEventPressed:
		if callbacks.press != nil {
			m.logger.Debug("Hotkey pressed", zap.Int("id", int(hotkeyID)))
			callbacks.press()
		}
	}
}

// globalManager is the manager the C callback bridge forwards events to.
var globalManager *Manager

// SetGlobalManager sets the manager the C callback bridge uses. Call once at
// startup.
func SetGlobalManager(manager *Manager) {
	if manager != nil {
		manager.logger.Debug("Setting global hotkey manager")
	} else {
		logger.Get().Named("hotkeys").Debug("Setting global hotkey manager to nil")
	}

	globalManager = manager

	if manager != nil {
		darwin.SetHotkeyHandler(func(hotkeyID int, eventKind darwin.HotkeyEventKind) {
			if globalManager != nil {
				go globalManager.handleCallback(ports.HotkeyID(hotkeyID), eventKind)
			}
		})
	} else {
		darwin.SetHotkeyHandler(nil)
	}
}
