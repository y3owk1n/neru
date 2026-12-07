//go:build linux && cgo

package inject

import (
	"image"
	"math/bits"
	"os"
	"sync"
	"time"

	eventtaplinux "github.com/y3owk1n/neru/internal/adapter/eventtap/linux"
	"github.com/y3owk1n/neru/internal/adapter/platform"
	"github.com/y3owk1n/neru/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/internal/adapter/platform/mousestate"
	"github.com/y3owk1n/neru/internal/adapter/platform/scrollanim"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/action"
)

// globalWlrootsPointerState records each held button's press modifiers, so
// the release undoes exactly those.
var globalWlrootsPointerState mousestate.Tracker

func wlrootsMoveMouseToPoint(point image.Point) error {
	return linux.WaylandMoveCursorToPoint(point)
}

func wlrootsCurrentCursorPosition() image.Point {
	pos, err := linux.WaylandCursorPosition()
	if err != nil {
		return image.Point{}
	}

	return pos
}

func wlrootsLeftClickAtPoint(
	point image.Point,
	restoreCursor bool,
	modifiers action.Modifiers,
) error {
	return wlrootsClickButtonAtPoint(point, restoreCursor, modifiers, linux.WlrBtnLeft)
}

func wlrootsRightClickAtPoint(
	point image.Point,
	restoreCursor bool,
	modifiers action.Modifiers,
) error {
	return wlrootsClickButtonAtPoint(point, restoreCursor, modifiers, linux.WlrBtnRight)
}

func wlrootsMiddleClickAtPoint(
	point image.Point,
	restoreCursor bool,
	modifiers action.Modifiers,
) error {
	return wlrootsClickButtonAtPoint(point, restoreCursor, modifiers, linux.WlrBtnMiddle)
}

// wlrootsButton maps a domain mouse button to its wlroots button code.
func wlrootsButton(button action.MouseButton) int {
	switch button {
	case action.ButtonRight:
		return linux.WlrBtnRight
	case action.ButtonMiddle:
		return linux.WlrBtnMiddle
	case action.ButtonLeft:
		fallthrough
	default:
		return linux.WlrBtnLeft
	}
}

// physicalLift refcounts lifts of the user's held chord across overlapping
// pointer actions. The chord goes back when the last hold is gone. The proxy
// doesn't nest, so the count lives here.
type physicalLift struct {
	mu    sync.Mutex
	holds int

	// lifted is whether Neru has the chord up. If not, restore skips the
	// compositor barrier.
	lifted bool

	// liftHeld and restoreHeld are the proxy calls, fields for tests.
	liftHeld    func() (bool, error)
	restoreHeld func()
}

var globalPhysicalLift = physicalLift{
	liftHeld:    eventtaplinux.LiftHeldModifiers,
	restoreHeld: restoreLiftedModifiersAfterSync,
}

// restoreLiftedModifiersAfterSync presses the lifted modifiers again once the
// compositor has processed the action. WaylandSyncModifiers is the barrier.
func restoreLiftedModifiersAfterSync() {
	if !linux.WaylandSyncModifiers(modifierSyncTimeout) {
		waitForScrollDelivery()
	}

	_ = eventtaplinux.RestoreLiftedModifiers()
}

// lift releases the chord on the proxy and waits the uinput settle period,
// unless the chord was already up.
func (l *physicalLift) lift() {
	lifted, err := l.liftHeld()
	if err != nil || !lifted {
		return
	}

	l.mu.Lock()
	l.lifted = true
	l.mu.Unlock()

	waitForScrollDelivery()
}

// acquire lifts the chord and counts a hold for the caller.
func (l *physicalLift) acquire() {
	l.mu.Lock()
	l.holds++
	l.mu.Unlock()

	l.lift()
}

// release drops one hold and puts the chord back when no hold or held button
// remains. Buttons count separately so an idle cleanup retry of a failed
// release doesn't drop a hold twice.
func (l *physicalLift) release() {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.holds > 0 {
		l.holds--
	}

	if l.holds > 0 || len(globalWlrootsPointerState.HeldButtons()) > 0 {
		return
	}

	l.restoreLocked()
}

// restoreUnlessHeld puts the chord back after a drag ends, unless another
// button is down or a scroll holds the lift. Drags take no hold, so none is
// dropped.
func (l *physicalLift) restoreUnlessHeld(button action.MouseButton) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.holds > 0 {
		return
	}

	for _, held := range globalWlrootsPointerState.HeldButtons() {
		if held != button {
			return
		}
	}

	l.restoreLocked()
}

