//go:build linux && cgo

package linux

/*
#cgo linux pkg-config: x11 xtst xrandr
#cgo linux LDFLAGS: -lpthread
#include <stdlib.h>
#include "x11_system.h"
*/
import "C"

import (
	"context"
	"fmt"
	"image"
	"os"
	"sync"
	"time"
	"unsafe"

	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/ports"
)

type x11Monitor struct {
	Name    string
	Bounds  image.Rectangle
	Primary bool
}

func x11OpenDisplay() (*C.Display, error) {
	if os.Getenv("DISPLAY") == "" {
		return nil, derrors.New(
			derrors.CodeNotSupported,
			"DISPLAY is not set, so the X11 backend is unavailable",
		)
	}

	display := C.neru_x11_open_display()
	if display == nil {
		return nil, derrors.New(
			derrors.CodeActionFailed,
			"failed to open X11 display",
		)
	}

	return display, nil
}

func x11CursorPosition() (image.Point, error) {
	display, err := x11OpenDisplay()
	if err != nil {
		return image.Point{}, err
	}
	defer C.neru_x11_close_display(display)

	var posX, posY C.int
	if C.neru_x11_query_pointer(display, &posX, &posY) == 0 {
		return image.Point{}, derrors.New(
			derrors.CodeActionFailed,
			"failed to query X11 pointer position",
		)
	}

	return image.Point{X: int(posX), Y: int(posY)}, nil
}

func x11MoveCursorToPoint(point image.Point) error {
	display, err := x11OpenDisplay()
	if err != nil {
		return err
	}
	defer C.neru_x11_close_display(display)

	if C.neru_x11_move_pointer(display, C.int(point.X), C.int(point.Y)) == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"failed to move X11 pointer to (%d, %d)",
			point.X,
			point.Y,
		)
	}

	return nil
}

// x11ActiveWindowQuery reads _NET_ACTIVE_WINDOW from the root window and maps
// the C result code.
func x11ActiveWindowQuery(display *C.Display) (C.Window, x11ActiveWindowResult) {
	var window C.Window

	switch C.neru_x11_get_active_window(display, &window) {
	case C.int(C.NERU_X11_ACTIVE_WINDOW_OK):
		return window, x11ActiveWindowFound
	case C.int(C.NERU_X11_ACTIVE_WINDOW_NONE):
		return 0, x11ActiveWindowNone
	case C.int(C.NERU_X11_ACTIVE_WINDOW_NO_WM):
		return 0, x11ActiveWindowNoWindowManager
	case C.int(C.NERU_X11_ACTIVE_WINDOW_MALFORMED):
		return 0, x11ActiveWindowMalformed
	case C.int(C.NERU_X11_ACTIVE_WINDOW_QUERY_FAILED):
		return 0, x11ActiveWindowQueryFailed
	default:
		// An unclassified result is a failure, so the caller surfaces it.
		return 0, x11ActiveWindowQueryFailed
	}
}

func x11FocusedApplicationPID() (int, error) {
	display, err := x11OpenDisplay()
	if err != nil {
		return 0, err
	}
	defer C.neru_x11_close_display(display)

	window, result := x11ActiveWindowQuery(display)

	queryErr := x11ActiveWindowQueryError(result)
	if queryErr != nil {
		return 0, queryErr
	}

	var pid C.ulong

	pidErr := x11WindowPIDError(x11WindowPIDQuery(display, window, &pid))
	if pidErr != nil {
		return 0, pidErr
	}

	return int(pid), nil
}

// x11WindowPIDQuery reads _NET_WM_PID off window and maps the C result code.
func x11WindowPIDQuery(display *C.Display, window C.Window, pid *C.ulong) x11WindowPIDResult {
	switch C.neru_x11_get_window_pid(display, window, pid) {
	case C.int(C.NERU_X11_WINDOW_PID_OK):
		return x11WindowPIDFound
	case C.int(C.NERU_X11_WINDOW_PID_ABSENT):
		return x11WindowPIDAbsent
	case C.int(C.NERU_X11_WINDOW_PID_WINDOW_GONE):
		return x11WindowPIDWindowGone
	case C.int(C.NERU_X11_WINDOW_PID_QUERY_FAILED):
		return x11WindowPIDQueryFailed
	case C.int(C.NERU_X11_WINDOW_PID_MALFORMED):
		return x11WindowPIDMalformed
	default:
		// An unclassified result is a failure, so the caller surfaces it.
		return x11WindowPIDQueryFailed
	}
}

