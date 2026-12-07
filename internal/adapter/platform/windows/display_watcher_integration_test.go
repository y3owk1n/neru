//go:build integration && windows

package windows

import (
	"sync/atomic"
	"testing"
	"time"
)

// Real Win32 test for the display watcher. WM_DPICHANGED isn't tested because
// Windows drops a posted synthetic one.

var procPostMessageW = user32.NewProc("PostMessageW")

func waitForCount(t *testing.T, counter *atomic.Int32, want int32) {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)

	for counter.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("display change callbacks = %d, want at least %d", counter.Load(), want)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

func TestDisplayWatcher_DisplayChange(t *testing.T) {
	var fired atomic.Int32

	watcher, err := StartDisplayWatcher(func() { fired.Add(1) })
	if err != nil {
		t.Skipf("skipping: StartDisplayWatcher requires an interactive desktop (%v)", err)
	}

	defer watcher.Stop()

	hwnd := watcher.WindowHandle()

	ret, _, callErr := procPostMessageW.Call(hwnd, wmDisplayChange, 32, 0)
	if ret == 0 {
		t.Fatalf("PostMessageW(WM_DISPLAYCHANGE): %v", callErr)
	}

	waitForCount(t, &fired, 1)

	watcher.Stop()

	before := fired.Load()

	// The window dies with the pump, so the post fails. Nothing may fire
	// after Stop.
	discardCall(procPostMessageW.Call(hwnd, wmDisplayChange, 32, 0))

	time.Sleep(50 * time.Millisecond)

	if fired.Load() != before {
		t.Fatalf("callback fired after Stop: %d before, %d after", before, fired.Load())
	}
}
