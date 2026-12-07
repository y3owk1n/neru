//go:build linux && cgo

package linux

import "testing"

// Run with -race.
func TestWaylandEvdevCapture_HotplugStop(t *testing.T) {
	capture := &waylandEvdevCapture{inotifyFd: -1}
	capture.startHotplugWatcher()

	if capture.inotifyFd == -1 {
		t.Skip("no inotify watch on /dev/input here")
	}

	capture.stopHotplugWatcher()
}
