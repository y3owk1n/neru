//go:build windows

package windows

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/ports"
)

// Low-level Win32 helpers for screen, cursor, window, and process queries.
// Does not implement ports.SystemPort. system.go delegates here.
const (
	cchDeviceName                  = 32
	processQueryLimitedInformation = 0x1000
	processNameWin32               = 0
	monitorDefaultToNearest        = 2
)

type monitorInfoEx struct {
	cbSize    uint32
	rcMonitor windows.Rect
	rcWork    windows.Rect
	dwFlags   uint32
	szDevice  [cchDeviceName]uint16
}

type displayDevice struct {
	cb           uint32
	deviceName   [cchDeviceName]uint16
	deviceString [128]uint16
	stateFlags   uint32
	deviceID     [128]uint16
	deviceKey    [128]uint16
}

type displayMonitor struct {
	name   string
	device string
	bounds image.Rectangle
}

type winPoint struct {
	x int32
	y int32
}

// dwmExtendedFrameBounds is DWMWA_EXTENDED_FRAME_BOUNDS, the visible frame
// without the invisible resize borders.
const dwmExtendedFrameBounds = 9

// dwmCloaked is DWMWA_CLOAKED, nonzero while DWM hides a window Win32 reports
// visible.
const dwmCloaked = 14

// dwmTransitionsForceDisabled is DWMWA_TRANSITIONS_FORCEDISABLED, which turns
// off show and hide fades.
const dwmTransitionsForceDisabled = 3

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	dwmapi = windows.NewLazySystemDLL("dwmapi.dll")

	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")

	procGetCursorPos        = user32.NewProc("GetCursorPos")
	procSetCursorPos        = user32.NewProc("SetCursorPos")
	procGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	procGetWindowRect       = user32.NewProc("GetWindowRect")
	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procMonitorFromPoint    = user32.NewProc("MonitorFromPoint")
	procEnumDisplayDevicesW = user32.NewProc("EnumDisplayDevicesW")
)

var errNoMonitors = errors.New("EnumDisplayMonitors: no monitors found")

func win32Bool(ret uintptr, err error) error {
	if ret == 0 {
		if err != nil && !errors.Is(err, syscall.Errno(0)) {
			return err
		}

		return syscall.EINVAL
	}

	return nil
}

func rectToImage(rect windows.Rect) image.Rectangle {
	return image.Rect(
		int(rect.Left),
		int(rect.Top),
		int(rect.Right),
		int(rect.Bottom),
	)
}

func cursorPosition() (image.Point, error) {
	var position winPoint

	ret, _, err := procGetCursorPos.Call(uintptr(unsafe.Pointer(&position)))

	callErr := win32Bool(ret, err)
	if callErr != nil {
		return image.Point{}, fmt.Errorf("GetCursorPos: %w", callErr)
	}

	return image.Point{X: int(position.x), Y: int(position.y)}, nil
}

// moveCursorTo warps the cursor to point, or glides (dragGlideTo) while a
// button is held, since apps only see a drag from relative motion. The smooth
// cursor animator calls dragStepTo directly.
func moveCursorTo(point image.Point) error {
	if heldButtons.AnyDown() {
		return dragGlideTo(point)
	}

	return warpCursor(point)
}

// warpCursor calls SetCursorPos. While a button is held it then injects a
// move (dragMotionTo) so the pointer redraws. The redraw is best effort.
func warpCursor(point image.Point) error {
	ret, _, err := procSetCursorPos.Call(uintptr(point.X), uintptr(point.Y))

	callErr := win32Bool(ret, err)
	if callErr != nil {
		return fmt.Errorf("SetCursorPos: %w", callErr)
	}

	if heldButtons.AnyDown() {
		_ = dragMotionTo(point)
	}

	return nil
}

func getMonitorInfo(hMonitor windows.Handle) (monitorInfoEx, error) {
	var info monitorInfoEx

	info.cbSize = uint32(unsafe.Sizeof(info))

	ret, _, err := procGetMonitorInfoW.Call(
		uintptr(hMonitor),
		uintptr(unsafe.Pointer(&info)),
	)

	callErr := win32Bool(ret, err)
	if callErr != nil {
		return monitorInfoEx{}, fmt.Errorf("GetMonitorInfoW: %w", callErr)
	}

	return info, nil
}

