//go:build windows

package windows

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// keyboardHookStopJoinTimeout bounds how long Stop waits for the hook goroutine
// before reaping it in the background. Normal teardown takes well under 1 ms, so
// this only trips when the hook thread is stuck in a Windows call.
const keyboardHookStopJoinTimeout = 250 * time.Millisecond

const (
	whKeyboardLL = 13
	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105
	wmQuit       = 0x0012
	llkhfUp      = 0x0080
	pmRemove     = 0x0001
	pmNoRemove   = 0x0000
)

type kbdLLHookStruct struct {
	vkCode      uint32
	scanCode    uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct {
		x int32
		y int32
	}
}

// KeyboardHook captures global key events via WH_KEYBOARD_LL.
type KeyboardHook struct {
	mu       sync.Mutex
	hook     uintptr
	threadID uint32
	callback func(key, text string, isUp bool) bool
	stopCh   chan struct{}
	doneCh   chan struct{}
	startErr chan error
	stopOnce sync.Once

	maskModifierTaps atomic.Bool
}

// SetMaskModifierTaps makes the hook tap vkMenuMask before each physical Alt
// or Win release. The event tap turns it on with sticky modifier detection,
// where a lone tap is Neru's.
func (h *KeyboardHook) SetMaskModifierTaps(enabled bool) {
	h.maskModifierTaps.Store(enabled)
}

var (
	procSetWindowsHookExW   = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = user32.NewProc("CallNextHookEx")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procPostThreadMessageW  = user32.NewProc("PostThreadMessageW")
	procGetCurrentThreadID  = kernel32.NewProc("GetCurrentThreadId")

	// activeKeyboardHook is the hook keyboardHookProc dispatches to. Atomic
	// because run stores it under h.mu and the hook procedure loads it with no
	// lock.
	activeKeyboardHook atomic.Pointer[KeyboardHook]

	// keyboardHookProcPtr is allocated once per process (see monitorEnumProcPtr
	// in win32.go). Callback slots are never freed and capped at 2000, and
	// StartKeyboardHook runs on every mode activation. The procedure holds no
	// per hook state and reads activeKeyboardHook.
	keyboardHookProcPtr = sync.OnceValue(func() uintptr {
		return syscall.NewCallback(keyboardHookProc)
	})
)

var (
	errKeyboardHookCallbackNil   = errors.New("keyboard hook callback is nil")
	errKeyboardHookInstallFailed = errors.New(
		"SetWindowsHookExW failed: keyboard hook not installed",
	)
)

// StartKeyboardHook installs a WH_KEYBOARD_LL hook and begins dispatching
// events. text is TypedText for a key down, else "".
func StartKeyboardHook(callback func(key, text string, isUp bool) bool) (*KeyboardHook, error) {
	if callback == nil {
		return nil, errKeyboardHookCallbackNil
	}

	hook := &KeyboardHook{
		callback: callback,
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
		startErr: make(chan error, 1),
	}

	go hook.run()

	// Wait for SetWindowsHookExW to report, so Enable can't mark a hook that
	// never installed as enabled.
	select {
	case err := <-hook.startErr:
		if err != nil {
			return nil, err
		}
	case <-hook.doneCh:
		return nil, errKeyboardHookInstallFailed
	}

	return hook, nil
}

func hookKeyName(vk uint32, isUp bool) string {
	if isUp {
		return KeyNameFromVirtualKey(vk)
	}

	return KeyComboFromVirtualKey(vk)
}

// Stop removes the keyboard hook and waits for the hook thread to exit.
func (h *KeyboardHook) Stop() {
	if h == nil {
		return
	}

	h.stopOnce.Do(func() {
		close(h.stopCh)

		// WM_QUIT wakes a blocked GetMessage. Closing stopCh alone would
		// deadlock Stop on doneCh. The stopCh check in the loop handles a Stop
		// before the first GetMessage, and a leftover WM_QUIT dies with the
		// locked thread.
		h.mu.Lock()
		threadID := h.threadID
		h.mu.Unlock()

		if threadID != 0 {
			_, _, _ = procPostThreadMessageW.Call(
				uintptr(threadID),
				wmQuit,
				0,
				0,
			)
		}
	})

	// Bounded join. Mode exit calls Stop holding the handler mutex. The key
	// callback doesn't take it. The bound is only for a hook thread stuck in a
	// Windows call. Past it the join moves to the background.
	select {
	case <-h.doneCh:
	case <-time.After(keyboardHookStopJoinTimeout):
		go func() { <-h.doneCh }()
	}
}

