//go:build windows

package keyfeed

import (
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/windows"
)

// postKey posts a normalized key with SendInput. The events are tagged so
// Neru's keyboard hook ignores them.
func postKey(normalized string) error {
	return windows.FeedKey(normalized)
}
