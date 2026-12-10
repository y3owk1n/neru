//go:build linux

package linux

import (
	"bufio"
	"context"
	"errors"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/y3owk1n/neru/internal/adapter/platform/configalert"
	"github.com/y3owk1n/neru/internal/adapter/platform/cursoranim"
	"github.com/y3owk1n/neru/internal/adapter/platform/gnomeshell"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/geometry"
	"github.com/y3owk1n/neru/internal/ports"
)

const (
	backendX11            = "x11"
	backendWaylandWlroots = "wayland-wlroots"
	backendWaylandKDE     = "wayland-kde"
	backendWaylandCOSMIC  = "wayland-cosmic"
	backendWaylandGNOME   = "wayland-gnome"
	// backendUnknown mirrors platform.LinuxBackend.String() for BackendUnknown,
	// duplicated because platform's factory imports this package.
	backendUnknown = "unknown"

	// uinputDevicePath is the node the scroll wheel and key feed are created on.
	uinputDevicePath = "/dev/uinput"
)

// SystemAdapter is a Linux system adapter.
type SystemAdapter struct {
	backend          string
	uinputScroll     bool
	cursorAnimator   *cursoranim.Animator
	relativeAnimator *relativeCursorAnimator
	probes           *capabilityProbes
}

// NewSystemAdapter creates a new SystemAdapter.
func NewSystemAdapter(backend string) *SystemAdapter {
	setTokenDesktop(backend)

	adapter := &SystemAdapter{backend: backend, probes: newCapabilityProbes()}
	adapter.cursorAnimator = cursoranim.NewScaled(
		adapter.currentCursorPosition,
		adapter.moveCursorDirect,
		adapter.desktopScale,
	)
	// Only wlroots drives it. Elsewhere every method is a no-op.
	adapter.relativeAnimator = newRelativeCursorAnimator(wlrootsMoveCursorBy)

	warmFocusedWindowSource(backend)

	return adapter
}

// SetUinputScroll records whether this session scrolls through the uinput
// wheel (Hyprland only). The factory sets it.
func (s *SystemAdapter) SetUinputScroll(enabled bool) {
	s.uinputScroll = enabled
}

// PlatformLabel returns "linux/<backend>" from the backend cached at
// construction, with no I/O or live probes.
func (s *SystemAdapter) PlatformLabel() string {
	if s.backend != "" {
		return "linux/" + s.backend
	}

	return "linux"
}

// Health checks the health of the Linux system adapter.
func (s *SystemAdapter) Health(ctx context.Context) error {
	return nil
}

// Capabilities returns the Linux capability surface. Dark mode,
// notifications, screen, cursor and process are live-probed so `neru doctor`
// reports what works right now.
func (s *SystemAdapter) Capabilities() ports.PlatformCapabilities {
	capabilities := ports.LinuxCapabilities()

	if s.backend != "" {
		capabilities.Platform = "linux/" + s.backend
	}

	value, source, ok := darkModePreference()
	capabilities.DarkModeDetection = darkModeCapability(value, source, ok)

	capabilities.Notifications = s.notificationCapability(capabilities.Notifications)

	// Each probe makes the same read-only call the capability describes, so
	// doctor agrees with what a caller sees.
	capabilities.Process = s.probedCapability("focused-app inspection", capabilities.Process,
		func() error {
			_, err := s.FocusedApplicationPID(context.Background())

			return err
		})
	// GNOME's watcher needs the Neru GNOME Shell extension.
	if s.backend == backendWaylandGNOME {
		capabilities.AppWatcher = gnomeAppWatcherCapability()
	}

	capabilities.Screen = s.probedCapability("screen enumeration", capabilities.Screen,
		func() error {
			_, err := s.ScreenBounds(context.Background())

			return err
		})
	capabilities.Cursor = s.probedCapability("cursor tracking", capabilities.Cursor,
		func() error {
			_, err := s.CursorPosition(context.Background())

			return err
		})

	// Mouse injection needs cgo and an X11 or Wayland session.
	if !nativeBackendsCompiledIn ||
		(s.backend != backendX11 && !s.waylandUsesWlrClientStack()) {
		refused := ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: "mouse injection needs a CGO-enabled build running in an X11 " +
				"or Wayland session, so it is unavailable here",
		}
		capabilities.MouseButtons = refused
		capabilities.Scroll = refused
	}

	// Hyprland scrolls through the uinput wheel. Without it scroll falls back to
	// the virtual pointer, which Chromium and Electron ignore there. The probe
	// creates and destroys the real wheel device.
	if s.uinputScroll {
		capabilities.Scroll = scrollCapability(capabilities.Scroll, uinputScrollDeviceError())
	}

	return capabilities
}

