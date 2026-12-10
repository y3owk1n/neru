//go:build windows

// SystemAdapter: the ports.SystemPort implementation for Windows.
// The package comment lives in doc.go.

//nolint:godox // TODO comments are intentional contributor guidance for unimplemented stubs.
package windows

import (
	"context"
	"image"
	"os"
	"path/filepath"

	"github.com/y3owk1n/neru/internal/adapter/platform/cursoranim"
	wintray "github.com/y3owk1n/neru/internal/adapter/systray/windows"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/geometry"
	"github.com/y3owk1n/neru/internal/ports"
)

// SystemAdapter implements ports.SystemPort for Windows.
type SystemAdapter struct {
	cursorAnimator *cursoranim.Animator
}

// NewSystemAdapter creates a new SystemAdapter.
func NewSystemAdapter() *SystemAdapter {
	adapter := &SystemAdapter{}
	adapter.cursorAnimator = cursoranim.New(
		adapter.currentCursorPosition,
		// dragStepTo so an animated move with a button held moves as a drag.
		dragStepTo,
	)

	return adapter
}

// PlatformLabel returns "windows".
func (s *SystemAdapter) PlatformLabel() string { return "windows" }

// Health checks the health of the Windows system adapter.
func (s *SystemAdapter) Health(ctx context.Context) error {
	return nil
}

// Capabilities returns the current Windows capability surface. Notifications
// are tray balloon tips, so once the tray loop starts that row follows whether
// the shell holds the icon. Before that the static preset applies.
func (s *SystemAdapter) Capabilities() ports.PlatformCapabilities {
	capabilities := ports.WindowsCapabilities()

	started, shown := wintray.TrayState()
	if started && !shown {
		capabilities.Notifications = ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: wintray.NoTrayIconDetail(),
		}
	}

	return capabilities
}

// ConfigDir returns the Windows-specific configuration directory.
func (s *SystemAdapter) ConfigDir() (string, error) {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}

		appData = filepath.Join(home, "AppData", "Roaming")
	}

	return filepath.Join(appData, "neru"), nil
}

// UserDataDir returns the Windows-specific user data directory.
func (s *SystemAdapter) UserDataDir() (string, error) {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}

		localAppData = filepath.Join(home, "AppData", "Local")
	}

	return filepath.Join(localAppData, "neru"), nil
}

// LogDir returns the Windows-specific log directory.
func (s *SystemAdapter) LogDir() (string, error) {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}

		localAppData = filepath.Join(home, "AppData", "Local")
	}

	return filepath.Join(localAppData, "neru", "log"), nil
}

// FocusedApplicationIdentity returns the foreground app executable path and PID.
func FocusedApplicationIdentity() (string, int, error) {
	pid, err := focusedApplicationPID()
	if err != nil {
		return "", 0, err
	}

	bundleID, err := applicationBundleIDByPID(pid)
	if err != nil {
		return "", pid, err
	}

	return bundleID, pid, nil
}

// FocusedApplicationPID returns the PID of the currently focused application on Windows.
func (s *SystemAdapter) FocusedApplicationPID(ctx context.Context) (int, error) {
	err := ctx.Err()
	if err != nil {
		return 0, err
	}

	return focusedApplicationPID()
}

// ApplicationNameByPID returns the name of the application with the given PID on Windows.
func (s *SystemAdapter) ApplicationNameByPID(ctx context.Context, pid int) (string, error) {
	err := ctx.Err()
	if err != nil {
		return "", err
	}

	return applicationNameByPID(pid)
}

// ApplicationBundleIDByPID returns the executable path for the given PID on Windows.
func (s *SystemAdapter) ApplicationBundleIDByPID(ctx context.Context, pid int) (string, error) {
	err := ctx.Err()
	if err != nil {
		return "", err
	}

	return applicationBundleIDByPID(pid)
}

// ScreenBounds returns the bounds of the active screen on Windows.
func (s *SystemAdapter) ScreenBounds(ctx context.Context) (image.Rectangle, error) {
	err := ctx.Err()
	if err != nil {
		return image.Rectangle{}, err
	}

	return activeScreenBounds()
}

// ScreenScale returns the DPI scale of the monitor under bounds, or under the
// cursor when bounds are empty. The process is per-monitor DPI aware, so
// bounds are physical pixels.
func (s *SystemAdapter) ScreenScale(ctx context.Context, bounds image.Rectangle) (float64, error) {
	err := ctx.Err()
	if err != nil {
		return 0, err
	}

	if bounds.Empty() {
		cursor, cursorErr := cursorPosition()
		if cursorErr != nil {
			return 0, derrors.Wrap(cursorErr, derrors.CodeActionFailed, "failed to read the cursor")
		}

		return DPIScaleAt(cursor), nil
	}

	return DPIScaleAt(rectCenter(bounds)), nil
}

// Screens returns every connected screen on Windows, in EnumDisplayMonitors
// order.
func (s *SystemAdapter) Screens(ctx context.Context) ([]ports.Screen, error) {
	err := ctx.Err()
	if err != nil {
		return nil, err
	}

	return screens()
}

// FocusedWindowBounds returns the bounds of the currently focused window on Windows.
func (s *SystemAdapter) FocusedWindowBounds(
	ctx context.Context,
) (image.Rectangle, bool, error) {
	err := ctx.Err()
	if err != nil {
		return image.Rectangle{}, false, err
	}

	return focusedWindowBounds()
}

