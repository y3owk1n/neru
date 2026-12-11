//go:build linux && !cgo

package linux

// warmFeedKeymap has no keymap to connect without cgo.
func warmFeedKeymap() {}

// waylandLayoutKey places no character without cgo, so feeds use the US table.
func waylandLayoutKey(rune) (uint32, bool, bool) {
	return 0, false, false
}
