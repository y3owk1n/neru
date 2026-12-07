package ports

// AppEventCallback receives an application lifecycle event.
//
// bundleID is the platform app identifier that per-app config keys on: a
// bundle ID on macOS, WM_CLASS (X11) or app_id (Wayland) on Linux. appName is
// for display and may be empty.
type AppEventCallback func(appName string, bundleID string)

// AppWatcherPort reports which application has focus, so per-app config and
// hotkeys follow the user between windows.
//
// Activate, Deactivate, ScreenParametersChanged, front app switches and UI
// changes come from every platform. Launch, Terminate, the Mission Control
// pair and menu tracking are macOS-only. A backend with no source for an event
// never fires it. The app_watcher capability entry has the detail.
// Registration is additive and goroutine-safe. Callbacks fire on the watcher's
// goroutine, never the event tap thread.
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
	// process, UI agents such as Notification Center and Control Center
	// included. Fires only between WatchFocusedAppUI and StopWatchingUI. On
	// Windows it also fires when another window of the same app comes to the
	// front (OnUIChanged on Linux).
	OnFrontAppSwitch(callback AppEventCallback)

	// OnMenuTrackingChanged registers a callback for any menu opening or
	// closing system-wide (menu bar, status item, Control Center, Notification
	// Center). Fires only between WatchFocusedAppUI and StopWatchingUI.
	// macOS-only. On Windows and Linux the watched app's menus arrive as
	// OnUIChanged.
	OnMenuTrackingChanged(callback func())

	// OnUIChanged registers a callback for a change in the watched app's UI,
	// such as an element appearing, a window moving or a page loading. Fires
	// only between WatchFocusedAppUI and StopWatchingUI.
	OnUIChanged(callback func())

	// WatchFocusedAppUI watches the focused app for UI changes, moving the
	// watch if focus moved. If the focused app can't be resolved the current
	// watch stays. Returns at once and registers in the background, since the
	// mode handler calls it under its lock. A change just after it returns can
	// be missed. Returns derrors.CodeNotSupported where there is no UI change
	// source.
	WatchFocusedAppUI() error

	// StopWatchingUI stops reporting UI changes. Returns at once and releases
	// in the background, so a change in flight can still arrive. No-op when
	// nothing is watched.
	StopWatchingUI()
}

// UIChangeSource reports structural changes in the app hints last scanned, for
// an app watcher with no UI change source. Linux's AT-SPI client implements it.
// WatchUI returns derrors.CodeNotSupported when it can't watch. It runs under
// the mode handler's lock, so it returns at once.
type UIChangeSource interface {
	WatchUI(onChange func()) error
	StopWatchingUI()
}
