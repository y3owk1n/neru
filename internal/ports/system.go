package ports

import (
	"context"
	"fmt"
	"image"
	"strconv"
	"strings"
)

// ScreenCaptureConsent is the user's answer to the screen-recording permission
// prompt.
type ScreenCaptureConsent int

const (
	// ScreenCaptureGranted means recording is permitted and the caller may proceed.
	ScreenCaptureGranted ScreenCaptureConsent = iota
	// ScreenCaptureCanceled means the user declined. The caller should abandon
	// the operation but keep running.
	ScreenCaptureCanceled
	// ScreenCaptureQuit means the user asked to quit Neru entirely.
	ScreenCaptureQuit
)

// SystemPort is the platform system contract: health, capabilities, standard
// directories, process info, screen and cursor operations, permission gates,
// theme and secure input detection. Consumers take the whole port. Optional
// extensions (RelativeCursorMover, CursorSynchronizer, SystemCursorHider) are
// reached by type assertion.
type SystemPort interface {
	// Health returns nil if the component is healthy, or an error if it is not.
	Health(ctx context.Context) error

	// Capabilities exposes runtime capability information.
	Capabilities() PlatformCapabilities

	// ConfigDir returns the platform-specific directory for configuration files.
	ConfigDir() (string, error)

	// UserDataDir returns the platform-specific directory for user data files.
	UserDataDir() (string, error)

	// LogDir returns the platform-specific directory for log files.
	LogDir() (string, error)

	// FocusedApplicationPID returns the PID of the currently focused application.
	FocusedApplicationPID(ctx context.Context) (int, error)

	// ApplicationNameByPID returns the name of the application with the given PID.
	ApplicationNameByPID(ctx context.Context, pid int) (string, error)

	// ApplicationBundleIDByPID returns the bundle ID (or equivalent) of the app with the given PID.
	ApplicationBundleIDByPID(ctx context.Context, pid int) (string, error)

	// ScreenBounds returns the bounds of the active screen: the one holding the
	// cursor, else the nearest (ScreenAt).
	ScreenBounds(ctx context.Context) (image.Rectangle, error)

	// ScreenScale returns how many pixels of bounds, as ScreenBounds reports
	// them, make one apparent unit: 1.5 on a Windows monitor at 150%, the
	// Xft.dpi factor on X11, 1 on macOS and Wayland (already logical). Callers
	// size perceived things (grid cells) in apparent units and multiply. Empty
	// bounds mean the screen under the cursor. A platform that can't read it
	// returns CodeNotSupported, treated as 1.
	ScreenScale(ctx context.Context, bounds image.Rectangle) (float64, error)

	// Screens returns every connected screen with name and bounds, in
	// enumeration order, named by NameScreens. Nil or empty when no screens
	// are detected.
	Screens(ctx context.Context) ([]Screen, error)

	// FocusedWindowBounds returns the focused window's bounds and true, or a
	// zero rectangle and false when nothing is focused (the desktop, say).
	//
	// A platform that can't tell at all, such as a Wayland compositor that
	// hides window geometry, returns CodeNotSupported. Any other error means
	// the source failed this time (compositor IPC refused or timed out). Both
	// differ from false, so a caller falling back to the whole screen knows it
	// is guessing.
	FocusedWindowBounds(ctx context.Context) (image.Rectangle, bool, error)

	// MoveCursorToPoint moves the cursor to point. bypassSmooth skips smooth
	// cursor animation.
	MoveCursorToPoint(ctx context.Context, point image.Point, bypassSmooth bool) error

	// WaitForCursorIdle blocks until any in-flight cursor movement is done.
	// Implementations that don't animate may return at once.
	WaitForCursorIdle(ctx context.Context) error

	// CursorPosition returns the current cursor position.
	CursorPosition(ctx context.Context) (image.Point, error)

	// CheckPermissions verifies that accessibility permissions are granted.
	CheckPermissions(ctx context.Context) error

	// CheckScreenCapturePermission reports whether screen recording is
	// permitted, without prompting.
	//
	// Only the vision hint strategy needs it. macOS gates capture behind TCC,
	// KDE Plasma behind the xdg-desktop-portal ScreenCast grant. X11, wlroots
	// and Windows have no gate and return true.
	CheckScreenCapturePermission(ctx context.Context) bool

	// RequestScreenCapturePermission shows the platform's guidance for
	// granting screen recording and reports what the user chose.
	//
	// Blocks on a modal dialog, so callers must not hold a lock across it.
	// Platforms with no gate return ScreenCaptureGranted without showing
	// anything.
	//
	// The only place a gated backend may show a consent prompt, since here
	// the caller is off its lock with a human-sized timeout.
	//
	// After ScreenCaptureGranted, CheckScreenCapturePermission must report
	// true. Callers retry on Granted, so a false grant re-prompts forever.
	RequestScreenCapturePermission(ctx context.Context) ScreenCaptureConsent

	// IsDarkMode returns true if the platform's dark mode is currently active.
	IsDarkMode() bool

	// IsSecureInputEnabled returns true if secure input is active (a password
	// field is focused, say). Always false off macOS.
	IsSecureInputEnabled() bool

	// ShowSecureInputNotification tells the user secure input blocked mode
	// activation. No-op off macOS.
	ShowSecureInputNotification()

	// PlatformLabel returns a readable platform label for startup notices and
	// diagnostics, cached at construction with no I/O or probes. Examples:
	// "darwin", "windows", "linux/x11", "linux/wayland-kde".
	PlatformLabel() string

	// ShowConfigError tells the user a config reload failed, worded by
	// configalert. It may block until dismissed.
	ShowConfigError(ctx context.Context, errorMessage, configPath string) error

	// ShowNotification displays a toast or banner. Returns an error when it
	// can't be delivered, such as a Linux session with no notification daemon.
	// Platforms with no notification path report CodeNotSupported. Nil means
	// the platform accepted it, and delivery may still be async.
	ShowNotification(ctx context.Context, title, message string) error
}

