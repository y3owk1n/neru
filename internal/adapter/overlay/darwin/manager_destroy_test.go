//go:build darwin

package darwin_test

import (
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/adapter/overlay/darwin"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/virtualpointer"
)

// TestManager_Destroy_ReleasesTheVirtualPointer pins that a shutdown releases
// the virtual pointer, which owns a window of its own like the two indicators.
// Destroy holds shareMu, and this manager's own UseVirtualPointerOverlay takes
// it again, so forgetting the pointer through that setter would hang the quit.
// The pointer here has no native window, so its release makes no native call.
func TestManager_Destroy_ReleasesTheVirtualPointer(t *testing.T) {
	mgr := &darwin.Manager{}
	mgr.UseVirtualPointerOverlay(&virtualpointer.Overlay{})

	done := make(chan struct{})

	go func() {
		mgr.Destroy()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Destroy() did not return")
	}

	if mgr.VirtualPointerOverlay() != nil {
		t.Error("VirtualPointerOverlay() is still set after Destroy()")
	}
}
