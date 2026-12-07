// Package hotkeys registers global keyboard shortcuts.
//
// Each platform subpackage's Manager implements ports.HotkeyPort directly.
// This package holds the shared aliases and a build-tagged factory. macOS
// uses one shared CGEventTap, Linux X11 key grabs or the evdev proxy, and
// Windows RegisterHotKey via internal/adapter/platform/windows.
package hotkeys