// scrollCapability downgrades the declared scroll capability when the uinput
// wheel device cannot be opened, naming the fix.
func scrollCapability(declared ports.FeatureCapability, uinputErr error) ports.FeatureCapability {
	if uinputErr == nil {
		return declared
	}

	return ports.FeatureCapability{
		Status: ports.FeatureStatusStub,
		Detail: "scroll injection is falling back to the compositor virtual pointer, " +
			"which Chromium and Electron apps on Hyprland ignore: " + uinputErr.Error() +
			". Grant write access to " + uinputDevicePath + " (udev rule " +
			`KERNEL=="uinput", GROUP="input", MODE="0660"` +
			", then reload udev or reboot). See docs/guide/linux.md",
	}
}

// xdgDir resolves an XDG base directory. An absolute envVar wins (the spec
// ignores relative values), else the default under $HOME.
func xdgDir(envVar string, defaultParts ...string) (string, error) {
	if dir := os.Getenv(envVar); filepath.IsAbs(dir) {
		return dir, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(append([]string{home}, defaultParts...)...), nil
}

// ConfigDir returns the Linux-specific configuration directory,
// honoring $XDG_CONFIG_HOME.
func (s *SystemAdapter) ConfigDir() (string, error) {
	base, err := xdgDir("XDG_CONFIG_HOME", ".config")
	if err != nil {
		return "", err
	}

	return filepath.Join(base, "neru"), nil
}

// UserDataDir returns the Linux-specific user data directory,
// honoring $XDG_DATA_HOME.
func (s *SystemAdapter) UserDataDir() (string, error) {
	base, err := xdgDir("XDG_DATA_HOME", ".local", "share")
	if err != nil {
		return "", err
	}

	return filepath.Join(base, "neru"), nil
}

// LogDir returns the Linux-specific log directory,
// honoring $XDG_STATE_HOME.
func (s *SystemAdapter) LogDir() (string, error) {
	base, err := xdgDir("XDG_STATE_HOME", ".local", "state")
	if err != nil {
		return "", err
	}

	return filepath.Join(base, "neru", "log"), nil
}

// FocusedApplicationPID returns the PID of the focused application. X11 reads
// _NET_WM_PID. GNOME asks the Neru Shell extension. Other Wayland backends
// match the wlr-foreign-toplevel app_id against /proc, and an unmatched app_id
// is CodeNotSupported.
func (s *SystemAdapter) FocusedApplicationPID(ctx context.Context) (int, error) {
	if s.backend == backendX11 {
		return x11FocusedApplicationPID()
	}

	// Mutter has no toplevel protocol.
	if s.backend == backendWaylandGNOME {
		return gnomeFocusedApplicationPID()
	}

	if s.waylandUsesWlrClientStack() {
		return waylandFocusedApplicationPID()
	}

	return 0, derrors.New(
		derrors.CodeNotSupported,
		"FocusedApplicationPID not yet implemented on linux backend "+s.backend,
	)
}

// ApplicationNameByPID returns the name of the application with the given
// PID. It reads procfs, so it works on every backend.
func (s *SystemAdapter) ApplicationNameByPID(ctx context.Context, pid int) (string, error) {
	return linuxApplicationNameByPID(pid)
}

// ApplicationBundleIDByPID returns the desktop ID for pid, derived from
// procfs argv[0], so it works on every backend.
func (s *SystemAdapter) ApplicationBundleIDByPID(ctx context.Context, pid int) (string, error) {
	return linuxApplicationBundleIDByPID(pid)
}

// ScreenBounds returns the bounds of the active screen on Linux.
func (s *SystemAdapter) ScreenBounds(ctx context.Context) (image.Rectangle, error) {
	if s.backend == backendX11 {
		return x11ActiveScreenBounds()
	}

	if s.waylandUsesWlrClientStack() {
		return wlrootsScreenBounds()
	}

	return image.Rectangle{}, derrors.New(
		derrors.CodeNotSupported,
		"ScreenBounds not yet implemented on linux backend "+s.backend,
	)
}

// ScreenScale returns the factor between ScreenBounds pixels and the size the
// user sees. X11 uses the desktop-wide Xft.dpi. Wayland bounds are logical, so
// it's 1.
func (s *SystemAdapter) ScreenScale(ctx context.Context, bounds image.Rectangle) (float64, error) {
	if s.backend == backendX11 {
		return x11DisplayScale()
	}

	if s.waylandUsesWlrClientStack() || s.backend == backendWaylandGNOME {
		return 1, nil
	}

	return 0, derrors.New(
		derrors.CodeNotSupported,
		"ScreenScale not yet implemented on linux backend "+s.backend,
	)
}

// Screens returns every connected screen on Linux, from XRandR on X11 and
// from wl_output globals on the wlroots client stack.
func (s *SystemAdapter) Screens(ctx context.Context) ([]ports.Screen, error) {
	if s.backend == backendX11 {
		return x11Screens()
	}

	if s.waylandUsesWlrClientStack() {
		return wlrootsScreens()
	}

	return nil, derrors.New(
		derrors.CodeNotSupported,
		"Screens not yet implemented on linux backend "+s.backend,
	)
}

// FocusedWindowBounds returns the global bounds of the focused window. X11
// reads _NET_ACTIVE_WINDOW. Wayland asks the compositor (an IPC CLI on
// wlroots, the KWin script on KDE). No source is CodeNotSupported. found=false
// with a nil error usually means an unfocused desktop.
func (s *SystemAdapter) FocusedWindowBounds(
	ctx context.Context,
) (image.Rectangle, bool, error) {
	if s.backend == backendX11 {
		return x11FocusedWindowBounds()
	}

	if s.waylandUsesWlrClientStack() {
		return waylandFocusedWindowBounds(s.backend)
	}

	return image.Rectangle{}, false, derrors.New(
		derrors.CodeNotSupported,
		"FocusedWindowBounds not yet implemented on linux backend "+s.backend,
	)
}

// MoveCursorToPoint moves the cursor to point. With
// smooth_cursor.move_mouse_enabled and no bypass it animates, so pair it with
// WaitForCursorIdle when the move must be done. Otherwise it warps.
func (s *SystemAdapter) MoveCursorToPoint(
	ctx context.Context,
	point image.Point,
	bypassSmooth bool,
) error {
	// An absolute move supersedes pending relative deltas.
	s.relativeAnimator.stop()

	anim, ok := CurrentAnimation()
	if ok && anim.Cursor.MoveMouseEnabled && !bypassSmooth {
		s.cursorAnimator.AnimateTo(
			point,
			anim.Cursor.Steps,
			anim.Cursor.MaxDuration,
			anim.Cursor.DurationPerPixel,
		)

		return nil
	}

	// Stop first so a pending step can't override the warp. Concurrent callers
	// are last writer wins, as on macOS.
	s.cursorAnimator.Stop()

	return s.moveCursorDirect(point)
}

// MoveCursorInstantly stops both animators and posts one cursor move
// (ports.InstantCursorMover). On wlroots it posts a relative delta from the
// cache, since the real pointer can't be queried and a warp would jump by
// the cache's staleness.
func (s *SystemAdapter) MoveCursorInstantly(ctx context.Context, point image.Point) error {
	err := ctx.Err()
	if err != nil {
		return err
	}

	s.relativeAnimator.stop()
	s.cursorAnimator.Stop()

	if s.backend == backendWaylandWlroots {
		cached, err := waylandCursorPosition()
		if err != nil {
			return err
		}

		return wlrootsMoveCursorBy(point.Sub(cached))
	}

	return s.moveCursorDirect(point)
}

// MoveCursorBy applies a relative cursor move. With smooth cursor it animates
// over smooth_cursor.relative_movement_duration. wlroots drains the delta as
// native relative motion, X11 and KDE extend the absolute animator's endpoint.
// Without smooth cursor, wlroots posts one delta and the rest report
// handled == false so callers use their absolute fallback.
func (s *SystemAdapter) MoveCursorBy(
	ctx context.Context,
	delta image.Point,
) (bool, error) {
	anim, ok := CurrentAnimation()
	// The animator drops injection errors, so a build without CGO skips it
	// and keeps the stub's error.
	if ok && anim.Cursor.MoveMouseEnabled && nativeBackendsCompiledIn {
		if s.backend == backendWaylandWlroots {
			// After a failed drain, use the direct path (which returns errors)
			// until one move succeeds.
			if s.relativeAnimator.injectionFailurePending() {
				err := wlrootsMoveCursorBy(delta)
				if err == nil {
					s.relativeAnimator.clearInjectionFailure()
				}

				return true, err
			}

			// Finish any absolute glide so the delta starts from its endpoint.
			s.cursorAnimator.Settle()
			s.relativeAnimator.addDelta(
				delta,
				anim.Cursor.Steps,
				anim.Cursor.RelativeMovementDuration,
			)

			return true, nil
		}

		if s.backend == backendX11 || backendCapturesViaPortal(s.backend) {
			bounds, err := s.ScreenBounds(ctx)
			if err == nil {
				s.cursorAnimator.AnimateRelativeBy(
					delta,
					func(point image.Point) image.Point {
						return image.Point{
							X: geometry.ClampInt(
								point.X,
								bounds.Min.X,
								max(bounds.Max.X-1, bounds.Min.X),
							),
							Y: geometry.ClampInt(
								point.Y,
								bounds.Min.Y,
								max(bounds.Max.Y-1, bounds.Min.Y),
							),
						}
					},
					anim.Cursor.Steps,
					anim.Cursor.RelativeMovementDuration,
				)

				return true, nil
			}
			// Without bounds, fall through to the caller's clamping fallback.
		}
	}

	if s.backend == backendWaylandWlroots {
		return true, wlrootsMoveCursorBy(delta)
	}

	return false, nil
}

// WaitForCursorIdle blocks until both the absolute glide and the wlroots
// relative drain finish, or ctx is canceled.
func (s *SystemAdapter) WaitForCursorIdle(ctx context.Context) error {
	err := s.cursorAnimator.Wait(ctx)
	if err != nil {
		return err
	}

	return s.relativeAnimator.wait(ctx)
}

// SettleCursor jumps any running cursor animation to its endpoint. Actions
// call it before reading the cursor so they act where the user aimed.
func (s *SystemAdapter) SettleCursor(ctx context.Context) error {
	s.cursorAnimator.Settle()
	s.relativeAnimator.settle()

	return nil
}

// CursorPosition returns the current cursor position on Linux.
func (s *SystemAdapter) CursorPosition(ctx context.Context) (image.Point, error) {
	if s.backend == backendX11 {
		return x11CursorPosition()
	}

	if s.waylandUsesWlrClientStack() {
		return waylandCursorPosition()
	}

	return image.Point{}, derrors.New(
		derrors.CodeNotSupported,
		"CursorPosition not yet implemented on linux backend "+s.backend,
	)
}

// SyncCursorPosition refreshes Wayland's cursor cache by briefly mapping
// transparent layer-shell surfaces and reading wl_pointer.enter.
func (s *SystemAdapter) SyncCursorPosition(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	// Mutter has no layer shell. An override-redirect Xwayland window gets the
	// pointer entry in global coordinates.
	if s.backend == backendWaylandGNOME {
		return xwaylandRefreshCursorPosition(ctx)
	}

	if s.waylandUsesWlrClientStack() {
		return waylandRefreshCursorPosition(ctx)
	}

	return nil
}

// IsDarkMode reports whether dark mode is active. See darkModePreference.
func (s *SystemAdapter) IsDarkMode() bool {
	value, _, ok := darkModePreference()

	return ok && value == colorSchemeDark
}

// CheckPermissions returns nil. AT-SPI needs no permission grant on most
// distros.
func (s *SystemAdapter) CheckPermissions(ctx context.Context) error {
	return nil
}

// IsSecureInputEnabled returns false. Secure input is macOS only.
func (s *SystemAdapter) IsSecureInputEnabled() bool {
	return false
}

// ShowSecureInputNotification is a no-op. Secure input is macOS only.
func (s *SystemAdapter) ShowSecureInputNotification() {}

// ShowConfigError shows the config alert for a failed reload, as a critical
// urgency notification the user has to dismiss. See alertNotification.
func (s *SystemAdapter) ShowConfigError(
	ctx context.Context,
	errorMessage, configPath string,
) error {
	return ShowAlert(ctx, configalert.Title, configalert.Body(errorMessage, configPath, true))
}

// ShowNotification shows a notification. No bus or daemon is
// CodeNotSupported.
func (s *SystemAdapter) ShowNotification(ctx context.Context, title, message string) error {
	return ShowNotification(ctx, title, message)
}

// CheckScreenCapturePermission reports whether the screen can be read now,
// without prompting. X11, wlroots and builds without CGO have no gate and report
// true (see ports/system.go). Portal backends report the ScreenCast consent.
func (s *SystemAdapter) CheckScreenCapturePermission(_ context.Context) bool {
	if !backendCapturesViaPortal(s.backend) || !nativeBackendsCompiledIn {
		return true
	}

	return screenCastConsentHeld()
}

// RequestScreenCapturePermission runs the ScreenCast handshake and reports
// what the user chose. The picker shows only without a stored grant.
// Backends with no gate report granted. It blocks, so don't hold a lock
// across it.
func (s *SystemAdapter) RequestScreenCapturePermission(
	ctx context.Context,
) ports.ScreenCaptureConsent {
	if !backendCapturesViaPortal(s.backend) || !nativeBackendsCompiledIn {
		return ports.ScreenCaptureGranted
	}

	return requestScreenCastConsent(ctx)
}

// desktopScale is ScreenScale for the cursor animator, which converts
// duration_per_pixel from points. Linux scale is desktop-wide, so no bounds.
func (s *SystemAdapter) desktopScale() float64 {
	scale, err := s.ScreenScale(context.Background(), image.Rectangle{})
	if err != nil {
		return 1
	}

	return scale
}

// capabilityProbeTimeout caps one capability probe.
const capabilityProbeTimeout = 2 * time.Second

// probedCapability returns declared when probe succeeds, else a stub saying
// why. Any error downgrades.
func (s *SystemAdapter) probedCapability(
	feature string,
	declared ports.FeatureCapability,
	probe func() error,
) ports.FeatureCapability {
	completed, err := s.probes.run(feature, capabilityProbeTimeout, probe)

	switch {
	case !completed:
		return ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: feature + " is unavailable: the " + s.backendLabel() +
				" backend did not respond within " + capabilityProbeTimeout.String() +
				" (the display server may be wedged)",
		}
	case err != nil:
		return ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: s.unavailableDetail(feature, err),
		}
	default:
		return declared
	}
}

