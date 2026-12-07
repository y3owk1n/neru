//go:build integration && linux && cgo

package linux

import "testing"

// Run with -race (just test-race-integration). The closed stopCh makes adopt
// ignore a keyboard plugged in during the test.
func TestWaylandEvdevCapture_HotplugStop(t *testing.T) {
	stopped := make(chan struct{})
	close(stopped)

	capture := &waylandEvdevCapture{inotifyFd: -1, stopCh: stopped}
	capture.startHotplugWatcher()

	if capture.inotifyFd == -1 {
		t.Skip("no inotify watch on /dev/input here")
	}

	capture.stopHotplugWatcher()
}
