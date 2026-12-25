package appwatcher

import (
	"sync"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/ports"
)

// AppCallback is an app event handler. It aliases ports.AppEventCallback.
type AppCallback = ports.AppEventCallback

// Watcher dispatches app lifecycle and screen change events to registered
// callbacks.
type Watcher struct {
	mu                     sync.RWMutex
	launchCallbacks        []AppCallback
	terminateCallbacks     []AppCallback
	activateCallbacks      []AppCallback
	deactivateCallbacks    []AppCallback
	screenChangeCallbacks  []func()
	mcActivatedCallbacks   []func()
	mcDeactivatedCallbacks []func()
	frontSwitchCallbacks   []AppCallback
	menuTrackingCallbacks  []func()
	uiChangedCallbacks     []func()
	logger                 *zap.Logger
	mcDetection            bool
}

// NewWatcher creates a Watcher and registers it with the platform layer.
func NewWatcher(logger *zap.Logger) *Watcher {
	if logger == nil {
		logger = zap.NewNop()
	}

	watcher := &Watcher{
		logger: logger.Named("appwatcher"),
	}

	platformRegisterWatcher(watcher)

	return watcher
}

// Start starts the platform event source.
func (w *Watcher) Start() {
	w.logger.Debug("App watcher starting")
	platformStartWatcher()
}

// Stop stops the platform event source.
func (w *Watcher) Stop() {
	w.logger.Debug("App watcher stopping")
	platformStopWatcher()
}

// SetMCDetection turns Mission Control detection on or off. Off means no
// timer, window scans or callbacks.
func (w *Watcher) SetMCDetection(enabled bool) {
	w.mu.Lock()
	w.mcDetection = enabled
	w.mu.Unlock()

	platformSetMCDetection(enabled)
}

// OnLaunch registers a callback for app launches.
func (w *Watcher) OnLaunch(callback AppCallback) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.launchCallbacks = append(w.launchCallbacks, callback)
}

// OnTerminate registers a callback for app exits.
func (w *Watcher) OnTerminate(callback AppCallback) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.terminateCallbacks = append(w.terminateCallbacks, callback)
}

// OnActivate registers a callback for app activation.
func (w *Watcher) OnActivate(callback AppCallback) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.activateCallbacks = append(w.activateCallbacks, callback)
}

// OnDeactivate registers a callback for an app losing focus.
func (w *Watcher) OnDeactivate(callback AppCallback) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.deactivateCallbacks = append(w.deactivateCallbacks, callback)
}

// OnScreenParametersChanged registers a callback for display changes such as
// resolution or arrangement.
func (w *Watcher) OnScreenParametersChanged(callback func()) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.screenChangeCallbacks = append(w.screenChangeCallbacks, callback)
}

// OnMissionControlActivated registers a callback for Mission Control opening.
func (w *Watcher) OnMissionControlActivated(callback func()) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.mcActivatedCallbacks = append(w.mcActivatedCallbacks, callback)
}

// OnMissionControlDeactivated registers a callback for Mission Control
// closing.
func (w *Watcher) OnMissionControlDeactivated(callback func()) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.mcDeactivatedCallbacks = append(w.mcDeactivatedCallbacks, callback)
}

// OnFrontAppSwitch registers a callback for key focus moving to another
// process, including UI agents such as Notification Center.
func (w *Watcher) OnFrontAppSwitch(callback AppCallback) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.frontSwitchCallbacks = append(w.frontSwitchCallbacks, callback)
}

// OnMenuTrackingChanged registers a callback for a menu opening or closing
// anywhere on the system.
func (w *Watcher) OnMenuTrackingChanged(callback func()) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.menuTrackingCallbacks = append(w.menuTrackingCallbacks, callback)
}

// OnUIChanged registers a callback for UI changes in the watched app.
func (w *Watcher) OnUIChanged(callback func()) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.uiChangedCallbacks = append(w.uiChangedCallbacks, callback)
}

// WatchFocusedAppUI starts or moves the UI watch to the focused app. Returns
// derrors.CodeNotSupported where the platform has no UI change source.
func (w *Watcher) WatchFocusedAppUI() error {
	return platformWatchFocusedAppUI()
}

