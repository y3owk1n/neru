package ports

import "context"

// EventTapPort captures keyboard events.
type EventTapPort interface {
	// Enable starts capturing keyboard events.
	Enable(ctx context.Context) error

	// Disable stops capturing keyboard events.
	Disable(ctx context.Context) error

	// IsEnabled returns true if event capture is active.
	IsEnabled() bool

	// SetHandler sets the function to call when a key is pressed.
	SetHandler(handler func(key string))

	// SetHotkeys configures which hotkeys the event tap should monitor.
	SetHotkeys(hotkeys []string)

	// SetModifierPassthrough sets whether unbound Cmd/Ctrl/Alt shortcuts pass
	// through to the OS, plus a blacklist of shortcuts Neru still consumes.
	SetModifierPassthrough(enabled bool, blacklist []string)

	// SetInterceptedModifierKeys sets which modifier shortcuts the active mode
	// still consumes while modifier passthrough is on.
	SetInterceptedModifierKeys(keys []string)

	// SetPassthroughCallback registers a function called when a modifier
	// shortcut passes through to the OS. Pass nil to clear.
	SetPassthroughCallback(cb func())

	// SetStickyModifierToggle turns sticky modifier detection on or off. When
	// on, modifier events reach the handler as "__modifier_<name>_down/up".
	SetStickyModifierToggle(enabled bool)

	// SetKeyboardLayout sets the reference layout for key translation. Returns
	// false when an explicit layout ID can't be resolved.
	SetKeyboardLayout(layoutID string) bool

	// PostModifierEvent simulates a physical modifier key press or release.
	// modifier must be one of "cmd", "shift", "alt", "ctrl".
	PostModifierEvent(modifier string, isDown bool)

	// Destroy cleans up the event tap resources.
	Destroy()
}

// IPCPort is the IPC server and client.
type IPCPort interface {
	// Start starts the IPC server.
	Start(ctx context.Context) error

	// Stop stops the IPC server.
	Stop(ctx context.Context) error

	// Send sends a command to the IPC server.
	Send(ctx context.Context, command any) (any, error)

	// IsRunning returns true if the IPC server is running.
	IsRunning() bool
}

// EventTapLivenessChecker is an optional EventTapPort extension for platforms
// that can disable a tap unasked. macOS does, on a slow callback and some user
// input, and its notice can be missed.
//
// Optional extension rules are in system.go. Callers treat a missing
// implementation as a live tap.
type EventTapLivenessChecker interface {
	// CheckLiveness re-enables, without waiting, any tap that is off but
	// wanted on, and reports what the previous check found.
	CheckLiveness() TapLiveness
}

// TapLiveness is what an EventTapLivenessChecker reports.
type TapLiveness struct {
	// Reenabled counts the times a tap was turned back on since launch.
	Reenabled int
	// Stuck reports a tap that stayed off after being turned back on.
	Stuck bool
	// PermissionReturns counts the times the taps came back because a lost
	// permission returned, including a loss and return between two permission
	// checks.
	PermissionReturns int
}

// KeyboardLayoutReporter is an optional EventTapPort extension listing the
// available layouts, spelled as general.kb_layout_to_use takes them, and the
// reference one. neru doctor prints them so a user can copy one.
type KeyboardLayoutReporter interface {
	KeyboardLayouts() KeyboardLayouts
}

// KeyboardLayouts is what a KeyboardLayoutReporter reports.
type KeyboardLayouts struct {
	Names []string
	// Reference is the layout keys are named in, or "" for the active layout.
	Reference string
	// Unmatched is true when general.kb_layout_to_use is set to a layout the
	// platform can't find. The platform decides, since it accepts more than it
	// lists (macOS also takes localized names).
	Unmatched bool
}
