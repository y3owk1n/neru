//go:build darwin

package darwin_test

import (
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/darwin"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/virtualpointer"
)

// Destroy holds shareMu, and UseVirtualPointerOverlay takes it again. Clearing
// the pointer through that setter would hang the quit.
func TestManager_DestroyReleasesPointer(t *testing.T) {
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
