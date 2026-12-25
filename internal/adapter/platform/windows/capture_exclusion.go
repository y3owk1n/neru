//go:build windows

package windows

import (
	"context"
	"image"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/windows"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Screen captures include Neru's windows, so a pixel detector would read the
// overlay. Windows 10 2004 added a display affinity that drops a window from
// captures while it stays on screen. Each capture sets it on every Neru window,
// waits for the compositor, reads, then clears it, so screen shares still see
// the windows. Hiding from screen shares keeps the affinity set permanently.
const (
	wdaNone               = 0x00000000
	wdaExcludeFromCapture = 0x00000011

	// excludeFromCaptureBuild is Windows 10 2004, the first build that honors
	// wdaExcludeFromCapture.
	excludeFromCaptureBuild = 19041
)

var (
	procSetWindowDisplayAffinity = user32.NewProc("SetWindowDisplayAffinity")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procDwmFlush                 = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmFlush")

	// ownWindows holds every top-level window Neru shows.
	ownWindows sync.Map

	// captureMu serializes captures so one clearing the affinity can't uncover
	// windows while another reads.
	captureMu sync.Mutex

	supportsExclusion = sync.OnceValue(func() bool {
		return windows.RtlGetVersion().BuildNumber >= excludeFromCaptureBuild
	})

	// exclusionRefused is set once a live window refuses the affinity. After
	// that CaptureExcludesOwnWindows is false and callers hide their drawing
	// first.
	exclusionRefused atomic.Bool

	// hiddenFromCapture means the overlay is hidden from screen shares, so
	// every Neru window keeps the affinity. affinityMu serializes flag changes
	// with window registration so a new window can't miss one. It's a leaf
	// lock, taken after captureMu.
	hiddenFromCapture atomic.Bool
	affinityMu        sync.Mutex
)

// CaptureExcludesOwnWindows reports whether CaptureScreenRegion leaves Neru's
// windows out. Needs Windows 10 2004 or later and every window accepting the
// affinity.
func CaptureExcludesOwnWindows() bool {
	return supportsExclusion() && !exclusionRefused.Load()
}

func registerOwnWindow(hwnd uintptr) {
	affinityMu.Lock()
	defer affinityMu.Unlock()

	ownWindows.Store(hwnd, struct{}{})

	if hiddenFromCapture.Load() {
		excludeFromCapture(hwnd)
	}
}

// excludeFromCapture keeps hwnd out of captures and reports whether a live
// window refused. A refusal turns CaptureExcludesOwnWindows false.
func excludeFromCapture(hwnd uintptr) bool {
	ret, _, _ := procSetWindowDisplayAffinity.Call(hwnd, wdaExcludeFromCapture)
	if ret != 0 {
		return false
	}

	if live, _, _ := procIsWindow.Call(hwnd); live == 0 {
		return false
	}

	exclusionRefused.Store(true)

	return true
}

// SetOwnWindowsHiddenFromCapture hides every Neru window from captures, screen
// shares and recordings, or shows them again. They stay on screen either way.
// Needs Windows 10 2004. Older builds read the affinity as WDA_MONITOR and
// would black out the share, so hiding returns CodeNotSupported there. Also
// errors when a window refuses the affinity.
//
// Waits one compositor frame when a visible window changed, so a capture queued
// on captureMu sees the change.
func SetOwnWindowsHiddenFromCapture(hidden bool) error {
	if !supportsExclusion() && hidden {
		return derrors.New(
			derrors.CodeNotSupported,
			"hiding windows from screen captures needs Windows 10 version 2004",
		)
	}

	if !supportsExclusion() {
		return nil
	}

	captureMu.Lock()
	defer captureMu.Unlock()

	affinityMu.Lock()
	defer affinityMu.Unlock()

	hiddenFromCapture.Store(hidden)

	var refused, anyVisible bool

	ownWindows.Range(func(key, _ any) bool {
		hwnd, _ := key.(uintptr)
		if hidden {
			refused = excludeFromCapture(hwnd) || refused
		} else {
			discardCall(procSetWindowDisplayAffinity.Call(hwnd, wdaNone))
		}

		if visible, _, _ := procIsWindowVisible.Call(hwnd); visible != 0 {
			anyVisible = true
		}

		return true
	})

	if anyVisible {
		discardCall(procDwmFlush.Call())
	}

	if refused {
		return derrors.New(
			derrors.CodeActionFailed,
			"a window refused to be hidden from screen captures",
		)
	}

	return nil
}

func unregisterOwnWindow(hwnd uintptr) {
	ownWindows.Delete(hwnd)
}

// withOwnWindowsExcluded runs capture with every Neru window excluded. Hidden
// windows get the affinity too, in case one appears mid capture. It waits a
// compositor frame only when a window is visible. A live window that refuses
// shows up in the capture and turns CaptureExcludesOwnWindows false for good.
//
// Rechecks ctx after taking the lock since the deadline can pass while queued.
func withOwnWindowsExcluded(
	ctx context.Context,
	capture func() (*image.RGBA, error),
) (*image.RGBA, error) {
	if !supportsExclusion() {
		return capture()
	}

	captureMu.Lock()
	defer captureMu.Unlock()

	err := ctx.Err()
	if err != nil {
		return nil, derrors.Wrap(err, derrors.CodeContextCanceled, "screen capture canceled")
	}

	// Already excluded. Clearing the affinity afterwards would expose them to
	// screen shares.
	if hiddenFromCapture.Load() {
		return capture()
	}

	var (
		excluded   []uintptr
		anyVisible bool
	)

	ownWindows.Range(func(key, _ any) bool {
		hwnd, _ := key.(uintptr)

		ret, _, _ := procSetWindowDisplayAffinity.Call(hwnd, wdaExcludeFromCapture)
		if ret == 0 {
			if live, _, _ := procIsWindow.Call(hwnd); live != 0 {
				exclusionRefused.Store(true)
			}

			return true
		}

		excluded = append(excluded, hwnd)

		if visible, _, _ := procIsWindowVisible.Call(hwnd); visible != 0 {
			anyVisible = true
		}

		return true
	})

	defer func() {
		for _, hwnd := range excluded {
			discardCall(procSetWindowDisplayAffinity.Call(hwnd, wdaNone))
		}
	}()

	// The affinity applies at the next composition. Wait for it.
	if anyVisible {
		discardCall(procDwmFlush.Call())
	}

	return capture()
}
