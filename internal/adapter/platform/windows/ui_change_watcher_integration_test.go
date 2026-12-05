//go:build integration && windows

package windows

import (
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procSetWindowTextW = user32.NewProc("SetWindowTextW")

const (
	wsChild               = 0x40000000
	uiChangeReportTimeout = 2 * time.Second
	uiChangeSilence       = 500 * time.Millisecond
)

// TestUIChangeWatcher_ReportsWindowsButNotText drives the real WinEvent hook
// against this process. A child control created in a watched process is a
// change, retitling a window is not, and nothing is reported once the watch
// stops.
func TestUIChangeWatcher_ReportsWindowsButNotText(t *testing.T) {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	parent := createTestWindow(t, "neru-ui-change")

	changes := make(chan struct{}, 16)

	watcher, err := StartUIChangeWatcher(func() {
		select {
		case changes <- struct{}{}:
		default:
		}
	})
	if err != nil {
		t.Fatalf("StartUIChangeWatcher: %v", err)
	}

	t.Cleanup(watcher.Stop)

	watcher.watching.Store(true)
	watcher.post(1, windows.GetCurrentProcessId())
	time.Sleep(uiChangeSilence)
	drain(changes)

	createChildOfClass(t, parent, "BUTTON")
	expectChange(t, changes, "a child control created")

	time.Sleep(uiChangeQuiet)
	drain(changes)

	title, _ := windows.UTF16PtrFromString("renamed")
	discardCall(procSetWindowTextW.Call(parent, uintptr(unsafe.Pointer(title))))
	expectSilence(t, changes, "a window retitled")

	watcher.Unwatch()
	time.Sleep(uiChangeSilence)
	drain(changes)

	createChildOfClass(t, parent, "BUTTON")
	expectSilence(t, changes, "a child control created after the watch stopped")
}

// TestAccessibleRole_ReadsTheRoleOfAControl runs the COM role lookup the
// classifier makes, VARIANT passing included, against two controls whose
// roles are fixed.
func TestAccessibleRole_ReadsTheRoleOfAControl(t *testing.T) {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitialize.Call(0, coinitMultithreaded)
	if int32(hr) < 0 {
		t.Fatalf("CoInitializeEx: %#x", hr)
	}

	defer discardCall(procCoUninit.Call())

	parent := createTestWindow(t, "neru-ui-role")

	for _, control := range []struct {
		class string
		want  int32
	}{
		{"BUTTON", roleSystemPushButton},
		{"STATIC", roleSystemStaticText},
	} {
		hwnd := createChildOfClass(t, parent, control.class)

		if got := accessibleRole(uiEvent{hwnd: hwnd, object: objidClient}); got != control.want {
			t.Errorf("role of a %s = %#x, want %#x", control.class, got, control.want)
		}
	}
}

func createChildOfClass(t *testing.T, parent uintptr, class string) uintptr {
	t.Helper()

	className, _ := windows.UTF16PtrFromString(class)

	child, _, callErr := procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(className)), 0, wsChild|wsVisible,
		0, 0, testWindowSize/2, testWindowSize/4, parent, 0, moduleHandle(), 0,
	)
	if child == 0 {
		t.Fatalf("CreateWindowExW(%s): %v", class, callErr)
	}

	pumpMessages()

	return child
}

func expectChange(t *testing.T, changes chan struct{}, what string) {
	t.Helper()

	select {
	case <-changes:
	case <-time.After(uiChangeReportTimeout):
		t.Fatalf("%s reported no change within %v", what, uiChangeReportTimeout)
	}
}

func expectSilence(t *testing.T, changes chan struct{}, what string) {
	t.Helper()

	pumpMessages()

	select {
	case <-changes:
		t.Fatalf("%s reported a change", what)
	case <-time.After(uiChangeSilence):
	}
}

func drain(changes chan struct{}) {
	for {
		select {
		case <-changes:
		default:
			return
		}
	}
}
