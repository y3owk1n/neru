//go:build integration && linux && cgo

package linux

import (
	"image"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/internal/adapter/platform"
)

// Monitor select shows the overlay window itself, so its panels must reach the
// screen when nothing else showed the window first.
func TestManager_DrawMonitorSelect(t *testing.T) {
	mgr := NewOverlayManager(zap.NewNop())
	if mgr == nil || (mgr.x11 == nil && mgr.wlroots == nil) {
		t.Skip("skipping: no overlay backend on this display")
	}

	t.Cleanup(mgr.Destroy)

	backend := platform.DetectLinuxBackend().String()
	region := image.Rect(100, 100, 200, 200)

	err := mgr.DrawMonitorSelect(
		[]manager.MonitorSelectTarget{{Bounds: image.Rect(0, 0, 400, 400), Label: "1"}},
		manager.MonitorSelectStyle{FontSize: 20, BackdropColor: "#FFFF00FF"},
	)
	if err != nil {
		t.Fatalf("DrawMonitorSelect: %v", err)
	}

	time.Sleep(600 * time.Millisecond)

	if share := magentaShare(rawCapture(t, mgr, backend, region)); share < 0.9 {
		t.Fatalf("only %.2f of the capture shows the monitor select backdrop", share)
	}
}
