// Package appwatcher monitors application lifecycle events (launch, terminate,
// activate, deactivate, screen change) and dispatches them to registered callbacks.
// On macOS it also reports front-application switches, menu tracking, and UI
// changes of the focused application, all three only while asked to watch the
// UI.
//
// The platform-specific event source is abstracted behind build-tagged dispatch
// files (platform_darwin.go / platform_linux.go / platform_windows.go, with
// platform_other.go as the no-op fallback), so this package compiles on all
// platforms. On macOS the events come from the Objective-C NSWorkspace
// observer, a Carbon front-application handler, HIToolbox menu tracking
// notifications, and an AXObserver. On Linux they come from a compositor or X11
// focus source, and on Windows from an EVENT_SYSTEM_FOREGROUND hook plus a
// hidden window's WM_DISPLAYCHANGE.
package appwatcher
