// Integration test support. A test proxy keyboard that types, and a grab from
// a second fd that acts as a remapper.

//go:build integration && linux && cgo

package linux

/*
#include "../../platform/linux/evdev.h"
*/
import "C"

import (
	"errors"
	"os"
)

var errUinputRefused = errors.New("uinput refused to create the device")

// testProxyKeyboard is a uinput keyboard made like the proxy's, by its fd.
type testProxyKeyboard struct {
	fd C.int
}

func createTestProxyKeyboard() (*testProxyKeyboard, error) {
	var descriptor C.int = -1

	created, errno := C.neru_uinput_create_proxy_keyboard(&descriptor)
	if created == 0 {
		if errno == nil {
			errno = errUinputRefused
		}

		return nil, errno
	}

	return &testProxyKeyboard{fd: descriptor}, nil
}

// node opens the keyboard's event node like the proxy does.
func (k *testProxyKeyboard) node() *proxyNode {
	return openProxyNode(k.fd)
}

func (k *testProxyKeyboard) destroy() {
	C.neru_uinput_destroy(k.fd)
}

// key sends one key event on the keyboard.
func (k *testProxyKeyboard) key(code uint16, value int32) {
	frame := keyFrame(code, value)
	C.neru_evdev_write_events(k.fd, &frame[0], C.int(len(frame)))
}

// grabFile grabs or releases file, like a remapper.
func grabFile(file *os.File, grab bool) error {
	var flag C.int
	if grab {
		flag = 1
	}

	_, err := C.neru_evdev_grab(C.int(file.Fd()), flag)

	return err
}