// restoreLocked puts back the lifted modifiers, if any.
func (l *physicalLift) restoreLocked() {
	if !l.lifted {
		return
	}

	l.lifted = false

	l.restoreHeld()
}

// liftPhysicalModifiers releases the user's held modifiers for one pointer
// action, so the action has only the modifiers it asks for. Same rule as
// x11ClickButtonAtPoint (footnote 6 of docs/contributing/platform-internals.md).
// The returned restore presses them again once every overlapping action is
// done.
func liftPhysicalModifiers() func() {
	globalPhysicalLift.acquire()

	return globalPhysicalLift.release
}

func wlrootsMouseDownAtPoint(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	// Lifted for the whole drag, as on X11. The last release restores. A
	// failed press restores here.
	globalPhysicalLift.lift()

	err := wlrootsPressModifiers(modifiers)
	if err != nil {
		restoreUnlessOtherHeld(button)

		return err
	}

	err = linux.WaylandButtonEvent(point, wlrootsButton(button), true)
	if err != nil {
		_ = wlrootsReleaseModifiers(modifiers)

		restoreUnlessOtherHeld(button)

		return err
	}

	globalWlrootsPointerState.SetDown(button, point, modifiers)

	return nil
}

// restoreAfterRelease puts the lifted modifiers back if no other button is
// held, so a drag in progress stays unmodified.
func restoreAfterRelease(button action.MouseButton) {
	globalWlrootsPointerState.Clear(button)
	restoreUnlessOtherHeld(button)
}

// restoreUnlessOtherHeld puts the lifted modifiers back unless another button
// is held. A failed release still restores and stays recorded for idle
// cleanup.
func restoreUnlessOtherHeld(button action.MouseButton) {
	globalPhysicalLift.restoreUnlessHeld(button)
}

func wlrootsMouseUpAtPoint(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	heldModifiers, hadMouseDown := globalWlrootsPointerState.DownModifiers(button)
	if hadMouseDown {
		return wlrootsReleaseHeldButton(point, button, heldModifiers)
	}

	// A release with no press lifts and restores like a click.
	restore := liftPhysicalModifiers()
	defer restore()

	err := wlrootsPressModifiers(modifiers)
	if err != nil {
		return err
	}

	defer func() {
		_ = wlrootsReleaseModifiers(modifiers)
	}()

	return linux.WaylandButtonEvent(point, wlrootsButton(button), false)
}

// wlrootsReleaseHeldButton ends a recorded press and releases its modifiers.
// On failure the button stays recorded for idle cleanup, with only the
// modifiers whose release also failed, so a retry can't lift the user's keys.
func wlrootsReleaseHeldButton(
	point image.Point,
	button action.MouseButton,
	modifiers action.Modifiers,
) error {
	err := linux.WaylandButtonEvent(point, wlrootsButton(button), false)
	if err != nil {
		remaining, _ := releaseWaylandModifiersRemaining(modifiers)

		if position, ok := globalWlrootsPointerState.DownPosition(button); ok {
			globalWlrootsPointerState.SetDown(button, position, remaining)
		}

		restoreUnlessOtherHeld(button)

		return err
	}

	_ = wlrootsReleaseModifiers(modifiers)

	restoreAfterRelease(button)

	return nil
}

func wlrootsClickButtonAtPoint(
	point image.Point,
	restoreCursor bool,
	modifiers action.Modifiers,
	button int,
) error {
	original := wlrootsCurrentCursorPosition()

	restore := liftPhysicalModifiers()
	defer restore()

	err := wlrootsPressModifiers(modifiers)
	if err != nil {
		return err
	}

	defer func() {
		_ = wlrootsReleaseModifiers(modifiers)
	}()

	err = linux.WaylandClick(point, button)
	if err != nil {
		return err
	}

	if restoreCursor {
		_ = linux.WaylandMoveCursorToPoint(original)
	}

	return nil
}

// wlrootsPressModifiers presses the action's modifiers and waits for the
// compositor to report them down.
//
// Mutter reports a modifier before it has passed through the input method, so
// GNOME adds a fixed wait. Without it clicks with two modifiers lost one (#1912).
func wlrootsPressModifiers(modifiers action.Modifiers) error {
	mark := linux.WaylandMarkModifierReports()

	pressed, err := pressWaylandModifiers(modifiers)
	if err != nil {
		return err
	}

	linux.WaylandAwaitModifierReports(mark, bits.OnesCount(uint(pressed)))

	if pressed != 0 && platform.DetectLinuxBackend() == platform.BackendWaylandGNOME {
		time.Sleep(modifierSettleDelay)
	}

	return nil
}

