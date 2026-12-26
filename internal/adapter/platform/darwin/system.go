//go:build darwin

package darwin

import (
	"context"
	"image"
	"os"
	"path/filepath"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// SystemAdapter implements ports.SystemPort for macOS.
type SystemAdapter struct{}

// NewSystemAdapter creates a new SystemAdapter.
func NewSystemAdapter() *SystemAdapter {
	return &SystemAdapter{}
}

// PlatformLabel returns "darwin".
func (s *SystemAdapter) PlatformLabel() string { return "darwin" }

// Health checks the health of the macOS system adapter.
func (s *SystemAdapter) Health(ctx context.Context) error {
	return nil
}

// Capabilities returns the supported macOS capabilities.
func (s *SystemAdapter) Capabilities() ports.PlatformCapabilities {
	return ports.DarwinCapabilities()
}

// ConfigDir returns the macOS-specific configuration directory.
func (s *SystemAdapter) ConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, "Library", "Application Support", "neru"), nil
}

// UserDataDir returns the macOS-specific user data directory.
func (s *SystemAdapter) UserDataDir() (string, error) {
	return s.ConfigDir()
}

// LogDir returns the macOS-specific log directory.
func (s *SystemAdapter) LogDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, "Library", "Logs", "neru"), nil
}

// FocusedApplicationPID returns the PID of the currently focused application on macOS.
func (s *SystemAdapter) FocusedApplicationPID(ctx context.Context) (int, error) {
	return FocusedApplicationPID()
}

// ApplicationNameByPID returns the name of the application with the given PID on macOS.
func (s *SystemAdapter) ApplicationNameByPID(ctx context.Context, pid int) (string, error) {
	return ApplicationNameByPID(pid)
}

// ApplicationBundleIDByPID returns the bundle ID of the application with the given PID on macOS.
func (s *SystemAdapter) ApplicationBundleIDByPID(ctx context.Context, pid int) (string, error) {
	return ApplicationBundleIDByPID(pid)
}

// ScreenBounds returns the bounds of the active screen on macOS.
func (s *SystemAdapter) ScreenBounds(ctx context.Context) (image.Rectangle, error) {
	return ActiveScreenBounds(), nil
}

// ScreenScale is 1 on macOS, since screen bounds are already in points.
func (s *SystemAdapter) ScreenScale(ctx context.Context, bounds image.Rectangle) (float64, error) {
	return 1, nil
}

// Screens returns every connected screen on macOS, in NSScreen order.
func (s *SystemAdapter) Screens(ctx context.Context) ([]ports.Screen, error) {
	return Screens(), nil
}

// FocusedWindowBounds returns the bounds of the currently focused window on macOS.
func (s *SystemAdapter) FocusedWindowBounds(
	ctx context.Context,
) (image.Rectangle, bool, error) {
	bounds, found := FocusedWindowBounds()

	return bounds, found, nil
}

// MoveCursorToPoint moves the mouse cursor to the specified point on macOS.
func (s *SystemAdapter) MoveCursorToPoint(
	ctx context.Context,
	point image.Point,
	bypassSmooth bool,
) error {
	MoveMouse(point, bypassSmooth)

	return nil
}

// MoveCursorBy animates a relative move when smooth_cursor.move_mouse_enabled
// is on. Returns false when off, and the caller warps with CursorPosition and
// MoveCursorToPoint.
func (s *SystemAdapter) MoveCursorBy(
	ctx context.Context,
	delta image.Point,
) (bool, error) {
	return MoveMouseRelativeSmooth(delta), nil
}

// MoveCursorInstantly posts one cursor move without animating or waiting
// (ports.InstantCursorMover).
func (s *SystemAdapter) MoveCursorInstantly(ctx context.Context, point image.Point) error {
	PostMouseMove(point)

	return nil
}

// WaitForCursorIdle blocks until any in-flight cursor movement animation finishes.
func (s *SystemAdapter) WaitForCursorIdle(ctx context.Context) error {
	return cursorAnimator.Wait(ctx)
}

