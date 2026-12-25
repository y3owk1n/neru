//go:build linux

package linux

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	hintscomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// These tests check two hint placement decisions this overlay makes: where a
// refused placement surfaces, and which badge edge the C renderer merges the
// connector tail into. Offsets and geometry are shared with Windows and tested
// in render/badge.

// A backend is attached because without one every draw reports CodeNotSupported.
func TestLinuxOverlayManager_BadPlacement(t *testing.T) {
	mgr := &Manager{x11: &x11Overlay{}}

	cfg := config.DefaultConfig()
	cfg.Hints.UI.Placement = "floating"

	err := mgr.DrawHintsWithStyle(nil, hintscomponent.BuildStyle(cfg.Hints, nil))
	if !derrors.IsNotSupported(err) {
		t.Errorf(
			"DrawHintsWithStyle with an unrecognized placement returned %v (code %q), "+
				"want CodeNotSupported: the hints would be drawn centered instead",
			err, derrors.GetCode(err),
		)
	}

	// Declared values still draw.
	for _, placement := range config.HintPlacements() {
		cfg.Hints.UI.Placement = placement

		drawErr := mgr.DrawHintsWithStyle(nil, hintscomponent.BuildStyle(cfg.Hints, nil))
		if drawErr != nil {
			t.Errorf("DrawHintsWithStyle(%q) = %v, want nil", placement, drawErr)
		}
	}
}

func TestHintTailEdge(t *testing.T) {
	target := image.Pt(200, 150)

	badgeRect, arrow, hasArrow := badge.PlaceHint(target, 40, 20, 4, badge.HintBelow, 1)
	if edge := hintTailEdge(badgeRect, arrow, hasArrow); edge != hintTailTop {
		t.Errorf(
			"bottom placement (arrow points up) should merge the tail into the top edge, got %d",
			edge,
		)
	}

	badgeRect, arrow, hasArrow = badge.PlaceHint(target, 40, 20, 4, badge.HintAbove, 1)
	if edge := hintTailEdge(badgeRect, arrow, hasArrow); edge != hintTailBottom {
		t.Errorf(
			"top placement (arrow points down) should merge the tail into the bottom edge, got %d",
			edge,
		)
	}

	badgeRect, arrow, hasArrow = badge.PlaceHint(target, 40, 20, 4, badge.HintOnTarget, 1)
	if edge := hintTailEdge(badgeRect, arrow, hasArrow); edge != hintTailNone {
		t.Errorf("center placement should have no tail, got %d", edge)
	}
}