// x11FocusedAppID returns the active window's WM_CLASS class, used as the
// per-app bundle ID. false when DISPLAY is unset, no window is active, or
// there's no WM_CLASS. The app watcher treats all of those the same.
func x11FocusedAppID() (string, bool) {
	appID, _, ok := x11FocusedAppIdentity()

	return appID, ok
}

// x11FocusedAppIdentity reads the active window's WM_CLASS and title over one
// connection. The title (_NET_WM_NAME, else WM_NAME) may be empty.
func x11FocusedAppIdentity() (string, string, bool) {
	display, err := x11OpenDisplay()
	if err != nil {
		return "", "", false
	}
	defer C.neru_x11_close_display(display)

	window, result := x11ActiveWindowQuery(display)
	if result != x11ActiveWindowFound {
		return "", "", false
	}

	className := C.neru_x11_get_window_class(display, window)
	if className == nil {
		return "", "", false
	}
	defer C.free(unsafe.Pointer(className))

	appID := C.GoString(className)
	if appID == "" {
		return "", "", false
	}

	var title string

	if cTitle := C.neru_x11_get_window_title(display, window); cTitle != nil {
		title = C.GoString(cTitle)

		C.free(unsafe.Pointer(cTitle))
	}

	return appID, title, true
}

var (
	x11FocusMonitorMu   sync.Mutex
	x11FocusMonitorInst *C.NeruX11FocusMonitor
)

// x11FocusEventFD starts the focus monitor if needed and returns an fd that
// turns readable when the active window changes. ok is false without X11. The
// monitor owns the fd, so never close it.
func x11FocusEventFD() (int, bool) {
	x11FocusMonitorMu.Lock()
	defer x11FocusMonitorMu.Unlock()

	if x11FocusMonitorInst == nil {
		x11FocusMonitorInst = C.neru_x11_focus_monitor_start()
		if x11FocusMonitorInst == nil {
			return -1, false
		}
	}

	fd := C.neru_x11_focus_monitor_fd(x11FocusMonitorInst)
	if fd < 0 {
		return -1, false
	}

	return int(fd), true
}

var (
	x11ScreenMonitorMu   sync.Mutex
	x11ScreenMonitorInst *C.NeruX11ScreenMonitor
)

// x11ScreenEventFD starts the RandR monitor if needed and returns an fd that
// turns readable when the display layout changes. ok is false without X11 or
// RandR. The monitor owns the fd, so never close it.
func x11ScreenEventFD() (int, bool) {
	x11ScreenMonitorMu.Lock()
	defer x11ScreenMonitorMu.Unlock()

	if x11ScreenMonitorInst == nil {
		x11ScreenMonitorInst = C.neru_x11_screen_monitor_start()
		if x11ScreenMonitorInst == nil {
			return -1, false
		}
	}

	fd := C.neru_x11_screen_monitor_fd(x11ScreenMonitorInst)
	if fd < 0 {
		return -1, false
	}

	return int(fd), true
}

// x11FocusedWindowBounds returns the focused window's global bounds via
// _NET_ACTIVE_WINDOW. found=false with nil error means nothing has focus. A
// failed query is an error.
func x11FocusedWindowBounds() (image.Rectangle, bool, error) {
	display, err := x11OpenDisplay()
	if err != nil {
		return image.Rectangle{}, false, err
	}
	defer C.neru_x11_close_display(display)

	window, result := x11ActiveWindowQuery(display)

	readGeometry, queryErr := x11ShouldReadWindowGeometry(result)
	if queryErr != nil {
		return image.Rectangle{}, false, queryErr
	}

	if !readGeometry {
		return image.Rectangle{}, false, nil
	}

	var posX, posY, width, height C.int
	if C.neru_x11_get_window_bounds(display, window, &posX, &posY, &width, &height) == 0 {
		return image.Rectangle{}, false, x11WindowGeometryError()
	}

	return image.Rect(
		int(posX),
		int(posY),
		int(posX+width),
		int(posY+height),
	), true, nil
}

