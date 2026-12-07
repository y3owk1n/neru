// Opens the proxy's event nodes to check whether another process grabbed one.
//
// Remappers grab any keyboard node (kanata skips only "kanata", keyd only its
// own), including neru-keyboard-proxy. With their output grabbed here, keys
// loop between the two, so the proxy fails open (evdevProxy.probeOwnDevices).

//go:build linux && cgo

package linux

/*
#include "../../platform/linux/evdev.h"
*/
import "C"

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// proxyNodeSysnameSize bounds the UI_GET_SYSNAME result, "inputN".
const proxyNodeSysnameSize = 64

// proxyNode is a proxy event node held open for probing. Never read. The
// kernel bounds its buffer.
type proxyNode struct {
	file *os.File
}

// openProxyNode opens the event node behind a uinput fd via its sysfs name.
// Returns nil until udev creates the node. The caller retries next tick.
func openProxyNode(uinputFd C.int) *proxyNode {
	var sysname [proxyNodeSysnameSize]C.char
	if C.neru_uinput_get_sysname(uinputFd, &sysname[0], proxyNodeSysnameSize) < 0 {
		return nil
	}

	matches, err := filepath.Glob(
		filepath.Join("/sys/devices/virtual/input", C.GoString(&sysname[0]), "event*"),
	)
	if err != nil || len(matches) != 1 {
		return nil
	}

	file, err := os.Open(filepath.Join("/dev/input", filepath.Base(matches[0])))
	if err != nil {
		return nil
	}

	return &proxyNode{file: file}
}

// heldByAnother reports whether another process grabbed the node, by trying
// a grab and releasing it. Only the run goroutine calls it, and it is the only
// writer, so no key is emitted during the probe. An LED change in that window
// is lost until the next one.
func (n *proxyNode) heldByAnother() bool {
	descriptor := C.int(n.file.Fd())

	_, err := C.neru_evdev_grab(descriptor, 1)
	if err != nil {
		return errors.Is(err, syscall.EBUSY)
	}

	C.neru_evdev_grab(descriptor, 0)

	return false
}
