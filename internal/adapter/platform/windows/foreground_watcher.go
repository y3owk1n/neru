//go:build windows

package windows

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Foreground window changes via an EVENT_SYSTEM_FOREGROUND hook, the Win32
// counterpart of NSWorkspace activation. The hook delivers on the installing
// thread's message loop, so the watcher runs its own locked pump (doc.go). The
// keyboard hook's loop only exists while a mode is active.
//
// The callback runs on the pump thread. It must not block or take a lock
// anything on this thread could be waiting for.
const (
	eventSystemForeground = 0x0003
	wineventOutOfContext  = 0x0000
)

var (
	procSetWinEventHook = user32.NewProc("SetWinEventHook")
	procUnhookWinEvent  = user32.NewProc("UnhookWinEvent")

	// activeForegroundWatcher is the watcher foregroundEventProc dispatches to.
	// Atomic because each watcher sets and clears it on its own pump thread,
	// and a new watcher can start before an old one's thread exits.
	activeForegroundWatcher atomic.Pointer[ForegroundWatcher]

	// foregroundEventProcPtr is allocated once per process. Callback slots are
	// never freed and capped at 2000 (see keyboardHookProcPtr).
	foregroundEventProcPtr = sync.OnceValue(func() uintptr {
		return syscall.NewCallback(foregroundEventProc)
	})
)

var (
	errForegroundWatcherCallbackNil = errors.New("foreground watcher callback is nil")
	errForegroundHookInstallFailed  = errors.New(
		"SetWinEventHook failed: foreground watcher not installed",
	)
)

// ForegroundWatcher delivers foreground window changes to a callback.
type ForegroundWatcher struct {
	callback func(hwnd uintptr)
	threadID uint32
	stopOnce sync.Once
	doneCh   chan struct{}
	startErr chan error
}

// StartForegroundWatcher installs the hook on a dedicated message loop thread
// and calls callback there with each new foreground HWND. Returns once the hook
// is installed, or the install error.
func StartForegroundWatcher(callback func(hwnd uintptr)) (*ForegroundWatcher, error) {
	if callback == nil {
		return nil, errForegroundWatcherCallbackNil
	}

	watcher := &ForegroundWatcher{
		callback: callback,
		doneCh:   make(chan struct{}),
		startErr: make(chan error, 1),
	}

	go watcher.run()

	select {
	case err := <-watcher.startErr:
		if err != nil {
			return nil, err
		}
	case <-watcher.doneCh:
		return nil, errForegroundHookInstallFailed
	}

	return watcher, nil
}

// Stop unhooks and waits for the pump thread to exit. No callback fires after
// it returns. The join is unbounded since the callback must not block on a lock
// the caller holds.
func (w *ForegroundWatcher) Stop() {
	if w == nil {
		return
	}

	w.stopOnce.Do(func() {
		// threadID is set before startErr closes, so it's valid here.
		_, _, _ = procPostThreadMessageW.Call(uintptr(w.threadID), wmQuit, 0, 0)
	})

	<-w.doneCh
}

// foregroundEventProc is the WINEVENTPROC Windows calls on the pump thread.
// The event check is defensive since the range belongs to the install call.
func foregroundEventProc(
	_ uintptr,
	event uint32,
	hwnd uintptr,
	_ int32,
	_ int32,
	_ uint32,
	_ uint32,
) uintptr {
	if event != eventSystemForeground {
		return 0
	}

	current := activeForegroundWatcher.Load()
	if current == nil {
		return 0
	}

	current.callback(hwnd)

	return 0
}

func (w *ForegroundWatcher) run() {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()
	defer close(w.doneCh)

	hook, _, _ := procSetWinEventHook.Call(
		eventSystemForeground,
		eventSystemForeground,
		0,
		foregroundEventProcPtr(),
		0,
		0,
		wineventOutOfContext,
	)
	if hook == 0 {
		w.startErr <- errForegroundHookInstallFailed

		return
	}

	// SetWinEventHook created the message queue, so Stop's PostThreadMessage
	// can't be lost.
	threadID, _, _ := procGetCurrentThreadID.Call()
	w.threadID = uint32(threadID)
	activeForegroundWatcher.Store(w)

	close(w.startErr)

	defer func() {
		_, _, _ = procUnhookWinEvent.Call(hook)

		activeForegroundWatcher.CompareAndSwap(w, nil)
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

// WindowApplicationIdentity returns the executable base name and full path for
// hwnd, matching FocusedApplicationIdentity. Per-app config keys on these.
// False when hwnd is null, destroyed, the desktop, or its process can't be read.
func WindowApplicationIdentity(hwnd uintptr) (string, string, bool) {
	handle, err := usableWindowHandle(windows.HWND(hwnd))
	if err != nil {
		return "", "", false
	}

	pid, err := windowProcessID(handle)
	if err != nil {
		return "", "", false
	}

	path, err := processImagePath(pid)
	if err != nil {
		return "", "", false
	}

	return applicationNameFromPath(path), path, true
}
