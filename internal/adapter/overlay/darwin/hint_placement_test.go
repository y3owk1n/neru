//go:build darwin

package darwin_test

import (
	"image"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/darwin"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// The mode handler degrades quietly on CodeNotSupported. Wrapped as an overlay
// failure it would become a fault report (#1333).
func TestManager_UnknownPlacement(t *testing.T) {
	t.Parallel()

	// An undeclared placement is the only way to make the renderer refuse.
	// render/hints/overlay_darwin_test.go checks every declared placement draws.
	const unknownPlacement = "floating"

	cfg := config.DefaultConfig()
	cfg.Hints.UI.Placement = unknownPlacement

	// Skips BuildComponents, since the hints overlay shares the manager's window
	// and this draw never gets to one.
	hintOverlay, err := hints.NewOverlayWithWindow(cfg.Hints, zap.NewNop(), nil)
	if err != nil {
		t.Fatalf("NewOverlayWithWindow() error = %v", err)
	}

	mgr := &darwin.Manager{Base: manager.NewBase(zap.NewNop())}
	mgr.UseHintOverlay(hintOverlay)

	drawn := []*hints.Hint{hints.NewHint("AA", image.Pt(100, 100), image.Pt(20, 20), "")}

	drawErr := mgr.DrawHintsWithStyle(drawn, hints.BuildStyle(cfg.Hints, nil))
	if !derrors.IsNotSupported(drawErr) {
		t.Errorf(
			"DrawHintsWithStyle with an unrecognized placement = %v (code %q), "+
				"want CodeNotSupported: the caller reports it as an overlay failure otherwise",
			drawErr, derrors.GetCode(drawErr),
		)
	}

	// A declared placement still draws without an error.
	cfg.Hints.UI.Placement = config.HintPlacementDefault

	drawnErr := mgr.DrawHintsWithStyle(drawn, hints.BuildStyle(cfg.Hints, nil))
	if drawnErr != nil {
		t.Errorf("DrawHintsWithStyle(%q) = %v, want nil", config.HintPlacementDefault, drawnErr)
	}
}