// notificationFeature is the label of the notification probe slot.
const notificationFeature = "desktop notifications"

// notificationCapability probes whether a notification daemon is reachable
// now. It uses probedCapability's slots and budget with different wording.
func (s *SystemAdapter) notificationCapability(
	declared ports.FeatureCapability,
) ports.FeatureCapability {
	completed, err := s.probes.run(
		notificationFeature,
		capabilityProbeTimeout,
		func() error {
			ctx, cancel := context.WithTimeout(context.Background(), capabilityProbeTimeout)
			defer cancel()

			return sessionNotifier.daemonReachable(ctx)
		},
	)

	switch {
	case !completed:
		return ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: notificationFeature + " could not be confirmed: the session bus did not " +
				"answer within " + capabilityProbeTimeout.String(),
		}
	case err != nil:
		return ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: notificationFeature + " are unavailable: " + userFacingReason(err),
		}
	default:
		return declared
	}
}

// userFacingReason returns a domain error's message without the "[CODE] ..."
// prefix, for `neru doctor`.
func userFacingReason(err error) string {
	if domainErr, ok := errors.AsType[*derrors.Error](err); ok {
		return domainErr.Message()
	}

	return err.Error()
}

// unavailableDetail explains why a probed capability is unavailable.
func (s *SystemAdapter) unavailableDetail(feature string, cause error) string {
	// The backend answered, so the advice is to focus a window. Checked first.
	if errors.Is(cause, errNoFocusedWindow) {
		return feature + " found no focused window on linux backend " + s.backendLabel() +
			": the query works and answers as soon as a window takes focus"
	}

	// EWMH doesn't require _NET_WM_PID, so this isn't broken either.
	if errors.Is(cause, errNoWindowPID) {
		return feature + " found no _NET_WM_PID on the focused window on linux backend " +
			s.backendLabel() + ": the query works and answers for a window that publishes one"
	}

	if !nativeBackendsCompiledIn {
		return feature + " is unavailable: this binary was built without CGO, so the X11 " +
			"and wlroots client stacks are absent. Use a CGO-enabled build"
	}

	if s.backend == "" {
		return feature + " is unavailable: no display backend detected. Start a session " +
			"under X11, or a Wayland compositor with wlr-foreign-toplevel/layer-shell support"
	}

	if s.backend == backendX11 || s.waylandUsesWlrClientStack() {
		// A live failure. Show the cause.
		return feature + " is unavailable on linux backend " + s.backend + ": " + cause.Error()
	}

	return feature + " is not implemented on linux backend " + s.backend +
		" (supported backends are x11, wayland-wlroots, wayland-kde, wayland-cosmic and wayland-gnome)"
}

