package badge_test

import (
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Badge and arrow placement math shared by every hint overlay. Tested here so
// it runs on every CI leg. The Windows caller is behind a build tag.

func TestPlaceHint_CenterHasNoArrow(t *testing.T) {
	t.Parallel()

	target := image.Pt(100, 100)
	rect, arrow, hasArrow := badge.PlaceHint(target, 40, 20, 4, badge.HintOnTarget, 1)

	if hasArrow {
		t.Fatalf("center placement should not draw an arrow, got %+v", arrow)
	}
	// Center placement keeps the badge centered on the target.
	if got := rect.Min.X + rect.Dx()/2; got != target.X {
		t.Errorf("badge center X = %d, want %d", got, target.X)
	}

	if got := rect.Min.Y + rect.Dy()/2; got != target.Y {
		t.Errorf("badge center Y = %d, want %d", got, target.Y)
	}
}

func TestPlaceHint_Bottom(t *testing.T) {
	t.Parallel()

	target := image.Pt(200, 150)
	badgeWidth, badgeHeight, radius := 40, 20, 4
	rect, arrow, hasArrow := badge.PlaceHint(
		target,
		badgeWidth,
		badgeHeight,
		radius,
		badge.HintBelow,
		1,
	)

	if !hasArrow {
		t.Fatal("bottom placement should draw an arrow")
	}

	// Badge sits below the target, offset by the gap and twice the arrow
	// height, as macOS places it.
	wantTop := target.Y + badge.HintGap + 2*badge.HintArrowHeight
	if rect.Min.Y != wantTop {
		t.Errorf("badge top = %d, want %d", rect.Min.Y, wantTop)
	}

	if got := rect.Min.X + rect.Dx()/2; got != target.X {
		t.Errorf(
			"badge is not horizontally centered on target: center X = %d, want %d",
			got,
			target.X,
		)
	}

	// The arrow base is flush with the badge top edge and the tip points up,
	// ending on the target as on macOS.
	if arrow.BaseLeft.Y != rect.Min.Y || arrow.BaseRight.Y != rect.Min.Y {
		t.Errorf("arrow base not on badge top edge: baseLeft=%v baseRight=%v top=%d",
			arrow.BaseLeft, arrow.BaseRight, rect.Min.Y)
	}

	if arrow.Tip.Y >= arrow.BaseLeft.Y {
		t.Errorf(
			"bottom-placement arrow tip should point up (above base): tip=%v base=%v",
			arrow.Tip,
			arrow.BaseLeft,
		)
	}

	if arrow.Tip.X != target.X {
		t.Errorf("arrow tip X = %d, want %d (aligned with target)", arrow.Tip.X, target.X)
	}

	if wantTipY := target.Y; arrow.Tip.Y != wantTipY {
		t.Errorf("arrow tip Y = %d, want %d", arrow.Tip.Y, wantTipY)
	}

	assertArrowSymmetry(t, arrow, target.X)
}

func TestPlaceHint_Top(t *testing.T) {
	t.Parallel()

	target := image.Pt(200, 150)
	badgeWidth, badgeHeight, radius := 40, 20, 4
	rect, arrow, hasArrow := badge.PlaceHint(
		target,
		badgeWidth,
		badgeHeight,
		radius,
		badge.HintAbove,
		1,
	)

	if !hasArrow {
		t.Fatal("top placement should draw an arrow")
	}

	// Badge sits above the target.
	wantBottom := target.Y - badge.HintGap - badge.HintArrowHeight
	if rect.Max.Y != wantBottom {
		t.Errorf("badge bottom = %d, want %d", rect.Max.Y, wantBottom)
	}

	// The arrow base is flush with the badge bottom edge and the tip points down
	// at the target.
	if arrow.BaseLeft.Y != rect.Max.Y || arrow.BaseRight.Y != rect.Max.Y {
		t.Errorf("arrow base not on badge bottom edge: baseLeft=%v baseRight=%v bottom=%d",
			arrow.BaseLeft, arrow.BaseRight, rect.Max.Y)
	}

	if arrow.Tip.Y <= arrow.BaseLeft.Y {
		t.Errorf(
			"top-placement arrow tip should point down (below base): tip=%v base=%v",
			arrow.Tip,
			arrow.BaseLeft,
		)
	}

	if wantTipY := target.Y; arrow.Tip.Y != wantTipY {
		t.Errorf("arrow tip Y = %d, want %d", arrow.Tip.Y, wantTipY)
	}

	assertArrowSymmetry(t, arrow, target.X)
}

func TestPlaceHint_OddBadgeSize(t *testing.T) {
	t.Parallel()

	target := image.Pt(100, 100)

	centered, _, _ := badge.PlaceHint(target, 41, 21, 4, badge.HintOnTarget, 1)
	if want := image.Rect(80, 90, 121, 111); centered != want {
		t.Errorf("center placement badge = %v, want %v", centered, want)
	}

	below, _, _ := badge.PlaceHint(target, 41, 21, 4, badge.HintBelow, 1)
	if want := image.Rect(80, 103, 121, 124); below != want {
		t.Errorf("bottom placement badge = %v, want %v", below, want)
	}
}

func TestHintRadius_ReservesArrowFlatEdge(t *testing.T) {
	t.Parallel()

	// Center placement is never capped, because the arrow doesn't exist there.
	if got := badge.HintRadius(100, 40, badge.HintOnTarget, 1); got != 100 {
		t.Errorf("center radius should be unchanged, got %d", got)
	}

	// A radius large enough to consume the whole flat edge is capped so the
	// connector arrow still has somewhere to attach.
	// halfW = 20, so max = `20 - HintArrowMinHalfBase`.
	if got, want := badge.HintRadius(
		1000,
		40,
		badge.HintBelow,
		1,
	), 20-badge.HintArrowMinHalfBase; got != want {
		t.Errorf("oversized radius = %d, want capped to %d", got, want)
	}

	// A normal radius that already leaves room is left untouched.
	if got := badge.HintRadius(6, 40, badge.HintAbove, 1); got != 6 {
		t.Errorf("normal radius should be unchanged, got %d", got)
	}
}

func TestPlaceHint_FullPillKeepsArrow(t *testing.T) {
	t.Parallel()

	// A full-pill radius on a top or bottom hint must still draw an arrow once
	// the radius is capped. Uncapped, the base spans the whole badge and both
	// native renderers collapse it to a point.
	target := image.Pt(200, 150)
	badgeWidth, badgeHeight := 40, 24

	radius := badge.HintRadius(1000, badgeWidth, badge.HintBelow, 1)
	rect, arrow, hasArrow := badge.PlaceHint(
		target,
		badgeWidth,
		badgeHeight,
		radius,
		badge.HintBelow,
		1,
	)

	if !hasArrow {
		t.Fatal("full-pill bottom placement should still draw an arrow")
	}

	if arrow.BaseLeft.X >= arrow.BaseRight.X {
		t.Errorf(
			"arrow base collapsed to a point: baseLeft=%v baseRight=%v",
			arrow.BaseLeft,
			arrow.BaseRight,
		)
	}
	// The base must stay within the flat span the (capped) radius leaves, so the
	// native renderer does not clamp it away.
	flatLeft := rect.Min.X + radius

	flatRight := rect.Max.X - radius
	if arrow.BaseLeft.X < flatLeft || arrow.BaseRight.X > flatRight {
		t.Errorf("arrow base %v..%v escapes flat span [%d,%d]",
			arrow.BaseLeft, arrow.BaseRight, flatLeft, flatRight)
	}
}

// macOS draws the arrow in points: a 1 pt gap, a 1 pt arrow 3.5 pt wide. A
// backend scales them, so at 2x a badge below sits 6 px off and the base is 8 px.
func TestPlaceHint_Scale(t *testing.T) {
	t.Parallel()

	target := image.Pt(200, 150)

	tests := []struct {
		scale              float64
		wantTop, wantHalfB int
	}{
		{scale: 1, wantTop: 153, wantHalfB: 2},
		{scale: 2, wantTop: 156, wantHalfB: 4},
	}

	for _, test := range tests {
		rect, arrow, hasArrow := badge.PlaceHint(target, 40, 20, 4, badge.HintBelow, test.scale)
		if !hasArrow {
			t.Fatalf("scale %v: no arrow", test.scale)
		}

		if rect.Min.Y != test.wantTop {
			t.Errorf("scale %v: badge top = %d, want %d", test.scale, rect.Min.Y, test.wantTop)
		}

		if got := target.X - arrow.BaseLeft.X; got != test.wantHalfB {
			t.Errorf("scale %v: arrow half-base = %d, want %d", test.scale, got, test.wantHalfB)
		}
	}
}

func assertArrowSymmetry(t *testing.T, arrow badge.HintArrow, centerX int) {
	t.Helper()

	leftGap := centerX - arrow.BaseLeft.X

	rightGap := arrow.BaseRight.X - centerX
	if leftGap != rightGap {
		t.Errorf("arrow base not symmetric about center: left=%d right=%d", leftGap, rightGap)
	}

	if leftGap <= 0 {
		t.Errorf("arrow base has non-positive width: half-base=%d", leftGap)
	}
}

func TestResolveHintOffset_AllPlacements(t *testing.T) {
	t.Parallel()

	want := map[string]badge.HintOffset{
		config.HintPlacementTop:    badge.HintAbove,
		config.HintPlacementCenter: badge.HintOnTarget,
		config.HintPlacementBottom: badge.HintBelow,
	}

	for _, placement := range config.HintPlacements() {
		t.Run(placement, func(t *testing.T) {
			t.Parallel()

			offset, err := badge.ResolveHintOffset(placement)
			if err != nil {
				t.Fatalf("ResolveHintOffset(%q) error = %v, want an offset", placement, err)
			}

			if offset != want[placement] {
				t.Errorf("ResolveHintOffset(%q) = %v, want %v", placement, offset, want[placement])
			}
		})
	}

	if len(want) != len(config.HintPlacements()) {
		t.Fatalf(
			"the vocabulary has %d values but this test maps %d; every one needs an expected offset",
			len(config.HintPlacements()),
			len(want),
		)
	}
}

// Matches macOS (TestHintPlacementValue_Unset). A style can get
// to an overlay before config is applied.
func TestResolveHintOffset_Unset(t *testing.T) {
	t.Parallel()

	unset, err := badge.ResolveHintOffset("")
	if err != nil {
		t.Fatalf(`ResolveHintOffset("") error = %v, want the default's offset`, err)
	}

	fallback, err := badge.ResolveHintOffset(config.HintPlacementDefault)
	if err != nil {
		t.Fatalf("ResolveHintOffset(%q) error = %v", config.HintPlacementDefault, err)
	}

	if unset != fallback {
		t.Errorf(`ResolveHintOffset("") = %v, want %v (the offset of %q)`,
			unset, fallback, config.HintPlacementDefault)
	}
}

func TestResolveHintOffset_UnknownPlacement(t *testing.T) {
	t.Parallel()

	offset, err := badge.ResolveHintOffset("floating")
	if err == nil {
		t.Fatalf("ResolveHintOffset(%q) = %v, nil; an unrecognized placement must be refused",
			"floating", offset)
	}

	if !derrors.IsNotSupported(err) {
		t.Errorf("ResolveHintOffset returned %v (code %q), want CodeNotSupported",
			err, derrors.GetCode(err))
	}
}