func monitorFriendlyName(deviceName string) string {
	var adapter displayDevice

	adapter.cb = uint32(unsafe.Sizeof(adapter))

	adapterName, err := windows.UTF16PtrFromString(deviceName)
	if err != nil {
		return deviceName
	}

	for monitorIndex := uint32(0); ; monitorIndex++ {
		var monitor displayDevice

		monitor.cb = uint32(unsafe.Sizeof(monitor))

		ret, _, _ := procEnumDisplayDevicesW.Call(
			uintptr(unsafe.Pointer(adapterName)),
			uintptr(monitorIndex),
			uintptr(unsafe.Pointer(&monitor)),
			0,
		)
		if ret == 0 {
			break
		}

		if monitor.stateFlags&0x1 == 0 { // DISPLAY_DEVICE_ACTIVE
			continue
		}

		name := windows.UTF16ToString(monitor.deviceString[:])
		if name != "" {
			return name
		}
	}

	var device displayDevice

	device.cb = uint32(unsafe.Sizeof(device))

	ret, _, _ := procEnumDisplayDevicesW.Call(
		uintptr(unsafe.Pointer(adapterName)),
		0,
		uintptr(unsafe.Pointer(&device)),
		0,
	)
	if ret != 0 {
		if name := windows.UTF16ToString(device.deviceString[:]); name != "" {
			return name
		}
	}

	return deviceName
}

type monitorEnumState struct {
	monitors []displayMonitor
}

var (
	// monitorEnumMu serializes enumeration passes. It's held across the whole
	// EnumDisplayMonitors call (the callback runs synchronously) to guard the
	// shared collector. Not reentrant, so code reached from the callback must
	// not enumerate again.
	monitorEnumMu sync.Mutex

	// monitorEnumTarget is where collectMonitor appends, set by the pass
	// holding monitorEnumMu. The callback is allocated once, so it can't
	// capture per-call state.
	monitorEnumTarget *monitorEnumState

	// monitorEnumProcPtr is the MONITORENUMPROC, allocated once. Go never
	// frees syscall.NewCallback slots and has only 2000
	// (runtime/zcallback_windows.go), so a per-call closure would eventually
	// crash the daemon with an unrecoverable "too many callback functions".
	monitorEnumProcPtr = sync.OnceValue(func() uintptr {
		return syscall.NewCallback(collectMonitor)
	})
)

// collectMonitor is the MONITORENUMPROC, called once per monitor. It appends
// to the installed collector. It always returns 1 so an unreadable monitor or
// a nil target skips just that monitor.
func collectMonitor(hMonitor uintptr, _ uintptr, _ uintptr, _ uintptr) uintptr {
	if monitorEnumTarget == nil {
		return 1
	}

	info, err := getMonitorInfo(windows.Handle(hMonitor))
	if err != nil {
		return 1
	}

	deviceName := windows.UTF16ToString(info.szDevice[:])
	monitorEnumTarget.monitors = append(monitorEnumTarget.monitors, displayMonitor{
		name:   monitorFriendlyName(deviceName),
		device: deviceName,
		bounds: rectToImage(info.rcMonitor),
	})

	return 1
}

func enumerateMonitors() ([]displayMonitor, error) {
	monitors, err := runMonitorEnumeration()
	if err != nil {
		return nil, err
	}

	if len(monitors) == 0 {
		return nil, errNoMonitors
	}

	return monitors, nil
}

// runMonitorEnumeration runs one EnumDisplayMonitors pass and returns the
// monitors. Its defers release the lock and the target together on every
// path, panics included.
func runMonitorEnumeration() ([]displayMonitor, error) {
	state := &monitorEnumState{}

	monitorEnumMu.Lock()

	defer func() {
		monitorEnumTarget = nil

		monitorEnumMu.Unlock()
	}()

	monitorEnumTarget = state

	ret, _, err := procEnumDisplayMonitors.Call(
		0,
		0,
		monitorEnumProcPtr(),
		0,
	)

	callErr := win32Bool(ret, err)
	if callErr != nil {
		return nil, fmt.Errorf("EnumDisplayMonitors: %w", callErr)
	}

	return state.monitors, nil
}