// backendLabel returns the backend name for diagnostics, including the
// undetected case.
func (s *SystemAdapter) backendLabel() string {
	if s.backend == "" {
		return "undetected"
	}

	return s.backend
}

// capabilityProbes allows one probe in flight per feature. A timed out probe
// stays stuck in a native call that can't be canceled.
type capabilityProbes struct {
	mu    sync.Mutex
	state map[string]*probeRun
}

// probeRun is one feature's probe slot and last result.
type probeRun struct {
	inFlight bool
	haveLast bool
	lastErr  error
}

func newCapabilityProbes() *capabilityProbes {
	return &capabilityProbes{state: make(map[string]*probeRun)}
}

// run probes feature and returns whether a result is available and what it
// was. While an earlier probe is stuck it returns the last result.
func (p *capabilityProbes) run(
	feature string,
	timeout time.Duration,
	probe func() error,
) (bool, error) {
	p.mu.Lock()

	run, ok := p.state[feature]
	if !ok {
		run = &probeRun{}
		p.state[feature] = run
	}

	if run.inFlight {
		haveLast, lastErr := run.haveLast, run.lastErr
		p.mu.Unlock()

		return haveLast, lastErr
	}

	run.inFlight = true
	p.mu.Unlock()

	done := make(chan error, 1)

	go func() {
		err := probe()

		p.mu.Lock()
		run.inFlight = false
		run.haveLast = true
		run.lastErr = err
		p.mu.Unlock()

		done <- err
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case err := <-done:
		return true, err
	case <-timer.C:
		return false, nil
	}
}

