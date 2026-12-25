//go:build integration && darwin

package darwin_test

import (
	"image"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/darwin"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
)

// onMainThread sends calls to TestMain to run on the main thread.
var onMainThread = make(chan func())

// Pin the main thread during package init so TestMain still runs on it.
func init() {
	runtime.LockOSThread()
}

// TestMain runs the tests' calls on the main thread without the Cocoa loop,
// matching the daemon at shutdown.
func TestMain(m *testing.M) {
	result := make(chan int, 1)

	go func() { result <- m.Run() }()

	for {
		select {
		case code := <-result:
			os.Exit(code)
		case call := <-onMainThread:
			call()
		}
	}
}

// runOnMainThread runs call on the main thread and waits for it.
func runOnMainThread(call func()) {
	done := make(chan struct{})

	onMainThread <- func() {
		defer close(done)

		call()
	}

	<-done
}

// requireDesktop skips unless this run opted into tests that drive the real
// desktop. `just test-desktop` sets the variable.
func requireDesktop(t *testing.T) {
	t.Helper()

	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}
}

// libdispatch traps a dispatch_sync onto the main queue from the main thread.
func TestManager_MonitorSelectMainThread(t *testing.T) {
	requireDesktop(t)

	var overlay darwin.Manager

	runOnMainThread(func() {
		err := overlay.DrawMonitorSelect([]manager.MonitorSelectTarget{
			{Bounds: image.Rect(0, 0, 200, 120), Label: "a", Subtitle: "test"},
		}, manager.MonitorSelectStyle{})
		if err != nil {
			t.Errorf("DrawMonitorSelect() error = %v", err)
		}
	})

	runOnMainThread(overlay.HideMonitorSelect)
}

// The mode handler draws while holding its lock, and this process never runs
// the main queue.
func TestManager_MonitorSelectNoMainWait(t *testing.T) {
	requireDesktop(t)

	var overlay darwin.Manager

	done := make(chan struct{})

	go func() {
		defer close(done)

		err := overlay.DrawMonitorSelect([]manager.MonitorSelectTarget{
			{Bounds: image.Rect(0, 0, 200, 120), Label: "a", Subtitle: "test"},
		}, manager.MonitorSelectStyle{})
		if err != nil {
			t.Errorf("DrawMonitorSelect() error = %v", err)
		}

		overlay.HideMonitorSelect()
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("DrawMonitorSelect or HideMonitorSelect waited on the main queue")
	}
}
