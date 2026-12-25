//go:build linux && !cgo

package inject

import "github.com/y3owk1n/neru/v2/internal/derrors"

// FeedKeyX11 checks key, then refuses, since XTest needs cgo.
func FeedKeyX11(key string) error {
	_, _, err := parseX11Chord(key, nil)
	if err != nil {
		return err
	}

	return derrors.New(
		derrors.CodeNotSupported,
		"X11 key feeding requires CGO-enabled Linux builds",
	)
}
