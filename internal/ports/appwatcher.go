package ports

// AppEventCallback receives an application lifecycle event.
//
// appName is a human-readable name and bundleID is the platform application
// identifier: a bundle ID on macOS, WM_CLASS (X11) or app_id (Wayland) on
// Linux. bundleID is the value per-app configuration keys on, so it is the
// field implementations must get right. appName may be empty where the
// platform exposes no separate display name.
type AppEventCallback func(appName string, bundleID string)

// AppWatcherPort reports which application has focus, so per-app config and
// hotkeys follow the user between windows.
//
// Activate, Deactivate and ScreenParametersChanged are portable. Launch,
// Terminate, the Mission Control pair and menu tracking are macOS-only.
// Front-application switches and UI changes come from every platform. A
// backend with no source for an event never fires it, which is a degrade, not
// an error. The app_watcher capability entry has the per-platform detail.
// Registration is additive and goroutine-safe. Callbacks fire on the watcher's goroutine,
// never the event-tap thread.
type AppWatcherPort interface {
	// Start begins monitoring. Calling it twice is a no-op.
	Start()

	// Stop halts monitoring. No callbacks fire after it returns.
	Stop()

	// OnActivate registers a callback for an application gaining focus.
	OnActivate(callback AppEventCallback)

	// OnDeactivate registers a callback for an application losing focus.
	OnDeactivate(callback AppEventCallback)

	// OnTerminate registers a callback for an application exiting.
	// macOS-only. It never fires on Linux or Windows.
	OnTerminate(callback AppEventCallback)

	// OnScreenParametersChanged registers a callback for display
	// configuration changes (resolution, arrangement, monitor hotplug).
	OnScreenParametersChanged(callback func())

	// OnMissionControlActivated registers a callback for Mission Control
	// opening. macOS-only.
	OnMissionControlActivated(callback func())

	// OnMissionControlDeactivated registers a callback for Mission Control
	// closing. macOS-only.
	OnMissionControlDeactivated(callback func())

	// SetMCDetection enables or disables Mission Control detection. On
	// platforms without Mission Control this is an accepted no-op.
	SetMCDetection(enabled bool)

	// OnFrontAppSwitch registers a callback for key focus moving to another
	// process. Unlike OnActivate it also fires for UI agents such as
	// Notification Center and Control Center. It fires only between
	// WatchFocusedAppUI and StopWatchingUI. On Windows it also fires for
	// another window of the same app coming to the front, which on Linux
	// arrives as OnUIChanged.
	OnFrontAppSwitch(callback AppEventCallback)

	// OnMenuTrackingChanged registers a callback for a menu opening or
	// closing anywhere on the system: a menu bar menu, a status item menu, a
	// Control Center or Notification Center panel. It fires only between
	// WatchFocusedAppUI and StopWatchingUI. macOS-only. On Windows and Linux
	// a menu of the watched app arrives as OnUIChanged instead.
	OnMenuTrackingChanged(callback func())

	// OnUIChanged registers a callback for a change in the watched
	// application's interface, such as an element appearing, a window moving
	// or a page finishing loading. It fires only between WatchFocusedAppUI
	// and StopWatchingUI.
	OnUIChanged(callback func())

	// WatchFocusedAppUI starts reporting UI changes of the application that
	// has focus now, and moves the watch to it when focus has moved since the
	// last call. When the focused application cannot be resolved, the current
	// watch stays. It returns at once and the platform registers with the
	// application in the background, because the mode handler calls it under
	// its lock and the application answers on its own main thread. A change
	// in the moment after it returns can go unreported. On platforms without a
	// UI-change source it returns derrors.CodeNotSupported, so a caller never
	// mistakes a platform that cannot report a change for an application that
	// has not changed.
	WatchFocusedAppUI() error

	// StopWatchingUI stops reporting UI changes. Like WatchFocusedAppUI it
	// returns at once and the platform releases the watch in the background,
	// so a change already on its way can still be reported after it returns.
	// It is a no-op when nothing is watched.
	StopWatchingUI()
}

// UIChangeSource reports structural changes in the application hints last
// scanned, for an app watcher with no UI-change source of its own. Linux's
// AT-SPI client is the one implementation, because it knows which application
// a scan read. WatchUI returns derrors.CodeNotSupported when it cannot watch,
// and runs under the mode handler's lock, so it returns at once.
type UIChangeSource interface {
	WatchUI(onChange func()) error
	StopWatchingUI()
}
