//go:build integration && windows

package windows

import (
	"errors"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

const (
	loneTapTestClass = "NeruLoneTapTest"
	wmSysCommand     = 0x0112
	scKeyMenu        = 0xF100
	// loneTapSettle is how long Start or the menu bar gets to open.
	loneTapSettle = 700 * time.Millisecond
)

// keyMenus counts SC_KEYMENU, the menu bar opening, in the test window.
var keyMenus int

func loneTapWindowProc(hwnd, message, wParam, lParam uintptr) uintptr {
	if message == wmSysCommand && wParam&0xFFF0 == scKeyMenu {
		keyMenus++

		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)

	return ret
}

// TestHoldModifiers checks that an Alt or Win that Neru lifts, presses or
// presses back never reads as a lone tap, which opens the menu bar or Start.
func TestHoldModifiers(t *testing.T) {
	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}

	// The window must be destroyed on this thread, so unlock in the first
	// cleanup, which runs last.
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)

	hwnd := newLoneTapTestWindow(t)

	var bounds windows.Rect

	ret, _, err := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&bounds)))
	if ret == 0 {
		t.Fatalf("GetWindowRect: %v", err)
	}

	window := rectToImage(bounds)
	inside := window.Min.Add(window.Size().Div(2))

	tests := []struct {
		name string
		// held is the key the user holds through the action, 0 for none.
		held   uint16
		action func() error
	}{
		{
			name:   "held alt through a feed",
			held:   vkLMenu,
			action: func() error { return FeedKey("Left") },
		},
		{
			name:   "held win through a click",
			held:   vkLWin,
			action: func() error { return ClickAt(inside, action.ButtonLeft, 0) },
		},
		{
			name: "alt scroll",
			action: func() error {
				err := moveCursorTo(inside)
				if err != nil {
					return err
				}

				return scrollWheelNow(0, -wheelDelta, action.ModAlt)
			},
		},
		{
			name:   "win click",
			action: func() error { return ClickAt(inside, action.ButtonLeft, action.ModCmd) },
		},
	}

	for _, test := range tests {
		discardCall(procSetForegroundWindow.Call(hwnd))
		pumpLoneTapWindow(100 * time.Millisecond)

		keyMenus = 0

		if test.held != 0 {
			_ = sendKeyboardInput(test.held, false)
		}

		err := test.action()

		if test.held != 0 {
			_ = sendKeyboardInput(test.held, true)
		}

		pumpLoneTapWindow(loneTapSettle)

		foreground := uintptr(windows.GetForegroundWindow())
		if foreground != hwnd || keyMenus > 0 {
			// Close Start or the menu for the next case.
			_ = sendKeyboardInput(vkEscape, false)
			_ = sendKeyboardInput(vkEscape, true)

			pumpLoneTapWindow(loneTapSettle)
		}

		if err != nil {
			t.Errorf("%s: %v", test.name, err)
		}

		if keyMenus > 0 {
			t.Errorf("%s: the menu bar opened", test.name)
		}

		if foreground != hwnd {
			t.Errorf("%s: another window took the foreground, Start opened", test.name)
		}
	}
}

