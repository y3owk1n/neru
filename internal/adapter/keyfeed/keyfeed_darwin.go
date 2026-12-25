//go:build darwin

package keyfeed

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#include "../platform/darwin/keyfeed.h"
#include <stdlib.h>
*/
import "C"

import (
	"unsafe"

	_ "github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// postKey posts a normalized key with CGEventPost. The events are marked so
// Neru's event tap ignores them.
func postKey(normalized string) error {
	cKey := C.CString(normalized)
	defer C.free(unsafe.Pointer(cKey))

	ret := C.NeruPostKeyFeed(cKey)
	switch ret {
	case 1:
		return nil
	case 0:
		return derrors.Newf(derrors.CodeInvalidInput, "unsupported key %q", normalized)
	default:
		return derrors.New(
			derrors.CodeAccessibilityFailed,
			"failed to post key event: check accessibility permissions",
		)
	}
}