// RelativeCursorMover is an optional SystemPort extension that moves the
// cursor by a delta natively, with no read and warp round trip.
//
// Optional extensions are declared beside their port, opted into by
// implementing them, and reached by type assertion. Callers always need a
// fallback. See docs/contributing/porting.md ("The three tiers").
//
// Linux implements it, since Wayland has no authoritative cursor query and
// warping to position plus delta compounds cache error. darwin and Linux also
// animate relative moves under smooth cursor (in delta space on wlroots). Fall
// back to CursorPosition and MoveCursorToPoint when missing or not handled.
type RelativeCursorMover interface {
	// MoveCursorBy moves the cursor by delta. handled is false when the
	// backend can't or is configured not to, and the caller falls back.
	MoveCursorBy(ctx context.Context, delta image.Point) (handled bool, err error)
}

// CursorSettler is an optional SystemPort extension for platforms that
// animate the cursor asynchronously. SettleCursor jumps any animation to its
// endpoint, so an action fired mid-animation goes where the user aimed.
//
// Call it before reading the cursor for an action's target. Plain observers
// (indicator followers, pollers) skip it so animations aren't cut short. A
// missing implementation means already settled.
type CursorSettler interface {
	// SettleCursor finishes any in-flight cursor animation immediately.
	SettleCursor(ctx context.Context) error
}

// CursorSynchronizer is an optional SystemPort extension for platforms that
// cache the cursor position client-side, where it can drift.
//
// Linux implements it, since a Wayland client can't query the pointer and a
// physical mouse move invalidates the cache. Modes call it before activation
// so the first cursor follow starts from the right place.
//
// Callers treat a missing implementation as in sync, never as an error.
type CursorSynchronizer interface {
	// SyncCursorPosition refreshes the adapter's cached cursor position from
	// the platform's authoritative source.
	SyncCursorPosition(ctx context.Context) error
}

