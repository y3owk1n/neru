//go:build integration && linux && cgo

package linux

import (
	"image"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
)

// Monitor select shows the overlay window itself, so its panels must reach the
// screen when nothing else showed the window first. Panel bounds are global,
// so a panel off the origin lands where it was asked to.
func TestManager_DrawMonitorSelect(t *testing.T) {
	// Yellow, since KWin can keep an earlier test's magenta overlay up.
	const yellow = 0xFFFFFF00

	tests := []struct {
		name   string
		panel  image.Rectangle
		region image.Rectangle
	}{
		{
			name:   "panel at the origin",
			panel:  image.Rect(0, 0, 400, 400),
			region: image.Rect(100, 100, 200, 200),
		},
		{
			name:   "panel off the origin",
			panel:  image.Rect(500, 0, 900, 400),
			region: image.Rect(600, 100, 700, 200),
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			mgr := NewOverlayManager(zap.NewNop())
			if mgr == nil || (mgr.x11 == nil && mgr.wlroots == nil) {
				t.Skip("skipping: no overlay backend on this display")
			}

			t.Cleanup(mgr.Destroy)

			backend := platform.DetectLinuxBackend().String()

			before := colorShare(rawCapture(t, mgr, backend, testCase.region), yellow)
			if before > 0.1 {
				t.Fatalf(
					"%.2f of the capture is yellow before the draw, so the check below means nothing",
					before,
				)
			}

			err := mgr.DrawMonitorSelect(
				[]manager.MonitorSelectTarget{{Bounds: testCase.panel, Label: "1"}},
				manager.MonitorSelectStyle{FontSize: 20, BackdropColor: "#FFFFFF00"},
			)
			if err != nil {
				t.Fatalf("DrawMonitorSelect: %v", err)
			}

			time.Sleep(600 * time.Millisecond)

			after := colorShare(rawCapture(t, mgr, backend, testCase.region), yellow)
			if after < 0.9 {
				t.Fatalf("only %.2f of the capture shows the monitor select backdrop", after)
			}
		})
	}
}