func x11Monitors() ([]x11Monitor, error) {
	display, err := x11OpenDisplay()
	if err != nil {
		return nil, err
	}
	defer C.neru_x11_close_display(display)

	var count C.int
	raw := C.neru_x11_get_monitors(display, &count)
	if raw == nil || count == 0 {
		return nil, derrors.New(
			derrors.CodeActionFailed,
			"failed to enumerate X11 monitors via XRandR",
		)
	}
	defer C.neru_x11_free_monitors(raw, count)

	monitors := make([]x11Monitor, 0, int(count))
	rawSlice := unsafe.Slice(raw, int(count))
	for _, monitor := range rawSlice {
		name := ""
		if monitor.name != nil {
			name = C.GoString(monitor.name)
		}
		if name == "" {
			name = fmt.Sprintf("monitor-%d", len(monitors)+1)
		}

		monitors = append(monitors, x11Monitor{
			Name: name,
			Bounds: image.Rect(
				int(monitor.x),
				int(monitor.y),
				int(monitor.x+monitor.width),
				int(monitor.y+monitor.height),
			),
			Primary: monitor.primary != 0,
		})
	}

	return monitors, nil
}

func x11ActiveScreenBounds() (image.Rectangle, error) {
	monitors, err := x11Monitors()
	if err != nil {
		return image.Rectangle{}, err
	}

	cursor, err := x11CursorPosition()
	if err != nil {
		return image.Rectangle{}, err
	}

	for _, monitor := range monitors {
		if cursor.In(monitor.Bounds) {
			return monitor.Bounds, nil
		}
	}

	for _, monitor := range monitors {
		if monitor.Primary {
			return monitor.Bounds, nil
		}
	}

	return monitors[0].Bounds, nil
}

func x11Screens() ([]ports.Screen, error) {
	monitors, err := x11Monitors()
	if err != nil {
		return nil, err
	}

	screens := make([]ports.Screen, 0, len(monitors))
	for _, monitor := range monitors {
		screens = append(screens, ports.Screen{Name: monitor.Name, Bounds: monitor.Bounds})
	}

	return screens, nil
}

// xwaylandDiscoveryTimeout caps the wait for the pointer to enter the
// discovery window.
const xwaylandDiscoveryTimeout = 120 * time.Millisecond

// xwaylandRefreshCursorPosition relearns the cursor position on GNOME and
// copies it into the wlroots cursor cache. XQueryPointer only knows where the
// pointer last left an X window, so it maps an override-redirect input window.
// Mutter's X root matches the logical layout (docs/guide/linux-desktops.md).
// Finding nothing is an error.
func xwaylandRefreshCursorPosition(ctx context.Context) error {
	timeout := xwaylandDiscoveryTimeout
	if deadline, ok := ctx.Deadline(); ok {
		timeout = min(timeout, time.Until(deadline))
	}

	if timeout <= 0 {
		return context.DeadlineExceeded
	}

	display, err := x11OpenDisplay()
	if err != nil {
		return err
	}
	defer C.neru_x11_close_display(display)

	var posX, posY C.int
	if C.neru_x11_discover_pointer(display, C.int(timeout/time.Millisecond), &posX, &posY) == 0 {
		return derrors.New(
			derrors.CodeActionFailed,
			"failed to discover the pointer position through Xwayland",
		)
	}

	return wlrootsSetCursor(image.Pt(int(posX), int(posY)))
}

// x11DisplayScale is the desktop-wide Xft.dpi factor, 1 when unset.
func x11DisplayScale() (float64, error) {
	display, err := x11OpenDisplay()
	if err != nil {
		return 0, err
	}
	defer C.neru_x11_close_display(display)

	return float64(C.neru_x11_display_scale(display)), nil
}