// InstantCursorMover is an optional SystemPort extension for platforms whose
// MoveCursorToPoint waits for the window server. MoveCursorInstantly posts one
// absolute move (a drag while a button is held) and returns at once, for a
// 10 ms motion loop. It cancels any animation in flight. Fall back to
// MoveCursorToPoint with bypassSmooth.
type InstantCursorMover interface {
	// MoveCursorInstantly posts one cursor move without animating or waiting.
	MoveCursorInstantly(ctx context.Context, point image.Point) error
}

// Screen is one connected display: its user-facing name and its bounds in
// global top-left coordinates.
type Screen struct {
	Name   string
	Bounds image.Rectangle
}

// NameScreens gives each screen a name no other has. A nameless screen becomes
// "monitor-N", N its 1-based place in the list. Screens sharing a name get a
// suffix such as "(2)": tag(i) for screens[i], or the 1-based count among that
// name when tag is nil or returns "". Every adapter's Screens applies it.
func NameScreens(screens []Screen, tag func(index int) string) []Screen {
	named := make([]Screen, len(screens))
	shared := make(map[string]int, len(screens))

	for index, screen := range screens {
		if screen.Name == "" {
			screen.Name = fmt.Sprintf("monitor-%d", index+1)
		}

		named[index] = screen
		shared[strings.ToLower(screen.Name)]++
	}

	count := make(map[string]int, len(shared))

	for index, screen := range named {
		key := strings.ToLower(screen.Name)
		if shared[key] == 1 {
			continue
		}

		count[key]++

		suffix := ""
		if tag != nil {
			suffix = tag(index)
		}

		if suffix == "" {
			suffix = strconv.Itoa(count[key])
		}

		// Count past a suffixed name another screen already has.
		for shared[strings.ToLower(screen.Name+" ("+suffix+")")] > 0 {
			count[key]++
			suffix = strconv.Itoa(count[key])
		}

		named[index].Name = screen.Name + " (" + suffix + ")"
		shared[strings.ToLower(named[index].Name)]++
	}

	return named
}

// ScreenAt returns the screen holding point, else the nearest one, so a cursor
// in a gap between monitors still has a screen. False with no screens.
func ScreenAt(screens []Screen, point image.Point) (Screen, bool) {
	var (
		nearest  Screen
		distance = -1
	)

	for _, screen := range screens {
		if point.In(screen.Bounds) {
			return screen, true
		}

		dx := max(screen.Bounds.Min.X-point.X, point.X-(screen.Bounds.Max.X-1), 0)
		dy := max(screen.Bounds.Min.Y-point.Y, point.Y-(screen.Bounds.Max.Y-1), 0)

		if squared := dx*dx + dy*dy; distance < 0 || squared < distance {
			nearest, distance = screen, squared
		}
	}

	return nearest, distance >= 0
}

// ScreenByName finds the screen whose name matches, case-insensitively.
// NameScreens makes names unique, so at most one matches.
func ScreenByName(screens []Screen, name string) (Screen, bool) {
	for _, screen := range screens {
		if strings.EqualFold(screen.Name, name) {
			return screen, true
		}
	}

	return Screen{}, false
}

// ScreenNames lists the screens' names, in order, for error messages.
func ScreenNames(screens []Screen) []string {
	names := make([]string, len(screens))
	for idx, screen := range screens {
		names[idx] = screen.Name
	}

	return names
}

// SystemCursorHider is an optional SystemPort extension for hiding the system
// cursor. darwin implements it. Elsewhere hide_cursor and show_cursor report
// CodeNotSupported.
type SystemCursorHider interface {
	// HideSystemCursor hides the system cursor.
	HideSystemCursor()
	// ShowSystemCursor shows the system cursor again.
	ShowSystemCursor()
	// RehideSystemCursor hides the cursor again after the system showed it
	// (a context menu, Mission Control). The hide count stays where
	// HideSystemCursor left it.
	RehideSystemCursor()
}
