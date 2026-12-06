package ports

import "context"

// EventTapPort is the interface for capturing keyboard events.
// Implementations handle platform-specific event monitoring.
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

	// SetModifierPassthrough configures whether unbound Cmd/Ctrl/Alt shortcuts
	// should pass through to macOS, plus an optional blacklist of shortcuts to
	// keep consumed by Neru even when they are otherwise unbound.
	SetModifierPassthrough(enabled bool, blacklist []string)

	// SetInterceptedModifierKeys configures which modifier shortcuts the active
	// mode still wants Neru to consume while modifier passthrough is enabled.
	SetInterceptedModifierKeys(keys []string)

	// SetPassthroughCallback registers a function invoked when a modifier
	// shortcut passes through to macOS. Pass nil to clear.
	SetPassthroughCallback(cb func())

	// SetStickyModifierToggle enables or disables sticky modifier toggle detection.
	// When enabled, modifier key events are detected and callback is invoked with
	// "__modifier_<name>_down/up" strings for sticky modifier toggling.
	SetStickyModifierToggle(enabled bool)

	// SetKeyboardLayout configures the reference keyboard layout used for key translation.
	// Returns false when an explicit layout ID is provided but cannot be resolved.
	SetKeyboardLayout(layoutID string) bool

	// PostModifierEvent simulates a physical modifier key press or release.
	// modifier must be one of "cmd", "shift", "alt", "ctrl".
	PostModifierEvent(modifier string, isDown bool)

	// Destroy cleans up the event tap resources.
	Destroy()
}

// IPCPort is the interface for inter-process communication.
// Implementations handle the IPC server and client functionality.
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
// that can turn a tap off without Neru asking. macOS does, on a slow callback
// and on some user input, and announces it with a notice a tap can miss.
//
// The rules for optional extensions are in system.go and apply here too.
// Callers must treat a missing implementation as a live tap.
type EventTapLivenessChecker interface {
	// CheckLiveness turns back on, without waiting, any tap that is off while
	// Neru wants it on, and reports what the previous check found.
	CheckLiveness() TapLiveness
}

// TapLiveness is what an EventTapLivenessChecker reports.
type TapLiveness struct {
	// Reenabled counts the times a tap was turned back on since launch.
	Reenabled int
	// Stuck reports a tap that stayed off after being turned back on.
	Stuck bool
	// PermissionReturns counts the times the taps went back on because a lost
	// permission returned. It counts a loss and return that happened between
	// two permission checks, which neither check sees.
	PermissionReturns int
}

// KeyboardLayoutReporter is an optional EventTapPort extension: the keyboard
// layouts the tap names keys against, spelled as general.kb_layout_to_use
// takes them, and the one it names keys in. neru doctor lists them so a user
// can copy the one to force.
type KeyboardLayoutReporter interface {
	KeyboardLayouts() KeyboardLayouts
}

// KeyboardLayouts is what a KeyboardLayoutReporter reports.
type KeyboardLayouts struct {
	Names []string
	// Reference is the layout keys are named in, or "" when that is whichever
	// layout is active.
	Reference string
	// Unmatched is true when general.kb_layout_to_use names a layout the
	// platform could not find. The platform decides, because it accepts more
	// than the names it lists. macOS also takes a layout's localized name.
	Unmatched bool
}
