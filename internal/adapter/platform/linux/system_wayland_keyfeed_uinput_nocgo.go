//go:build linux && !cgo

package linux

import "github.com/y3owk1n/neru/v2/internal/derrors"

// uinputKeyboardAvailable is false without CGO. FeedKey falls through to the
// compositor backends, which report CodeNotSupported here.
func uinputKeyboardAvailable() bool {
	return false
}

func feedKeyUinput(modifiers []string, keycode uint32) error {
	_, _ = modifiers, keycode

	return derrors.New(
		derrors.CodeNotSupported,
		"uinput keyboard requires CGO-enabled Linux builds",
	)
}