// TestStickyModifiers checks that a sticky Alt or Win, armed by a tap through
// the keyboard hook and then posted by Neru, never reads as a lone tap.
func TestStickyModifiers(t *testing.T) {
	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}

	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)

	hwnd := newLoneTapTestWindow(t)

	hook, err := StartKeyboardHook(func(string, string, bool) bool { return false })
	if err != nil {
		t.Skipf("skipping: cannot install a keyboard hook here (%v)", err)
	}

	t.Cleanup(hook.Stop)
	hook.SetMaskModifierTaps(true)

	var bounds windows.Rect

	ret, _, err := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&bounds)))
	if ret == 0 {
		t.Fatalf("GetWindowRect: %v", err)
	}

	window := rectToImage(bounds)
	inside := window.Min.Add(window.Size().Div(2))

	tests := []struct {
		name     string
		key      uint16
		modifier string
		click    action.Modifiers
	}{
		{name: "alt armed then cleared", key: vkLMenu, modifier: modNameAlt},
		{name: "alt armed for a click", key: vkLMenu, modifier: modNameAlt, click: action.ModAlt},
		{name: "win armed then cleared", key: vkLWin, modifier: modNameCmd},
		{name: "win armed for a click", key: vkLWin, modifier: modNameCmd, click: action.ModCmd},
	}

	for _, test := range tests {
		discardCall(procSetForegroundWindow.Call(hwnd))
		pumpLoneTapWindow(100 * time.Millisecond)

		keyMenus = 0

		sendPhysicalKey(t, test.key, false)
		sendPhysicalKey(t, test.key, true)
		// Sticky detection posts the press after its debounce.
		pumpLoneTapWindow(200 * time.Millisecond)

		err := PostModifierKey(test.modifier, true)
		if err == nil && test.click != 0 {
			err = ClickAt(inside, action.ButtonLeft, test.click)
		}

		if releaseErr := PostModifierKey(test.modifier, false); err == nil {
			err = releaseErr
		}

		pumpLoneTapWindow(loneTapSettle)

		foreground := uintptr(windows.GetForegroundWindow())
		if foreground != hwnd || keyMenus > 0 {
			_ = sendKeyboardInput(vkEscape, false)
			_ = sendKeyboardInput(vkEscape, true)

			pumpLoneTapWindow(loneTapSettle)
		}

		if err != nil {
			t.Errorf("%s: %v", test.name, err)
		}

		if keyMenus > 0 {
			t.Errorf("%s: the menu bar opened", test.name)
		}

		if foreground != hwnd {
			t.Errorf("%s: another window took the foreground, Start opened", test.name)
		}
	}
}

// sendPhysicalKey sends a key without neruInjectedTag, so the keyboard hook
// treats it as the user's.
func sendPhysicalKey(t *testing.T, virtualKey uint16, isUp bool) {
	t.Helper()

	var event keyInput

	event.inputType = inputKeyboard
	event.ki.wVk = virtualKey
	event.ki.dwFlags = keyUpFlag(isUp)

	ret, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(&event)), unsafe.Sizeof(event))
	if ret == 0 {
		t.Fatalf("SendInput: %v", err)
	}
}

// newLoneTapTestWindow is newForegroundTestWindow with loneTapWindowProc.
func newLoneTapTestWindow(t *testing.T) uintptr {
	t.Helper()

	className, err := windows.UTF16PtrFromString(loneTapTestClass)
	if err != nil {
		t.Fatalf("UTF16PtrFromString: %v", err)
	}

	class := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		lpfnWndProc:   windows.NewCallback(loneTapWindowProc),
		hInstance:     windows.Handle(moduleHandle()),
		lpszClassName: className,
	}

	atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 && !errors.Is(err, windows.ERROR_CLASS_ALREADY_EXISTS) {
		t.Skipf("skipping: RegisterClassExW: %v", err)
	}

	hwnd, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		0,
		wsOverlappedWindow|wsVisible,
		100, 100, 300, 200,
		0, 0, moduleHandle(), 0,
	)
	if hwnd == 0 {
		t.Skipf("skipping: CreateWindowExW: %v", err)
	}

	t.Cleanup(func() { discardCall(procDestroyWindow.Call(hwnd)) })

	discardCall(procSetForegroundWindow.Call(hwnd))
	pumpLoneTapWindow(100 * time.Millisecond)

	if uintptr(windows.GetForegroundWindow()) != hwnd {
		t.Skip(
			"skipping: the session refused foreground activation, so no window can receive input",
		)
	}

	return hwnd
}

// pumpLoneTapWindow dispatches the thread's messages for d. TranslateMessage
// turns a lone Alt into SC_KEYMENU, as in an app.
func pumpLoneTapWindow(d time.Duration) {
	deadline := time.Now().Add(d)

	for time.Now().Before(deadline) {
		var message msg

		ret, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0, pmRemove)
		if ret == 0 {
			time.Sleep(5 * time.Millisecond)

			continue
		}

		discardCall(procTranslateMessage.Call(uintptr(unsafe.Pointer(&message))))
		discardCall(procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message))))
	}
}