// StopWatchingUI stops reporting UI changes.
func (w *Watcher) StopWatchingUI() {
	platformStopWatchingUI()
}

// HandleLaunch dispatches an app launch from the platform layer.
func (w *Watcher) HandleLaunch(appName, bundleID string) {
	w.dispatchAppEvent("Application launched", appName, bundleID,
		func(w *Watcher) []AppCallback { return w.launchCallbacks })
}

// HandleTerminate dispatches an app exit from the platform layer.
func (w *Watcher) HandleTerminate(appName, bundleID string) {
	w.dispatchAppEvent("Application terminated", appName, bundleID,
		func(w *Watcher) []AppCallback { return w.terminateCallbacks })
}

// HandleActivate dispatches an app activation from the platform layer.
func (w *Watcher) HandleActivate(appName, bundleID string) {
	w.dispatchAppEvent("Application activated", appName, bundleID,
		func(w *Watcher) []AppCallback { return w.activateCallbacks })
}

// HandleDeactivate dispatches an app deactivation from the platform layer.
func (w *Watcher) HandleDeactivate(appName, bundleID string) {
	w.dispatchAppEvent("Application deactivated", appName, bundleID,
		func(w *Watcher) []AppCallback { return w.deactivateCallbacks })
}

// HandleScreenParametersChanged dispatches a display change from the platform
// layer.
func (w *Watcher) HandleScreenParametersChanged() {
	w.dispatchVoidEvent("Screen parameters changed",
		func(w *Watcher) []func() { return w.screenChangeCallbacks })
}

// HandleMissionControlActivated dispatches Mission Control opening.
func (w *Watcher) HandleMissionControlActivated() {
	w.dispatchMCEvent("Mission Control activated",
		func(w *Watcher) []func() { return w.mcActivatedCallbacks })
}

// HandleMissionControlDeactivated dispatches Mission Control closing.
func (w *Watcher) HandleMissionControlDeactivated() {
	w.dispatchMCEvent("Mission Control deactivated",
		func(w *Watcher) []func() { return w.mcDeactivatedCallbacks })
}

// HandleFrontAppSwitch dispatches a front app switch from the platform layer.
func (w *Watcher) HandleFrontAppSwitch(appName, bundleID string) {
	w.dispatchAppEvent("Front application switched", appName, bundleID,
		func(w *Watcher) []AppCallback { return w.frontSwitchCallbacks })
}

// HandleMenuTrackingChanged dispatches a menu opening or closing.
func (w *Watcher) HandleMenuTrackingChanged() {
	w.dispatchVoidEvent("Menu tracking changed",
		func(w *Watcher) []func() { return w.menuTrackingCallbacks })
}

// HandleUIChanged dispatches a UI change in the watched app. It runs on the
// platform's observer thread, so callbacks must not block. notification is
// only logged.
func (w *Watcher) HandleUIChanged(notification string) {
	w.logger.Debug("Watched application UI changed", zap.String("notification", notification))

	w.mu.RLock()
	defer w.mu.RUnlock()

	for _, callback := range w.uiChangedCallbacks {
		callback()
	}
}

func (w *Watcher) dispatchAppEvent(
	logMsg, appName, bundleID string,
	callbacks func(*Watcher) []AppCallback,
) {
	w.logger.Debug(logMsg, zap.String("bundle_id", bundleID))

	w.mu.RLock()
	defer w.mu.RUnlock()

	for _, callback := range callbacks(w) {
		callback(appName, bundleID)
	}
}

func (w *Watcher) dispatchVoidEvent(logMsg string, callbacks func(*Watcher) []func()) {
	w.logger.Debug(logMsg)

	w.mu.RLock()
	defer w.mu.RUnlock()

	for _, callback := range callbacks(w) {
		callback()
	}
}

func (w *Watcher) dispatchMCEvent(logMsg string, callbacks func(*Watcher) []func()) {
	w.mu.RLock()
	defer w.mu.RUnlock()

	if !w.mcDetection {
		return
	}

	w.logger.Debug(logMsg)

	for _, callback := range callbacks(w) {
		callback()
	}
}

var _ ports.AppWatcherPort = (*Watcher)(nil)
