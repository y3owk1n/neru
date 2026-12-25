package mocks

import (
	"sync"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// MockAppWatcherPort is a mock implementation of ports.AppWatcherPort.
//
// Registered callbacks are retained so a test can fire them directly with
// EmitActivate and friends, standing in for a platform focus event.
type MockAppWatcherPort struct {
	mu sync.Mutex

	started     bool
	stopped     bool
	mcDetection bool

	// activateCallbacksAtStart is how many activate callbacks were registered
	// when Start was called. It is that instant rather than the count now
	// because a watcher started before anything registered drops what it
	// reports until something does, and nothing goes back for a dropped
	// activation.
	activateCallbacksAtStart int

	activateCallbacks   []ports.AppEventCallback
	deactivateCallbacks []ports.AppEventCallback
	terminateCallbacks  []ports.AppEventCallback
	screenCallbacks     []func()
	mcActivated         []func()
	mcDeactivated       []func()
	frontAppSwitch      []ports.AppEventCallback
	menuTracking        []func()
	uiChanged           []func()

	// watchingUI is whether UI changes are being reported, between
	// WatchFocusedAppUI and StopWatchingUI.
	watchingUI bool

	// uiWatchUnsupported makes WatchFocusedAppUI refuse with
	// derrors.CodeNotSupported, as on Linux without an AT-SPI bus.
	uiWatchUnsupported bool

	// uiWatchCalls and uiStopCalls count WatchFocusedAppUI and
	// StopWatchingUI calls.
	uiWatchCalls int
	uiStopCalls  int
}

// Start implements ports.AppWatcherPort.
func (m *MockAppWatcherPort) Start() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.started = true
	m.activateCallbacksAtStart = len(m.activateCallbacks)
}

// Stop implements ports.AppWatcherPort.
func (m *MockAppWatcherPort) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.stopped = true
}

// OnActivate implements ports.AppWatcherPort.
func (m *MockAppWatcherPort) OnActivate(callback ports.AppEventCallback) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.activateCallbacks = append(m.activateCallbacks, callback)
}

// OnDeactivate implements ports.AppWatcherPort.
func (m *MockAppWatcherPort) OnDeactivate(callback ports.AppEventCallback) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.deactivateCallbacks = append(m.deactivateCallbacks, callback)
}

// OnTerminate implements ports.AppWatcherPort.
func (m *MockAppWatcherPort) OnTerminate(callback ports.AppEventCallback) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.terminateCallbacks = append(m.terminateCallbacks, callback)
}

// OnScreenParametersChanged implements ports.AppWatcherPort.
func (m *MockAppWatcherPort) OnScreenParametersChanged(callback func()) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.screenCallbacks = append(m.screenCallbacks, callback)
}

// OnMissionControlActivated implements ports.AppWatcherPort.
func (m *MockAppWatcherPort) OnMissionControlActivated(callback func()) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.mcActivated = append(m.mcActivated, callback)
}

// OnMissionControlDeactivated implements ports.AppWatcherPort.
func (m *MockAppWatcherPort) OnMissionControlDeactivated(callback func()) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.mcDeactivated = append(m.mcDeactivated, callback)
}

// SetMCDetection implements ports.AppWatcherPort.
func (m *MockAppWatcherPort) SetMCDetection(enabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.mcDetection = enabled
}

// OnFrontAppSwitch implements ports.AppWatcherPort.
func (m *MockAppWatcherPort) OnFrontAppSwitch(callback ports.AppEventCallback) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.frontAppSwitch = append(m.frontAppSwitch, callback)
}

// OnMenuTrackingChanged implements ports.AppWatcherPort.
func (m *MockAppWatcherPort) OnMenuTrackingChanged(callback func()) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.menuTracking = append(m.menuTracking, callback)
}

// OnUIChanged implements ports.AppWatcherPort.
func (m *MockAppWatcherPort) OnUIChanged(callback func()) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.uiChanged = append(m.uiChanged, callback)
}

// WatchFocusedAppUI implements ports.AppWatcherPort. After RefuseUIWatch it
// refuses the way a platform without a UI-change source does.
func (m *MockAppWatcherPort) WatchFocusedAppUI() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.uiWatchCalls++

	if m.uiWatchUnsupported {
		return derrors.New(derrors.CodeNotSupported, "mock has no UI-change source")
	}

	m.watchingUI = true

	return nil
}

// StopWatchingUI implements ports.AppWatcherPort.
func (m *MockAppWatcherPort) StopWatchingUI() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.uiStopCalls++
	m.watchingUI = false
}

