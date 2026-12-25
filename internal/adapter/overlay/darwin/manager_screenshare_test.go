//go:build darwin

package darwin_test

import (
	"sync"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/darwin"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	"github.com/y3owk1n/neru/v2/internal/config"
)

// Run under -race. state.AppState calls the screen share callback with `go`, so
// SetSharingType can run while Destroy releases the windows.
func TestManager_DestroySharingRace(t *testing.T) {
	const callers = 8

	mgr := &darwin.Manager{}
	mgr.UseGridOverlay(grid.NewOverlayWithWindow(config.DefaultConfig().Grid, nil, nil))

	var waitGroup sync.WaitGroup

	start := make(chan struct{})

	waitGroup.Add(callers)

	for caller := range callers {
		go func() {
			defer waitGroup.Done()

			<-start

			mgr.SetSharingType(caller%2 == 0)
		}()
	}

	waitGroup.Go(func() {
		<-start

		mgr.Destroy()
	})

	close(start)
	waitGroup.Wait()

	// A second Destroy must not release the same handle twice.
	mgr.Destroy()
	mgr.SetSharingType(true)

	// A released manager holds no window handle.
	if !mgr.Headless() {
		t.Error("Headless() = false after Destroy(); the window handle outlived the release")
	}
}
