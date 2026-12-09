//go:build windows

package windows

import (
	"image"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The process is per-monitor-v2 DPI aware (manifest embedded by go-winres), so
// Windows passes physical pixels and config sizes are physical too. The overlay
// scales by the monitor's effective DPI so sizes match macOS and X11.
const (
	// mdtEffectiveDPI is MDT_EFFECTIVE_DPI, the DPI set by the user's scaling
	// percentage.
	mdtEffectiveDPI = 0
	// baseDPI is the 100% scale Windows measures fonts against.
	baseDPI = 96.0
)

var (
	shcore               = windows.NewLazySystemDLL("shcore.dll")
	procGetDpiForMonitor = shcore.NewProc("GetDpiForMonitor")
)

// DPIScaleAt returns the scale factor of the monitor nearest point, 1 at
// 100% and 1.5 at 150%. Returns 1 when the monitor or DPI can't be read.
func DPIScaleAt(point image.Point) float64 {
	hMonitor, _, _ := procMonitorFromPoint.Call(
		packMonitorPoint(point),
		uintptr(monitorDefaultToNearest),
	)
	if hMonitor == 0 {
		return 1
	}

	return monitorDPIScale(hMonitor)
}

// MonitorBoundsAt returns the bounds of the monitor nearest point, or an empty
// rectangle when it can't be read.
func MonitorBoundsAt(point image.Point) image.Rectangle {
	hMonitor, _, _ := procMonitorFromPoint.Call(
		packMonitorPoint(point),
		uintptr(monitorDefaultToNearest),
	)
	if hMonitor == 0 {
		return image.Rectangle{}
	}

	info, err := getMonitorInfo(windows.Handle(hMonitor))
	if err != nil {
		return image.Rectangle{}
	}

	return rectToImage(info.rcMonitor)
}

// monitorDPIScale returns hMonitor's effective DPI over 96, or 1 when
// GetDpiForMonitor is unavailable (before Windows 8.1) or fails.
func monitorDPIScale(hMonitor uintptr) float64 {
	if procGetDpiForMonitor.Find() != nil {
		return 1
	}

	var dpiX, dpiY uint32

	result, _, _ := procGetDpiForMonitor.Call(
		hMonitor,
		uintptr(mdtEffectiveDPI),
		uintptr(unsafe.Pointer(&dpiX)),
		uintptr(unsafe.Pointer(&dpiY)),
	)
	if result != 0 || dpiX == 0 {
		return 1
	}

	return float64(dpiX) / baseDPI
}