func activeScreenBounds() (image.Rectangle, error) {
	cursor, err := cursorPosition()
	if err == nil {
		ret, _, pointErr := procMonitorFromPoint.Call(
			packMonitorPoint(cursor),
			uintptr(monitorDefaultToNearest),
		)
		if ret != 0 {
			info, infoErr := getMonitorInfo(windows.Handle(ret))
			if infoErr == nil {
				return rectToImage(info.rcMonitor), nil
			}
		} else if pointErr != nil && !errors.Is(pointErr, syscall.Errno(0)) {
			return image.Rectangle{}, fmt.Errorf("MonitorFromPoint: %w", pointErr)
		}
	}

	monitors, err := enumerateMonitors()
	if err != nil {
		return image.Rectangle{}, err
	}

	return monitors[0].bounds, nil
}

func packMonitorPoint(point image.Point) uintptr {
	return uintptr(uint64(uint32(point.X)) | uint64(uint32(point.Y))<<32)
}

// screens is the port's view of one enumeration pass. Names are the driver's
// model string, often "Generic PnP Monitor". Repeated names get the device
// name as a suffix, such as "(DISPLAY5)", so `move_monitor --name` can tell
// them apart.
func screens() ([]ports.Screen, error) {
	monitors, err := enumerateMonitors()
	if err != nil {
		return nil, err
	}

	return uniquelyNamedScreens(monitors), nil
}

