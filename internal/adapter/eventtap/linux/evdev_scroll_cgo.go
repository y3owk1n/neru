// The uinput scroll device. Scroll actions go through a virtual mouse wheel to
// the focused app.

//go:build linux && cgo

package linux

/*
#include "../../platform/linux/evdev.h"
#include "../../platform/linux/wayland_keymap.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// uinputScrollSettleDelay is how long a new wheel waits before its first
// event. The compositor drops events from a device it hasn't finished adding.
const uinputScrollSettleDelay = 100 * time.Millisecond

var (
	errUinputScrollUnavailable = errors.New("uinput scroll device unavailable")
	errUinputScrollSend        = errors.New("failed to send uinput scroll event")
)

var (
	uinputScrollOnce sync.Once
	uinputScrollFd   int
	errUinputScroll  error
)

// uinputScrollMu serializes batches from concurrent IPC goroutines on the
// scroll fd.
var uinputScrollMu sync.Mutex

func initUinputScroll() error {
	var deviceFd C.int

	created, errno := C.neru_uinput_create_scroll(&deviceFd)
	if created == 0 {
		// Keep errno for the user. "permission denied" means a udev rule or
		// group, "no such file" means the uinput module isn't loaded.
		return fmt.Errorf("%w: /dev/uinput: %w", errUinputScrollUnavailable, errno)
	}

	uinputScrollFd = int(deviceFd)

	time.Sleep(uinputScrollSettleDelay)

	return nil
}

func getUinputScrollFd() (int, error) {
	uinputScrollOnce.Do(func() {
		errUinputScroll = initUinputScroll()
	})
	if errUinputScroll != nil {
		return 0, errUinputScroll
	}

	return uinputScrollFd, nil
}

// WarmScrollDevice creates the scroll wheel at daemon start, so the first
// scroll doesn't wait out uinputScrollSettleDelay.
func WarmScrollDevice() error {
	_, err := getUinputScrollFd()

	return err
}

// IsUinputScrollAvailable reports whether the uinput scroll device works.
func IsUinputScrollAvailable() bool {
	_, _ = getUinputScrollFd()

	return errUinputScroll == nil
}

// ScrollDeviceScrollBatch sends several scroll events in one write.
func ScrollDeviceScrollBatch(axis int, values []int) error {
	if len(values) == 0 {
		return nil
	}

	ufd, err := getUinputScrollFd()
	if err != nil {
		return err
	}

	cValues := make([]C.int, len(values))
	for i, v := range values {
		cValues[i] = C.int(v)
	}

	uinputScrollMu.Lock()
	defer uinputScrollMu.Unlock()

	if C.neru_uinput_scroll_batch(
		C.int(ufd),
		C.int(axis),
		&cValues[0],
		C.int(len(values)),
	) == 0 { //nolint:lll
		return fmt.Errorf("%w", errUinputScrollSend)
	}

	return nil
}
