//go:build windows

package windows

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Display configuration changes via a hidden top-level window.
//
// WM_DISPLAYCHANGE is broadcast to top-level windows on resolution, layout or
// monitor changes, and WM_DPICHANGED goes to a window whose monitor DPI
// changes. Both need an HWND, so the watcher creates a hidden popup with a
// dedicated locked pump (doc.go). It must run while no mode is active too.
//
// The callback runs on the pump thread. It must not block or take a lock
// anything on this thread could be waiting for.
const (
	wmDisplayChange = 0x007E
	wmDPIChanged    = 0x02E0

	displayWatcherClassName = "NeruDisplayWatcher"
)

var (
	// activeDisplayWatcher is the watcher displayWndProc dispatches to.
	// Atomic because each watcher sets and clears it on its own pump thread,
	// and a new watcher can start before an old one's thread exits.
	activeDisplayWatcher atomic.Pointer[DisplayWatcher]

	// displayWndProcPtr is allocated once per process. Callback slots are
	// never freed and capped at 2000 (see keyboardHookProcPtr).
	displayWndProcPtr = sync.OnceValue(func() uintptr {
		return syscall.NewCallback(displayWndProc)
	})

	displayClassOnce sync.Once
	errDisplayClass  error
)

var (
	errDisplayWatcherCallbackNil = errors.New("display watcher callback is nil")
	errDisplayWindowCreateFailed = errors.New(
		"CreateWindowExW failed: display watcher window not created",
	)
)

// DisplayWatcher delivers display configuration changes to a callback.
type DisplayWatcher struct {
	callback func()
	hwnd     uintptr
	threadID uint32
	stopOnce sync.Once
	doneCh   chan struct{}
	startErr chan error
}

// StartDisplayWatcher creates the hidden window on a dedicated message loop
// thread and calls callback there on WM_DISPLAYCHANGE or WM_DPICHANGED.
// Returns once the window exists, or the creation error.
func StartDisplayWatcher(callback func()) (*DisplayWatcher, error) {
	if callback == nil {
		return nil, errDisplayWatcherCallbackNil
	}

	watcher := &DisplayWatcher{
		callback: callback,
		doneCh:   make(chan struct{}),
		startErr: make(chan error, 1),
	}

	go watcher.run()

	// run either sends an error or closes startErr.
	err := <-watcher.startErr
	if err != nil {
		return nil, err
	}

	return watcher, nil
}

// WindowHandle returns the hidden window. Tests post display messages to it.
func (w *DisplayWatcher) WindowHandle() uintptr {
	return w.hwnd
}

// Stop destroys the window and waits for the pump thread to exit. No callback
// fires after it returns. The join is unbounded since the callback must not
// block on a lock the caller holds.
func (w *DisplayWatcher) Stop() {
	if w == nil {
		return
	}

	w.stopOnce.Do(func() {
		// threadID is set before startErr closes, so it's valid here.
		_, _, _ = procPostThreadMessageW.Call(uintptr(w.threadID), wmQuit, 0, 0)
	})

	<-w.doneCh
}

// displayWndProc is the watcher's WNDPROC. Display messages go to the
// callback, everything else to DefWindowProc.
func displayWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	if message == wmDisplayChange || message == wmDPIChanged {
		if current := activeDisplayWatcher.Load(); current != nil && current.hwnd == hwnd {
			current.callback()
		}

		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)

	return ret
}

func registerDisplayWatcherClass() error {
	displayClassOnce.Do(func() {
		className, err := windows.UTF16PtrFromString(displayWatcherClassName)
		if err != nil {
			errDisplayClass = err

			return
		}

		class := wndClassEx{
			cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
			lpfnWndProc:   displayWndProcPtr(),
			hInstance:     windows.Handle(moduleHandle()),
			lpszClassName: className,
		}

		atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class)))
		if atom == 0 {
			errDisplayClass = fmt.Errorf("RegisterClassExW: %w", err)
		}
	})

	return errDisplayClass
}

func (w *DisplayWatcher) run() {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()
	defer close(w.doneCh)

	err := registerDisplayWatcherClass()
	if err != nil {
		w.startErr <- err

		return
	}

	className, err := windows.UTF16PtrFromString(displayWatcherClassName)
	if err != nil {
		w.startErr <- err

		return
	}

	// A hidden popup still gets the WM_DISPLAYCHANGE broadcast. A message-only
	// window (HWND_MESSAGE parent) wouldn't.
	hwnd, _, callErr := procCreateWindowExW.Call(
		wsExToolWindow|wsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		0,
		wsPopup,
		0,
		0,
		0,
		0,
		0,
		0,
		moduleHandle(),
		0,
	)
	if hwnd == 0 {
		w.startErr <- fmt.Errorf("%w: %w", errDisplayWindowCreateFailed, callErr)

		return
	}

	// CreateWindowExW created the message queue, so Stop's PostThreadMessage
	// can't be lost.
	threadID, _, _ := procGetCurrentThreadID.Call()
	w.threadID = uint32(threadID)
	w.hwnd = hwnd
	activeDisplayWatcher.Store(w)

	close(w.startErr)

	defer func() {
		activeDisplayWatcher.CompareAndSwap(w, nil)

		discardCall(procDestroyWindow.Call(hwnd))
	}()

	var message msg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if ret == 0 || int32(ret) == -1 {
			return
		}

		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
	}
}