// MoveCursorToPoint moves the cursor to point. With
// smooth_cursor.move_mouse_enabled and no bypass it animates, so callers that
// need it settled call WaitForCursorIdle. Otherwise it warps.
func (s *SystemAdapter) MoveCursorToPoint(
	ctx context.Context,
	point image.Point,
	bypassSmooth bool,
) error {
	err := ctx.Err()
	if err != nil {
		return err
	}

	anim, ok := currentAnimation()
	if ok && anim.Cursor.MoveMouseEnabled && !bypassSmooth {
		// duration_per_pixel is per point, as on macOS.
		s.cursorAnimator.AnimateTo(
			point,
			anim.Cursor.Steps,
			anim.Cursor.MaxDuration,
			anim.Cursor.DurationPerPixel/DPIScaleAt(point),
		)

		return nil
	}

	// Stop first. It drains the animator's injection mutex, so no stale step
	// can land after this warp.
	s.cursorAnimator.Stop()

	return moveCursorTo(point)
}

// MoveCursorInstantly moves the cursor in one step and returns at once
// (ports.InstantCursorMover). With a button held it posts one drag step, not
// a drag glide, since the held-key glide calls it every tick. It stops the
// animator first so no stale step moves the cursor after this one.
func (s *SystemAdapter) MoveCursorInstantly(ctx context.Context, point image.Point) error {
	err := ctx.Err()
	if err != nil {
		return err
	}

	s.cursorAnimator.Stop()

	return dragStepTo(point)
}

// MoveCursorBy applies a relative cursor move. With
// smooth_cursor.move_mouse_enabled the delta extends the animator's pending
// endpoint, clamped to the active screen, over
// smooth_cursor.relative_movement_duration, like macOS. Otherwise it returns
// handled == false and the caller warps.
func (s *SystemAdapter) MoveCursorBy(
	ctx context.Context,
	delta image.Point,
) (bool, error) {
	anim, ok := currentAnimation()
	if !ok || !anim.Cursor.MoveMouseEnabled {
		return false, nil
	}

	// No bounds to clamp to. The caller's fallback clamps in the service layer.
	bounds, err := s.ScreenBounds(ctx)
	if err == nil {
		s.cursorAnimator.AnimateRelativeBy(
			delta,
			func(point image.Point) image.Point {
				return image.Point{
					X: geometry.ClampInt(point.X, bounds.Min.X, max(bounds.Max.X-1, bounds.Min.X)),
					Y: geometry.ClampInt(point.Y, bounds.Min.Y, max(bounds.Max.Y-1, bounds.Min.Y)),
				}
			},
			anim.Cursor.Steps,
			anim.Cursor.RelativeMovementDuration,
		)

		return true, nil
	}

	return false, nil
}

// WaitForCursorIdle blocks until any running cursor animation ends or ctx is
// canceled.
func (s *SystemAdapter) WaitForCursorIdle(ctx context.Context) error {
	return s.cursorAnimator.Wait(ctx)
}

// SettleCursor stops any running cursor animation and warps to its endpoint.
// Actions call it before reading the cursor so they act where the user aimed.
func (s *SystemAdapter) SettleCursor(ctx context.Context) error {
	s.cursorAnimator.Settle()

	return nil
}

// CursorPosition returns the current cursor position on Windows.
func (s *SystemAdapter) CursorPosition(ctx context.Context) (image.Point, error) {
	err := ctx.Err()
	if err != nil {
		return image.Point{}, err
	}

	return cursorPosition()
}

// IsDarkMode returns true if Windows app dark mode is currently active.
func (s *SystemAdapter) IsDarkMode() bool {
	return AppsUseDarkTheme()
}

// CheckPermissions verifies accessibility permissions on Windows.
// TODO(windows): Windows UI Automation does not require explicit permission grants.
func (s *SystemAdapter) CheckPermissions(ctx context.Context) error {
	return nil
}

// IsSecureInputEnabled returns false on Windows, because secure input is a macOS-only concept.
func (s *SystemAdapter) IsSecureInputEnabled() bool {
	return false
}

// ShowSecureInputNotification is a no-op on Windows, because secure input is a macOS-only concept.
func (s *SystemAdapter) ShowSecureInputNotification() {}

// ShowConfigError shows the config alert for a failed reload in a message box.
func (s *SystemAdapter) ShowConfigError(_ context.Context, errorMessage, configPath string) error {
	ShowConfigValidationErrorAlert(errorMessage, configPath, true)

	return nil
}

// ShowNotification shows a tray balloon tip, which Windows 10 and 11 render as
// a toast. With systray.enabled off it returns CodeNotSupported.
func (s *SystemAdapter) ShowNotification(_ context.Context, title, message string) error {
	return wintray.ShowBalloon(title, message)
}

// CheckScreenCapturePermission reports true, because Windows does not gate screen capture
// behind a permission.
func (s *SystemAdapter) CheckScreenCapturePermission(_ context.Context) bool {
	return true
}

// RequestScreenCapturePermission reports granted without prompting, because Windows has no
// screen-recording permission to request.
func (s *SystemAdapter) RequestScreenCapturePermission(
	_ context.Context,
) ports.ScreenCaptureConsent {
	return ports.ScreenCaptureGranted
}

// currentCursorPosition returns the cursor position for the animator, or a
// zero point on error. A bad read only skews the glide path. The last step
// still ends on the target.
func (s *SystemAdapter) currentCursorPosition() image.Point {
	point, err := cursorPosition()
	if err != nil {
		return image.Point{}
	}

	return point
}

// Ensure SystemAdapter implements ports.SystemPort and its optional cursor
// extensions.
var (
	_ ports.SystemPort          = (*SystemAdapter)(nil)
	_ ports.RelativeCursorMover = (*SystemAdapter)(nil)
	_ ports.CursorSettler       = (*SystemAdapter)(nil)
)

// SystemAdapter posts single moves without waiting for the held-key glide.
var _ ports.InstantCursorMover = (*SystemAdapter)(nil)