// wlrootsReleaseModifiers releases the modifiers the press was given. Drags
// and bare releases don't know which actually went down.
func wlrootsReleaseModifiers(modifiers action.Modifiers) error {
	return releaseWaylandModifiers(modifiers)
}

func wlrootsMouseUp(button action.MouseButton) error {
	modifiers, hadMouseDown := globalWlrootsPointerState.DownModifiers(button)

	err := linux.WaylandButtonRelease(wlrootsButton(button))
	if err != nil {
		if hadMouseDown {
			restoreUnlessOtherHeld(button)
		}

		return err
	}

	if hadMouseDown {
		_ = wlrootsReleaseModifiers(modifiers)

		restoreAfterRelease(button)
	}

	return nil
}

// wlrootsScrollStep matches the uinput notch size so both backends travel the
// same distance.
const (
	wlrootsScrollMaxEvents = 50
	wlrootsScrollStep      = scrollPixelsPerNotch // pixels per notch
)

// wlrootsScrollAtCursor scrolls on the wlroots virtual pointer, or libei where
// there's none, with modifiers held. Every Wayland scroll but Hyprland's comes
// here. Only what this call pressed is released.
func wlrootsScrollAtCursor(deltaX, deltaY int, modifiers action.Modifiers) error {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		return derrors.New(
			derrors.CodeNotSupported,
			"WAYLAND_DISPLAY is not set, so the wlroots backend is unavailable",
		)
	}

	err := wlrootsPressModifiers(modifiers)
	if err != nil {
		return err
	}

	defer func() {
		_ = wlrootsReleaseModifiers(modifiers)
	}()

	if deltaY != 0 {
		err := wlrootsScrollAxis(0, deltaY)
		if err != nil {
			return err
		}
	}

	if deltaX != 0 {
		err := wlrootsScrollAxis(1, deltaX)
		if err != nil {
			return err
		}
	}

	return nil
}

// waylandScrollSession injects an animated Wayland scroll as continuous axis
// events, with modifiers held for the animation. Compositors may hold back
// discrete events until a whole notch adds up. linux.WaylandScrollContinuous
// picks wlroots or libei.
type waylandScrollSession struct {
	modifiers action.Modifiers
	restore   func()
}

// waylandScrollBackendAvailable reports whether an animated scroll could
// inject here, without touching the compositor.
func waylandScrollBackendAvailable() error {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		return derrors.New(
			derrors.CodeNotSupported,
			"WAYLAND_DISPLAY is not set, so the wlroots backend is unavailable",
		)
	}

	return nil
}

func newWaylandScrollSession(modifiers action.Modifiers) (scrollanim.Session, error) {
	err := waylandScrollBackendAvailable()
	if err != nil {
		return nil, err
	}

	restore := liftPhysicalModifiers()

	if modifiers != 0 {
		pressErr := wlrootsPressModifiers(modifiers)
		if pressErr != nil {
			restore()

			return nil, pressErr
		}
	}

	return &waylandScrollSession{modifiers: modifiers, restore: restore}, nil
}

// Granularity is zero because Wayland axis values are distances.
func (s *waylandScrollSession) Granularity() float64 { return 0 }

func (s *waylandScrollSession) Inject(deltaX, deltaY float64) error {
	if deltaY != 0 {
		// Wayland's positive axis is down, the caller's is up.
		err := linux.WaylandScrollContinuous(0, -deltaY)
		if err != nil {
			return err
		}
	}

	if deltaX != 0 {
		return linux.WaylandScrollContinuous(1, deltaX)
	}

	return nil
}

// Close releases only what this session pressed.
func (s *waylandScrollSession) Close() {
	if s.modifiers != 0 {
		_ = wlrootsReleaseModifiers(s.modifiers)
	}

	s.restore()
}

// wlrootsScrollAxis sends one axis as wheel notches (axis_discrete=+/-1,
// axis_value120=+/-120), in batches of wlrootsScrollMaxEvents so the socket
// isn't flooded.
func wlrootsScrollAxis(axis int, delta int) error {
	totalNotches := scrollNotches(delta)

	step, disc := wlrootsScrollNotch(axis, delta, wlrootsScrollStep)

	deltas := make([]int, 0, wlrootsScrollMaxEvents)
	discretes := make([]int, 0, wlrootsScrollMaxEvents)
	remaining := totalNotches

	for remaining > 0 {
		deltas = append(deltas, step)
		discretes = append(discretes, disc)
		remaining--

		if len(deltas) >= wlrootsScrollMaxEvents || remaining == 0 {
			err := linux.WlrootsScrollBatch(axis, deltas, discretes)
			if err != nil {
				return err
			}

			deltas = deltas[:0]
			discretes = discretes[:0]
		}
	}

	return nil
}