// moveCursorDirect warps the cursor once. Direct moves and animator steps
// both land here.
func (s *SystemAdapter) moveCursorDirect(point image.Point) error {
	if s.backend == backendX11 {
		return x11MoveCursorToPoint(point)
	}

	if s.waylandUsesWlrClientStack() {
		// The dispatcher sends KDE (no virtual pointer) to libei.
		return WaylandMoveCursorToPoint(point)
	}

	return derrors.New(derrors.CodeNotSupported, "MoveCursorToPoint not yet implemented on linux")
}

// currentCursorPosition seeds the animator. An error gives a zero point, which
// only skews the glide.
func (s *SystemAdapter) currentCursorPosition() image.Point {
	point, err := s.CursorPosition(context.Background())
	if err != nil {
		return image.Point{}
	}

	return point
}

// waylandUsesWlrClientStack reports whether the session uses the shared
// wlroots client (xdg-output, cursor cache, the input protocols on offer).
// Mutter has only xdg-output. GNOME gets the rest from portals or Xwayland.
func (s *SystemAdapter) waylandUsesWlrClientStack() bool {
	return backendUsesWlrClientStack(s.backend)
}

// backendUsesWlrClientStack is waylandUsesWlrClientStack for a backend label.
// Add new wlr-family backends here.
func backendUsesWlrClientStack(backend string) bool {
	return backend == backendWaylandWlroots || backend == backendWaylandKDE ||
		backend == backendWaylandCOSMIC || backend == backendWaylandGNOME
}