// CursorPosition returns the current cursor position on macOS. Mid-animation it
// returns the live position, which the mode indicator wants. Actions call
// SettleCursor first.
func (s *SystemAdapter) CursorPosition(ctx context.Context) (image.Point, error) {
	return CursorPosition(), nil
}

// SettleCursor stops any cursor animation and warps to its endpoint. Actions
// call it before reading the cursor, so a click right after an animated move
// goes where the user aimed without waiting the animation out.
func (s *SystemAdapter) SettleCursor(ctx context.Context) error {
	cursorAnimator.Settle()

	return nil
}

// HideSystemCursor hides the system cursor.
func (s *SystemAdapter) HideSystemCursor() { HideSystemCursor() }

// ShowSystemCursor shows the system cursor.
func (s *SystemAdapter) ShowSystemCursor() { ShowSystemCursor() }

// RehideSystemCursor hides the cursor again after the system revealed it.
func (s *SystemAdapter) RehideSystemCursor() { RehideSystemCursor() }

// IsDarkMode returns true if macOS Dark Mode is currently active.
func (s *SystemAdapter) IsDarkMode() bool {
	return IsDarkMode()
}

// CheckPermissions verifies accessibility permissions on macOS.
func (s *SystemAdapter) CheckPermissions(ctx context.Context) error {
	if !CheckAccessibilityPermissions() {
		return derrors.New(
			derrors.CodeAccessibilityDenied,
			"accessibility permissions not granted, enable them in System Settings > Privacy & Security > Accessibility, or System & App Protection Override on macOS 27.3, where Choose Apps is not enough",
		)
	}

	return nil
}

// IsSecureInputEnabled returns true if macOS secure input mode is currently active.
func (s *SystemAdapter) IsSecureInputEnabled() bool {
	return IsSecureInputEnabled()
}

// ShowSecureInputNotification displays a macOS notification about active secure input.
func (s *SystemAdapter) ShowSecureInputNotification() {
	ShowSecureInputNotification()
}

// ShowConfigError shows the config alert for a failed reload.
func (s *SystemAdapter) ShowConfigError(_ context.Context, errorMessage, configPath string) error {
	ShowConfigValidationError(errorMessage, configPath, true)

	return nil
}

// ShowNotification displays a banner notification on macOS. Fire and forget,
// so it always returns nil.
func (s *SystemAdapter) ShowNotification(_ context.Context, title, message string) error {
	ShowNotification(title, message)

	return nil
}

// CheckScreenCapturePermission reports whether macOS screen recording is
// permitted, without prompting.
func (s *SystemAdapter) CheckScreenCapturePermission(_ context.Context) bool {
	return CheckScreenCapturePermissions()
}

// RequestScreenCapturePermission shows the macOS screen recording guidance and
// reports the user's choice.
func (s *SystemAdapter) RequestScreenCapturePermission(
	_ context.Context,
) ports.ScreenCaptureConsent {
	switch ShowScreenCapturePermissionAlert() {
	case screenCaptureAlertQuit:
		return ports.ScreenCaptureQuit
	case screenCaptureAlertCancel:
		return ports.ScreenCaptureCanceled
	default:
		return ports.ScreenCaptureGranted
	}
}

// Ensure SystemAdapter implements ports.SystemPort.
var _ ports.SystemPort = (*SystemAdapter)(nil)

// SystemAdapter animates relative moves when smooth cursor is on.
var _ ports.RelativeCursorMover = (*SystemAdapter)(nil)

// SystemAdapter posts single moves without waiting for the held-key glide.
var _ ports.InstantCursorMover = (*SystemAdapter)(nil)

// SystemAdapter finishes cursor animations before position-dependent actions.
var _ ports.CursorSettler = (*SystemAdapter)(nil)

// SystemAdapter can hide the system cursor.
var _ ports.SystemCursorHider = (*SystemAdapter)(nil)