// keyboardHookProc is the WH_KEYBOARD_LL procedure for the installed hook.
//
// lParam is an unsafe.Pointer so the KBDLLHOOKSTRUCT cast passes go vet's
// unsafeptr check.
func keyboardHookProc(code int, wParam uintptr, lParam unsafe.Pointer) uintptr {
	if code < 0 {
		ret, _, _ := procCallNextHookEx.Call(0, uintptr(code), wParam, uintptr(lParam))

		return ret
	}

	current := activeKeyboardHook.Load()
	if current == nil {
		ret, _, _ := procCallNextHookEx.Call(0, uintptr(code), wParam, uintptr(lParam))

		return ret
	}

	kbd := (*kbdLLHookStruct)(lParam)

	// Skip keys Neru injected (neruInjectedTag). The modifier down and up a
	// modified scroll sends would otherwise latch a sticky modifier. Other
	// tools' synthetic input still passes.
	if kbd.dwExtraInfo == neruInjectedTag {
		ret, _, _ := procCallNextHookEx.Call(0, uintptr(code), wParam, uintptr(lParam))

		return ret
	}

	isUp := wParam == wmKeyUp || wParam == wmSysKeyUp || kbd.flags&llkhfUp != 0

	// Input sent from the hook lands before the event it handles, so the mask
	// goes in ahead of the release.
	if isUp && current.maskModifierTaps.Load() && opensOnLoneTap(uint16(kbd.vkCode)) {
		tapMenuMask()
	}

	// Record physical modifier releases before the callback can swallow them.
	// A modifier hold can't read them from the keyboard.
	if isUp && isModifierVirtualKey(kbd.vkCode) {
		noteModifierReleased(kbd.vkCode)
	}

	key := hookKeyName(kbd.vkCode, isUp)

	text := ""
	if key != "" && !isUp && !isModifierVirtualKey(kbd.vkCode) {
		text = TypedText(kbd.vkCode)
	}

	// An unnamed key down still goes to the callback. The callback lets it
	// through.
	if (key != "" || !isUp) && current.callback(key, text, isUp) {
		return 1
	}

	ret, _, _ := procCallNextHookEx.Call(0, uintptr(code), wParam, uintptr(lParam))

	return ret
}

func (h *KeyboardHook) run() {
	// Never unlocked, so the OS thread dies with the goroutine. A leftover
	// WM_QUIT from an early Stop would otherwise end the next message pump on
	// this thread, such as a display or foreground watcher.
	runtime.LockOSThread()

	defer close(h.doneCh)

	handle, _, _ := procSetWindowsHookExW.Call(
		whKeyboardLL,
		keyboardHookProcPtr(),
		moduleHandle(),
		0,
	)
	if handle == 0 {
		h.startErr <- errKeyboardHookInstallFailed

		return
	}

	// Create the message queue before signaling ready, since Stop can post
	// WM_QUIT before the first GetMessage and posting to a thread with no
	// queue fails. PeekMessage with PM_NOREMOVE is the documented way.
	var probe msg

	discardCall(procPeekMessageW.Call(uintptr(unsafe.Pointer(&probe)), 0, 0, 0, pmNoRemove))

	h.mu.Lock()
	h.hook = handle
	threadID, _, _ := procGetCurrentThreadID.Call()
	h.threadID = uint32(threadID)
	activeKeyboardHook.Store(h)
	h.mu.Unlock()

	close(h.startErr)

	defer func() {
		h.mu.Lock()
		if h.hook != 0 {
			_, _, _ = procUnhookWindowsHookEx.Call(h.hook)
			h.hook = 0
		}

		// Clear only our own registration. A later hook may already be
		// installed.
		activeKeyboardHook.CompareAndSwap(h, nil)
		h.mu.Unlock()
	}()

	var message msg
	for {
		select {
		case <-h.stopCh:
			return
		default:
		}

		ret, _, _ := procGetMessageW.Call(
			uintptr(unsafe.Pointer(&message)),
			0,
			0,
			0,
		)
		if ret == 0 || int32(ret) == -1 {
			return
		}

		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
	}
}