// backendCapturesViaPortal reports the backends with no screencopy (KWin,
// cosmic-comp, Mutter). They capture through the ScreenCast portal.
func backendCapturesViaPortal(backend string) bool {
	return backend == backendWaylandKDE || backend == backendWaylandCOSMIC ||
		backend == backendWaylandGNOME
}

// Ensure SystemAdapter implements ports.SystemPort.
var _ ports.SystemPort = (*SystemAdapter)(nil)

// Callers reach these by type assertion, so check them at compile time.
var (
	_ ports.RelativeCursorMover = (*SystemAdapter)(nil)
	_ ports.CursorSynchronizer  = (*SystemAdapter)(nil)
	_ ports.CursorSettler       = (*SystemAdapter)(nil)
)

// darkModeSource names which input produced a color-scheme value.
type darkModeSource string

const (
	darkModeSourcePortal     darkModeSource = "xdg-portal"
	darkModeSourceKDEGlobals darkModeSource = "kdeglobals"
)

// freedesktop "color-scheme" enum (org.freedesktop.appearance).
const (
	colorSchemeNoPreference = 0
	colorSchemeDark         = 1
	colorSchemeLight        = 2
)

// darkModePortalTimeout caps the busctl call so a wedged portal can't block
// `neru doctor`.
const darkModePortalTimeout = 250 * time.Millisecond

