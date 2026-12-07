//go:build linux && cgo

package linux

/*
#include "evdev.h"
*/
import "C"

import "fmt"

// uinputScrollDeviceError reports why the uinput scroll wheel can't be
// created, or nil. It builds and destroys the real device, so ioctl refusals
// show too. "permission denied" means a udev rule or group is missing. "no
// such file" means the uinput module isn't loaded.
func uinputScrollDeviceError() error {
	created, errno := C.neru_uinput_probe_scroll()
	if created == 0 {
		return fmt.Errorf("%s: %w", uinputDevicePath, errno)
	}

	return nil
}