// RefuseUIWatch makes WatchFocusedAppUI answer derrors.CodeNotSupported from
// now on, as a platform with no UI-change source does.
func (m *MockAppWatcherPort) RefuseUIWatch() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.uiWatchUnsupported = true
}

// UIWatchCalls reports how many times WatchFocusedAppUI was called.
func (m *MockAppWatcherPort) UIWatchCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.uiWatchCalls
}

// UIStopCalls reports how many times StopWatchingUI was called.
func (m *MockAppWatcherPort) UIStopCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.uiStopCalls
}

// WatchingUI reports whether UI changes are being reported.
func (m *MockAppWatcherPort) WatchingUI() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.watchingUI
}

// Started reports whether Start was called.
func (m *MockAppWatcherPort) Started() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.started
}

// ActivateCallbacksAtStart reports how many activate callbacks were registered
// at the moment Start was called, and false when Start has not been called.
func (m *MockAppWatcherPort) ActivateCallbacksAtStart() (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.activateCallbacksAtStart, m.started
}

// Stopped reports whether Stop was called.
func (m *MockAppWatcherPort) Stopped() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.stopped
}

// MCDetectionEnabled reports the last value passed to SetMCDetection.
func (m *MockAppWatcherPort) MCDetectionEnabled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.mcDetection
}

// EmitActivate fires every registered activate callback.
func (m *MockAppWatcherPort) EmitActivate(appName, bundleID string) {
	for _, callback := range m.snapshotAppCallbacks(func(m *MockAppWatcherPort) []ports.AppEventCallback {
		return m.activateCallbacks
	}) {
		callback(appName, bundleID)
	}
}

// EmitDeactivate fires every registered deactivate callback.
func (m *MockAppWatcherPort) EmitDeactivate(appName, bundleID string) {
	for _, callback := range m.snapshotAppCallbacks(func(m *MockAppWatcherPort) []ports.AppEventCallback {
		return m.deactivateCallbacks
	}) {
		callback(appName, bundleID)
	}
}

// EmitScreenParametersChanged fires every registered screen-change callback.
func (m *MockAppWatcherPort) EmitScreenParametersChanged() {
	m.mu.Lock()
	callbacks := append([]func(){}, m.screenCallbacks...)
	m.mu.Unlock()

	for _, callback := range callbacks {
		callback()
	}
}

// EmitMissionControlActivated fires every registered Mission Control
// activated callback.
func (m *MockAppWatcherPort) EmitMissionControlActivated() {
	m.mu.Lock()
	callbacks := append([]func(){}, m.mcActivated...)
	m.mu.Unlock()

	for _, callback := range callbacks {
		callback()
	}
}

// EmitMissionControlDeactivated fires every registered Mission Control
// deactivated callback.
func (m *MockAppWatcherPort) EmitMissionControlDeactivated() {
	m.emitVoid(func(m *MockAppWatcherPort) []func() { return m.mcDeactivated })
}

// EmitFrontAppSwitch fires every registered front-application switch
// callback.
func (m *MockAppWatcherPort) EmitFrontAppSwitch(appName, bundleID string) {
	for _, callback := range m.snapshotAppCallbacks(func(m *MockAppWatcherPort) []ports.AppEventCallback {
		return m.frontAppSwitch
	}) {
		callback(appName, bundleID)
	}
}

// EmitMenuTrackingChanged fires every registered menu tracking callback.
func (m *MockAppWatcherPort) EmitMenuTrackingChanged() {
	m.emitVoid(func(m *MockAppWatcherPort) []func() { return m.menuTracking })
}

// EmitUIChanged fires every registered UI-change callback, watched or not,
// so a test can check that a late change is ignored by its receiver.
func (m *MockAppWatcherPort) EmitUIChanged() {
	m.emitVoid(func(m *MockAppWatcherPort) []func() { return m.uiChanged })
}

func (m *MockAppWatcherPort) emitVoid(pick func(*MockAppWatcherPort) []func()) {
	m.mu.Lock()
	callbacks := append([]func(){}, pick(m)...)
	m.mu.Unlock()

	for _, callback := range callbacks {
		callback()
	}
}

func (m *MockAppWatcherPort) snapshotAppCallbacks(
	pick func(*MockAppWatcherPort) []ports.AppEventCallback,
) []ports.AppEventCallback {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]ports.AppEventCallback{}, pick(m)...)
}

// Ensure MockAppWatcherPort implements ports.AppWatcherPort.
var _ ports.AppWatcherPort = (*MockAppWatcherPort)(nil)