// uniquelyNamedScreens applies the naming rule on screens. Split out for tests.
func uniquelyNamedScreens(monitors []displayMonitor) []ports.Screen {
	seen := make(map[string]int, len(monitors))
	for _, monitor := range monitors {
		seen[strings.ToLower(monitor.name)]++
	}

	result := make([]ports.Screen, 0, len(monitors))
	for _, monitor := range monitors {
		name := monitor.name
		if seen[strings.ToLower(name)] > 1 {
			name = name + " (" + strings.TrimPrefix(monitor.device, `\\.\`) + ")"
		}

		result = append(result, ports.Screen{Name: name, Bounds: monitor.bounds})
	}

	return result
}

func foregroundWindowHandle() (windows.HWND, error) {
	return usableWindowHandle(windows.GetForegroundWindow())
}

// usableWindowHandle rejects handles that mean no app has focus: null, not a
// window, the desktop, or cloaked. The shell leaves Search and Start in the
// foreground, cloaked, after they're dismissed.
func usableWindowHandle(hwnd windows.HWND) (windows.HWND, error) {
	if hwnd == 0 {
		return 0, derrors.New(derrors.CodeElementNotFound, "no foreground window")
	}

	if !windows.IsWindow(hwnd) {
		return 0, derrors.New(derrors.CodeElementNotFound, "foreground handle is not a window")
	}

	desktop := windows.GetDesktopWindow()
	if hwnd == desktop {
		return 0, derrors.New(derrors.CodeElementNotFound, "desktop is focused")
	}

	if windowCloaked(hwnd) {
		return 0, derrors.New(derrors.CodeElementNotFound, "foreground window is cloaked")
	}

	return hwnd, nil
}

// windowCloaked reports whether DWM hides hwnd. A failed query means not
// cloaked.
func windowCloaked(hwnd windows.HWND) bool {
	var cloaked uint32

	result, _, _ := procDwmGetWindowAttribute.Call(
		uintptr(hwnd),
		dwmCloaked,
		uintptr(unsafe.Pointer(&cloaked)),
		unsafe.Sizeof(cloaked),
	)

	return result == 0 && cloaked != 0
}

func focusedWindowBounds() (image.Rectangle, bool, error) {
	hwnd, err := foregroundWindowHandle()
	if err != nil {
		if derrors.IsCode(err, derrors.CodeElementNotFound) {
			return image.Rectangle{}, false, nil
		}

		return image.Rectangle{}, false, err
	}

	if !windows.IsWindowVisible(hwnd) {
		return image.Rectangle{}, false, nil
	}

	rect, err := visibleWindowRect(hwnd)
	if err != nil {
		return image.Rectangle{}, false, err
	}

	return clipToScreen(rect)
}

// visibleWindowRect is the visible frame of hwnd in physical pixels. It asks
// DWM's extended frame bounds first, since GetWindowRect includes 7 or 8 px
// invisible borders. GetWindowRect is used when the DWM call fails.
func visibleWindowRect(hwnd windows.HWND) (image.Rectangle, error) {
	var rect windows.Rect

	result, _, _ := procDwmGetWindowAttribute.Call(
		uintptr(hwnd),
		dwmExtendedFrameBounds,
		uintptr(unsafe.Pointer(&rect)),
		unsafe.Sizeof(rect),
	)
	if result == 0 && rect.Right > rect.Left && rect.Bottom > rect.Top {
		return rectToImage(rect), nil
	}

	ret, _, err := procGetWindowRect.Call(
		uintptr(hwnd),
		uintptr(unsafe.Pointer(&rect)),
	)

	callErr := win32Bool(ret, err)
	if callErr != nil {
		return image.Rectangle{}, fmt.Errorf("GetWindowRect: %w", callErr)
	}

	return rectToImage(rect), nil
}

// clipToScreen intersects a window rectangle with the virtual screen. The
// GetWindowRect fallback overhangs, and screen capture refuses regions off
// screen. Clipping to the whole desktop keeps both halves of a window across
// a monitor seam. A window fully off screen reads as no focused window.
func clipToScreen(rect image.Rectangle) (image.Rectangle, bool, error) {
	desktop, err := virtualScreenBounds()
	if err != nil {
		return image.Rectangle{}, false, err
	}

	clipped := rect.Intersect(desktop)
	if clipped.Empty() {
		return image.Rectangle{}, false, nil
	}

	return clipped, true, nil
}

// ForegroundWindowHandle returns the foreground top-level window for
// accessibility enumeration. The bool is false when none is usable, such as
// when the desktop has focus.
func ForegroundWindowHandle() (uintptr, bool) {
	hwnd, err := foregroundWindowHandle()
	if err != nil {
		return 0, false
	}

	return uintptr(hwnd), true
}

// WindowFrame returns the visible frame of hwnd clipped to the desktop, in
// physical pixels, or the empty rectangle when the window has none on screen.
func WindowFrame(hwnd uintptr) image.Rectangle {
	rect, err := visibleWindowRect(windows.HWND(hwnd))
	if err != nil {
		return image.Rectangle{}
	}

	clipped, _, _ := clipToScreen(rect)

	return clipped
}

func focusedApplicationPID() (int, error) {
	hwnd, err := foregroundWindowHandle()
	if err != nil {
		return 0, err
	}

	return windowProcessID(hwnd)
}

// windowProcessID returns the PID owning hwnd.
func windowProcessID(hwnd windows.HWND) (int, error) {
	var pid uint32

	_, err := windows.GetWindowThreadProcessId(hwnd, &pid)
	if err != nil {
		return 0, fmt.Errorf("GetWindowThreadProcessId: %w", err)
	}

	if pid == 0 {
		return 0, derrors.New(derrors.CodeElementNotFound, "foreground window has no process id")
	}

	return int(pid), nil
}

func processImagePath(pid int) (string, error) {
	if pid <= 0 {
		return "", derrors.New(derrors.CodeInvalidInput, "invalid process id")
	}

	handle, err := windows.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return "", fmt.Errorf("OpenProcess: %w", err)
	}

	defer func() { _ = windows.CloseHandle(handle) }()

	buf := make([]uint16, windows.MAX_PATH)

	size := uint32(len(buf))

	err = windows.QueryFullProcessImageName(
		handle,
		processNameWin32,
		&buf[0],
		&size,
	)
	if err != nil {
		return "", fmt.Errorf("QueryFullProcessImageName: %w", err)
	}

	return windows.UTF16ToString(buf[:size]), nil
}

func applicationNameByPID(pid int) (string, error) {
	path, err := processImagePath(pid)
	if err != nil {
		return "", err
	}

	return applicationNameFromPath(path), nil
}

// applicationNameFromPath returns an executable's base name without extension.
func applicationNameFromPath(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func applicationBundleIDByPID(pid int) (string, error) {
	path, err := processImagePath(pid)
	if err != nil {
		return "", err
	}

	return path, nil
}
