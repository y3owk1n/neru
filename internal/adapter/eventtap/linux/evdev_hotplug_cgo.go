// Hotplug for the evdev capture. An inotify watch on /dev/input adds new
// keyboards.

//go:build linux && cgo

package linux

/*
#include "../../platform/linux/evdev.h"
*/
import "C"

import (
	"errors"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"go.uber.org/zap"
)

// startHotplugWatcher starts an inotify watch on /dev/input/ for keyboards
// plugged in later.
func (capture *waylandEvdevCapture) startHotplugWatcher() {
	if capture == nil {
		return
	}

	inotifyFd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK)
	if err != nil {
		if capture.logger != nil {
			capture.logger.Debug(
				"Inotify init failed, keyboard hotplug detection disabled",
				zap.Error(err),
			)
		}

		return
	}

	_, err = syscall.InotifyAddWatch(inotifyFd, "/dev/input", syscall.IN_CREATE)
	if err != nil {
		_ = syscall.Close(inotifyFd)

		if capture.logger != nil {
			capture.logger.Debug(
				"Inotify add watch failed, keyboard hotplug detection disabled",
				zap.Error(err),
			)
		}

		return
	}

	capture.deviceMu.Lock()
	if capture.inotifyFd != -1 {
		// Already running.
		capture.deviceMu.Unlock()

		_ = syscall.Close(inotifyFd)

		return
	}

	capture.inotifyFd = inotifyFd
	capture.hotplugStopCh = make(chan struct{})
	capture.deviceMu.Unlock()

	capture.hotplugWg.Add(1)
	go capture.hotplugLoop(inotifyFd)
}

// stopHotplugWatcher stops hotplugLoop and waits for it before closing the
// inotify fd, so the loop never reads a closed or reused fd.
func (capture *waylandEvdevCapture) stopHotplugWatcher() {
	capture.deviceMu.Lock()
	inotifyFd := capture.inotifyFd
	capture.inotifyFd = -1
	capture.deviceMu.Unlock()

	capture.hotplugOnce.Do(func() {
		if capture.hotplugStopCh != nil {
			close(capture.hotplugStopCh)
		}
	})

	capture.hotplugWg.Wait()

	if inotifyFd != -1 {
		_ = syscall.Close(inotifyFd)
	}
}

// hotplugLoop reads inotifyFd without blocking, with a ticker between EAGAINs.
// hotplugStopCh ends it.
func (capture *waylandEvdevCapture) hotplugLoop(inotifyFd int) {
	defer capture.hotplugWg.Done()

	buf := make([]byte, waylandEvdevHotplugBufSize)

	ticker := time.NewTicker(waylandEvdevHotplugPollInterval)
	defer ticker.Stop()

	for {
		nread, err := syscall.Read(inotifyFd, buf)
		if err != nil {
			if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EWOULDBLOCK) {
				select {
				case <-capture.hotplugStopCh:
					return
				case <-ticker.C:
				}

				continue
			}

			return
		}

		capture.handleInotifyEvents(buf[:nread])
	}
}

// handleInotifyEvents parses raw inotify events and handles new event nodes.
func (capture *waylandEvdevCapture) handleInotifyEvents(buf []byte) {
	offset := 0
	for offset+syscall.SizeofInotifyEvent <= len(buf) {
		event := (*syscall.InotifyEvent)(unsafe.Pointer(&buf[offset]))
		nameLen := int(event.Len)

		if nameLen > 0 && event.Mask&syscall.IN_CREATE != 0 {
			nameStart := offset + syscall.SizeofInotifyEvent
			nameEnd := min(nameStart+nameLen, len(buf))
			name := strings.TrimRight(string(buf[nameStart:nameEnd]), "\x00")

			if strings.HasPrefix(name, "event") {
				capture.handleNewDevice(name)
			}
		}

		offset += syscall.SizeofInotifyEvent + nameLen
	}
}

// handleNewDevice adopts a new /dev/input/event* keyboard. If it is another
// process's uinput keyboard, a remapper is about to grab its inputs, so the
// physical keyboards are yielded to it. A new physical keyboard is yielded to a
// remapper that already runs.
func (capture *waylandEvdevCapture) handleNewDevice(name string) {
	// Give udev a moment to fill in the node.
	time.Sleep(waylandEvdevHotplugSettleDelay)

	path := filepath.Join("/dev/input", name)

	if isKeyboardNode(path) && capture.yieldNewKeyboard(path) {
		return
	}

	adopted, virtual := capture.adopt(path, "it appeared")
	if adopted && virtual {
		capture.yieldPhysicalKeyboards()
	}
}

// rescan looks for keyboards that are free again after a captured device goes
// away. An exiting remapper frees its keyboards, and inotify doesn't announce
// existing nodes. If the remapper is already back, they are yielded to it.
func (capture *waylandEvdevCapture) rescan() {
	// The remapper's fds close in any order, so wait a moment.
	time.Sleep(waylandEvdevHotplugSettleDelay)

	paths, err := filepath.Glob("/dev/input/event*")
	if err != nil {
		return
	}

	found := false

	for _, path := range paths {
		adopted, _ := capture.adopt(path, "a remapper released it")
		found = found || adopted
	}

	// The hotplug watcher may have yielded before this scan took the keyboards.
	capture.deviceMu.Lock()
	remapperBack := found && capture.remapperRunningLocked()
	capture.deviceMu.Unlock()

	if remapperBack {
		capture.yieldPhysicalKeyboards()
	}
}

// adopt tracks path and starts a reader if it is a new keyboard to read.
// Returns (adopted, virtual). A busy keyboard is adopted once idle. reason is
// for the log. Does nothing once closing. The stopCh check and reader count
// share deviceMu so no reader outlives Close's wait.
func (capture *waylandEvdevCapture) adopt(path string, reason string) (bool, bool) {
	capture.deviceMu.Lock()

	select {
	case <-capture.stopCh:
		capture.deviceMu.Unlock()

		return false, false
	default:
	}

	file, outcome := capture.addDeviceLocked(path)
	if outcome != deviceAdopted {
		if outcome == deviceBusy {
			capture.grabWhenIdleLocked(path)
		}

		capture.deviceMu.Unlock()

		return false, false
	}

	virtual := capture.devices[file].virtual
	capture.startReader(file)
	capture.deviceMu.Unlock()

	if capture.logger != nil {
		capture.logger.Info(
			"Keyboard device captured",
			zap.String("device", path),
			zap.String("reason", reason),
			zap.Bool("virtual", virtual),
		)
	}

	return true, virtual
}