// portalBusctlMinFields is the token count of a busctl Settings.Read reply
// ("v v u N").
const portalBusctlMinFields = 4

// darkModePreference returns the freedesktop color-scheme from the portal,
// then kdeglobals (Plasma without xdg-desktop-portal-kde). ok=false means
// unknown.
func darkModePreference() (int, darkModeSource, bool) {
	if value, ok := readPortalColorScheme(); ok {
		return value, darkModeSourcePortal, true
	}

	if value, ok := readKDEColorScheme(); ok {
		return value, darkModeSourceKDEGlobals, true
	}

	return -1, "", false
}

// readPortalColorScheme queries the portal Settings interface. busctl prints
// e.g. "v v u 1". Don't pass --quiet, it hides the value.
func readPortalColorScheme() (int, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), darkModePortalTimeout)
	defer cancel()

	out, err := exec.CommandContext(ctx, "busctl",
		"--user", "call",
		"org.freedesktop.portal.Desktop",
		"/org/freedesktop/portal/desktop",
		"org.freedesktop.portal.Settings",
		"Read", "ss",
		"org.freedesktop.appearance", "color-scheme",
	).Output()
	if err != nil {
		return 0, false
	}

	fields := strings.Fields(string(out))
	if len(fields) < portalBusctlMinFields {
		return 0, false
	}

	value, err := strconv.Atoi(fields[len(fields)-1])
	if err != nil {
		return 0, false
	}

	if value < colorSchemeNoPreference || value > colorSchemeLight {
		return 0, false
	}

	return value, true
}

