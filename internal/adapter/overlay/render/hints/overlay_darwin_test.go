//go:build darwin

package hints

import (
	"image"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// unknownPlacement is a `hints.ui.placement` value the vocabulary doesn't
// declare, shaped like a future placement.
const unknownPlacement = "floating"

func TestHintPlacementValue_AllPlacements(t *testing.T) {
	t.Parallel()

	byValue := make(map[int]string)

	for _, placement := range config.HintPlacements() {
		value, err := hintPlacementValue(placement)
		if err != nil {
			t.Errorf("hintPlacementValue(%q) error = %v, want a constant", placement, err)

			continue
		}

		clashing, taken := byValue[value]
		if taken {
			t.Errorf(
				"placements %q and %q both draw as C constant %d; "+
					"hintPlacementValue is missing a case",
				clashing, placement, value,
			)
		}

		byValue[value] = placement
	}
}

// A style can get to the overlay before validation. Linux and Windows match
// (badge.ResolveHintOffset).
func TestHintPlacementValue_Unset(t *testing.T) {
	t.Parallel()

	unset, err := hintPlacementValue("")
	if err != nil {
		t.Fatalf(`hintPlacementValue("") error = %v, want the default's constant`, err)
	}

	fallback, err := hintPlacementValue(config.HintPlacementDefault)
	if err != nil {
		t.Fatalf("hintPlacementValue(%q) error = %v", config.HintPlacementDefault, err)
	}

	if unset != fallback {
		t.Errorf(
			"hintPlacementValue(\"\") = %d, want %d (the value of %q)",
			unset, fallback, config.HintPlacementDefault,
		)
	}
}

// placementStyle is a resolved hint style that varies only in placement.
func placementStyle(t *testing.T, placement string) StyleMode {
	t.Helper()

	cfg := config.DefaultConfig()
	cfg.Hints.UI.Placement = placement

	return BuildStyle(cfg.Hints, nil)
}

// drawnHints is one hint. The draw refuses an empty set first, so placement
// tests need a non-empty one.
func drawnHints() []*Hint {
	return []*Hint{NewHint("AA", image.Pt(100, 100), image.Pt(20, 20), "")}
}

// newTestOverlay builds a hint renderer with no window. C draw calls return on
// a nil window, so this runs the Go side of a draw, where placement resolves.
func newTestOverlay(t *testing.T) *Overlay {
	t.Helper()

	overlay, err := NewOverlayWithWindow(config.DefaultConfig().Hints, zap.NewNop(), nil)
	if err != nil {
		t.Fatalf("NewOverlayWithWindow() error = %v", err)
	}

	return overlay
}

func TestOverlay_UnknownPlacement(t *testing.T) {
	t.Parallel()

	err := newTestOverlay(t).DrawHintsWithStyle(drawnHints(), placementStyle(t, unknownPlacement))
	if !derrors.IsNotSupported(err) {
		t.Errorf(
			"DrawHintsWithStyle with an unrecognized placement = %v (code %q), "+
				"want CodeNotSupported: the hints would be drawn at the bottom instead",
			err, derrors.GetCode(err),
		)
	}

	// Declared placements still draw.
	for _, placement := range config.HintPlacements() {
		drawErr := newTestOverlay(t).DrawHintsWithStyle(drawnHints(), placementStyle(t, placement))
		if drawErr != nil {
			t.Errorf("DrawHintsWithStyle(%q) = %v, want nil", placement, drawErr)
		}
	}
}

// Placement resolves once above both routes. The architecture test checks the
// constant each route passes to Objective-C.
func TestOverlay_UnknownPlacementRedraw(t *testing.T) {
	t.Parallel()

	overlay := newTestOverlay(t)

	firstErr := overlay.DrawHintsWithStyle(
		drawnHints(),
		placementStyle(t, config.HintPlacementDefault),
	)
	if firstErr != nil {
		t.Fatalf("DrawHintsWithStyle() error = %v, want the first draw to land", firstErr)
	}

	// Structurally different, so the "nothing changed" shortcut doesn't apply.
	redrawn := append(drawnHints(), NewHint("AB", image.Pt(300, 400), image.Pt(20, 20), ""))

	err := overlay.DrawHintsWithStyle(redrawn, placementStyle(t, unknownPlacement))
	if !derrors.IsNotSupported(err) {
		t.Errorf(
			"redraw with an unrecognized placement = %v (code %q), want CodeNotSupported",
			err, derrors.GetCode(err),
		)
	}
}

// An empty set clears the labels and needs no placement.
func TestOverlay_UnknownPlacementEmpty(t *testing.T) {
	t.Parallel()

	err := newTestOverlay(t).DrawHintsWithStyle(nil, placementStyle(t, unknownPlacement))
	if err != nil {
		t.Errorf("DrawHintsWithStyle(nil) = %v, want nil: an empty set clears the overlay", err)
	}
}
