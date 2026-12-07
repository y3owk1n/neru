package ports

// HotkeyID identifies one registered hotkey for later unregistration.
type HotkeyID int

// HotkeyCallback runs when a registered hotkey fires, on the platform's hotkey
// goroutine, never the event tap thread. It must not block.
type HotkeyCallback func()

// HotkeyPort registers global hotkeys, which reach Neru while another app has
// focus.
//
// No context, since registration is a synchronous native call (CGEventTap,
// XGrabKey, RegisterHotKey) that can't be canceled.
//
// Implementations report derrors.CodeHotkeyRegisterFailed when the platform
// refuses a binding. The global_hotkeys capability entry describes the
// mechanism and its caveats.
type HotkeyPort interface {
	// Register binds keyString and returns an ID for later unregistration.
	// keyString is in the canonical form produced by
	// keyvocab.CanonicalHotkeyForPlatform (e.g. "Ctrl+Shift+Space").
	Register(keyString string, callback HotkeyCallback) (HotkeyID, error)

	// Unregister releases a single hotkey. Unknown IDs are ignored.
	Unregister(hotkeyID HotkeyID)

	// UnregisterAll releases every hotkey this manager holds.
	UnregisterAll()
}

// HotkeyReleaseRegistrar is an optional HotkeyPort extension for backends that
// report key release as well as press. Optional extension rules are in
// system.go.
//
// All three managers implement it. The macOS CGEventTap sees both edges, the
// Linux evdev proxy and XGrabKey deliver releases, and the Windows manager
// polls key state since RegisterHotKey reports presses only. A hold is one
// press and one release, autorepeat fires nothing. [held_repeat] relies on
// this.
//
// Callers fall back to Register, losing only hold-to-activate.
type HotkeyReleaseRegistrar interface {
	// RegisterWithRelease binds keyString with separate press and release
	// callbacks.
	RegisterWithRelease(
		keyString string,
		pressCallback HotkeyCallback,
		releaseCallback HotkeyCallback,
	) (HotkeyID, error)
}

// HotkeyHealthReporter is an optional HotkeyPort extension for backends whose
// grabs can silently vanish.
//
// Linux implements it, since an X11 server restart or a Wayland compositor
// reload drops grabs. The sleep/resume handler and the liveness watcher probe
// it and re-register. macOS and Windows keep registrations across sleep.
//
// Callers treat a missing implementation as healthy.
type HotkeyHealthReporter interface {
	// HealthCheck reports whether the backend's hotkey grabs are still live.
	HealthCheck() bool
}