// readKDEColorScheme reads [General] ColorScheme from kdeglobals or the
// kdedefaults copy. A name containing "dark" (any case) is dark, else light.
// ok=false when neither file has the key.
func readKDEColorScheme() (int, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return 0, false
	}

	candidates := []string{
		filepath.Join(home, ".config", "kdeglobals"),
		filepath.Join(home, ".config", "kdedefaults", "kdeglobals"),
	}

	for _, candidate := range candidates {
		file, err := os.Open(candidate)
		if err != nil {
			continue
		}

		scheme := scanINIValue(file, "General", "ColorScheme")
		_ = file.Close()

		if scheme == "" {
			continue
		}

		if strings.Contains(strings.ToLower(scheme), "dark") {
			return colorSchemeDark, true
		}

		return colorSchemeLight, true
	}

	return 0, false
}

// scanINIValue returns key from section in a minimal INI file.
func scanINIValue(r io.Reader, section, key string) string {
	scanner := bufio.NewScanner(r)
	sectionHeader := "[" + section + "]"
	keyPrefix := key + "="

	inSection := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}

		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inSection = (line == sectionHeader)

			continue
		}

		if inSection && strings.HasPrefix(line, keyPrefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, keyPrefix))
		}
	}

	return ""
}

// darkModeCapability describes the dark mode state for `neru doctor`. ok=false
// gives a stub with a hint.
func darkModeCapability(value int, source darkModeSource, ok bool) ports.FeatureCapability {
	if !ok {
		return ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: "no dark-mode source reachable. Install xdg-desktop-portal-{gnome,kde} or set ~/.config/kdeglobals [General] ColorScheme",
		}
	}

	var label string

	switch value {
	case colorSchemeDark:
		label = "dark"
	case colorSchemeLight:
		label = "light"
	case colorSchemeNoPreference:
		label = "no preference"
	default:
		label = "unknown"
	}

	return ports.FeatureCapability{
		Status: ports.FeatureStatusSupported,
		Detail: "current state: " + label + " (source=" + string(source) + ")",
	}
}

// SystemAdapter posts single moves without waiting for the held-key glide.
var _ ports.InstantCursorMover = (*SystemAdapter)(nil)

// gnomeAppWatcherCapability reports supported when the GNOME Shell extension
// responds, else a stub naming the fix.
func gnomeAppWatcherCapability() ports.FeatureCapability {
	bridge := gnomeshell.Shared(nil)
	bridge.EnsureStarted()

	_, _, err := bridge.Focused()
	if err != nil {
		return ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: "focused-app watcher needs the Neru GNOME Shell extension: " + err.Error() +
				". Enable " + gnomeshell.UUID + " and log out and back in",
		}
	}

	return ports.FeatureCapability{
		Status: ports.FeatureStatusSupported,
		Detail: "focused-app change detection keyed on the app_id the Neru GNOME Shell extension reports, event-driven",
	}
}
