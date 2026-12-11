//go:build linux && cgo

package linux

/*
#cgo linux pkg-config: wayland-client xkbcommon
#include "wayland_keymap.h"
*/
import "C"

import "sync"

// feedKeymap is the compositor keymap feeds resolve characters in. It
// connects off the key path, so a feed before it is ready uses the US table.
var feedKeymap struct {
	sync.Mutex

	state      *C.neru_xkb_state
	connecting bool
}

// warmFeedKeymap starts connecting the feed keymap unless it is connected or
// connecting. Startup calls it, and so does a feed that finds none.
func warmFeedKeymap() {
	feedKeymap.Lock()
	defer feedKeymap.Unlock()

	if feedKeymap.state != nil || feedKeymap.connecting {
		return
	}

	feedKeymap.connecting = true

	go func() {
		state := C.neru_xkb_state_create()

		feedKeymap.Lock()
		feedKeymap.state = state
		feedKeymap.connecting = false
		feedKeymap.Unlock()
	}()
}

// waylandLayoutKey is LayoutKey on the compositor's reference layout. It
// applies a keymap change before the lookup and never blocks. A lost connection
// reconnects in the background.
func waylandLayoutKey(char rune) (uint32, bool, bool) {
	feedKeymap.Lock()

	if feedKeymap.state != nil && C.neru_xkb_state_dispatch(feedKeymap.state) < 0 {
		C.neru_xkb_state_destroy(feedKeymap.state)
		feedKeymap.state = nil
	}

	if feedKeymap.state == nil {
		feedKeymap.Unlock()
		warmFeedKeymap()

		return 0, false, false
	}

	defer feedKeymap.Unlock()

	var shift C.int

	code := C.neru_xkb_state_code_for_char(feedKeymap.state, C.uint32_t(char), &shift)

	return uint32(code), shift != 0, code != 0
}
