//go:build integration && darwin

package accessibility_test

import (
	"context"
	"image"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility"
	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/native"
	"github.com/y3owk1n/neru/v2/internal/adapter/logger"
	darwinplatform "github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// TestAccessibilityAdapterIntegration needs accessibility permission and may
// fail in headless CI.
func TestAccessibilityAdapterIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	requireDesktop(t)

	log := logger.Get()
	client := native.New(log, nil)

	adapter := accessibility.NewAdapter(log, client, false)
	system := darwinplatform.NewSystemAdapter()

	// The deadline can't interrupt a wedged AX query, runWithinBudget catches
	// that. The budget is far above modes.HintTimeout (5s).
	ctx, cancel := context.WithTimeout(context.Background(), integrationScanBudget)
	defer cancel()

	t.Run("ScreenBounds", func(t *testing.T) {
		screenBounds, screenBoundsErr := system.ScreenBounds(ctx)
		if screenBoundsErr != nil {
			t.Fatalf("ScreenBounds() error = %v, want nil", screenBoundsErr)
		}

		if screenBounds.Empty() {
			t.Error("ScreenBounds() returned empty bounds")
		}
	})

	t.Run("CursorPosition", func(t *testing.T) {
		pos, err := system.CursorPosition(ctx)
		if err != nil {
			t.Fatalf("CursorPosition() error = %v, want nil", err)
		}

		// The cursor may be on another display, so only check the position is
		// plausible. Catches a zero point on error or a leaked Cocoa flip
		// (negative Y).
		const sane = 100000

		if pos.X < -sane || pos.X > sane || pos.Y < -sane || pos.Y > sane {
			t.Errorf("CursorPosition() = %v, outside any plausible desktop coordinate range", pos)
		}

		// Two reads without moving must match, or the position isn't coming
		// from HID state.
		again, err := system.CursorPosition(ctx)
		if err != nil {
			t.Fatalf("second CursorPosition() error = %v, want nil", err)
		}

		if again != pos {
			t.Errorf("CursorPosition() is unstable without a move: got %v then %v", pos, again)
		}
	})

	t.Run("MoveCursorToPoint", func(t *testing.T) {
		requireInputPermission(t)

		startPos, startPosErr := system.CursorPosition(ctx)
		if startPosErr != nil {
			t.Fatalf("CursorPosition() error = %v, want nil", startPosErr)
		}

		target := image.Point{X: startPos.X + 10, Y: startPos.Y + 10}

		startPosErr = system.MoveCursorToPoint(ctx, target, false)
		if startPosErr != nil {
			t.Errorf("MoveCursorToPoint() error = %v, want nil", startPosErr)
		}

		// Smooth path (bypassSmooth=false). Only check the animation gets to the
		// target. The direct path subtest checks exact placement.
		deadline := time.Now().Add(time.Second)

		newPos, newPosErr := system.CursorPosition(ctx)
		if newPosErr != nil {
			t.Fatalf("CursorPosition() error = %v, want nil", newPosErr)
		}

		for newPos != target && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)

			newPos, newPosErr = system.CursorPosition(ctx)
			if newPosErr != nil {
				t.Fatalf("CursorPosition() error = %v, want nil", newPosErr)
			}
		}

		if newPos != target {
			t.Errorf(
				"MoveCursorToPoint(%v) from %v settled at %v; the smooth move never reached its target",
				target,
				startPos,
				newPos,
			)
		}
	})

	t.Run("MoveCursorToPoint bypassSmooth", func(t *testing.T) {
		// Without the permission the call succeeds but the cursor never moves,
		// so the pass would mean nothing.
		requireInputPermission(t)

		startPos, startPosErr := system.CursorPosition(ctx)
		if startPosErr != nil {
			t.Fatalf("CursorPosition() error = %v, want nil", startPosErr)
		}

		target := image.Point{X: startPos.X + 20, Y: startPos.Y + 20}

		startPosErr = system.MoveCursorToPoint(ctx, target, true)
		if startPosErr != nil {
			t.Errorf("MoveCursorToPoint(bypassSmooth=true) error = %v, want nil", startPosErr)
		}
	})

	t.Run("MoveCursorToPoint lands on the requested point", func(t *testing.T) {
		requireInputPermission(t)

		// While zoomed, motion posted at the HID tap is rewritten to
		// zoomOrigin+(posted-displayCenter)/zoomFactor. The session tap is exact.
		if darwinplatform.IsScreenZoomed() {
			t.Log("Accessibility Zoom is engaged — exercising the zoomed path")
		}

		// Wait for earlier smooth animations to finish so a trailing frame can't
		// move the cursor mid assertion.
		idleErr := system.WaitForCursorIdle(ctx)
		if idleErr != nil {
			t.Fatalf("WaitForCursorIdle() error = %v, want nil", idleErr)
		}

		time.Sleep(50 * time.Millisecond)

		screenBounds, screenBoundsErr := system.ScreenBounds(ctx)
		if screenBoundsErr != nil {
			t.Fatalf("ScreenBounds() error = %v, want nil", screenBoundsErr)
		}

		startPos, startPosErr := system.CursorPosition(ctx)
		if startPosErr != nil {
			t.Fatalf("CursorPosition() error = %v, want nil", startPosErr)
		}

		defer func() {
			_ = system.MoveCursorToPoint(ctx, startPos, true)
		}()

		// Spread targets so at least one falls outside any zoom viewport.
		width := screenBounds.Dx()
		height := screenBounds.Dy()
		targets := []image.Point{
			{X: screenBounds.Min.X + width/10, Y: screenBounds.Min.Y + height/10},
			{X: screenBounds.Min.X + width/2, Y: screenBounds.Min.Y + height/2},
			{X: screenBounds.Min.X + width*4/5, Y: screenBounds.Min.Y + height*4/5},
		}

		// One point of slack for float64 to int rounding in the bridge.
		const tolerance = 1

		// The window server applies a posted move asynchronously, so poll. A
		// late cursor converges in a frame or two. A misplaced one never does.
		const settleTimeout = 500 * time.Millisecond

		for _, target := range targets {
			moveErr := system.MoveCursorToPoint(ctx, target, true)
			if moveErr != nil {
				t.Fatalf("MoveCursorToPoint(%v) error = %v, want nil", target, moveErr)
			}

			var (
				landed image.Point
				offset image.Point
			)

			deadline := time.Now().Add(settleTimeout)

			for {
				var landedErr error

				landed, landedErr = system.CursorPosition(ctx)
				if landedErr != nil {
					t.Fatalf("CursorPosition() error = %v, want nil", landedErr)
				}

				offset = landed.Sub(target)
				if offset.X >= -tolerance && offset.X <= tolerance &&
					offset.Y >= -tolerance && offset.Y <= tolerance {
					break
				}

				if time.Now().After(deadline) {
					t.Errorf(
						"MoveCursorToPoint(%v) settled at %v, off by %v; zoomed=%t",
						target, landed, offset, darwinplatform.IsScreenZoomed(),
					)

					break
				}

				time.Sleep(5 * time.Millisecond)
			}

			// While zoomed, the viewport must follow too or the cursor is off
			// screen.
			if viewport, zoomed := darwinplatform.ZoomViewportAt(
				landed,
			); zoomed &&
				!landed.In(viewport) {
				t.Errorf(
					"MoveCursorToPoint(%v) landed at %v, outside the zoom viewport %v",
					target, landed, viewport,
				)
			}
		}
	})

	t.Run("ClickableElements queries the live AX tree without error", func(t *testing.T) {
		requireInputPermission(t)

		// A `go test` binary has no window, so the live tree usually yields
		// nothing. Only check the real query completes with no nil entries.
		const minSide = 10

		filter := ports.ElementFilter{
			MinSize:      image.Point{X: minSide, Y: minSide},
			ExcludeRoles: []element.Role{element.RoleWindow},
		}

		var (
			clickableElements []*element.Element
			err               error
		)

		// The scan can hang and ctx can't stop it. See runWithinBudget.
		runWithinBudget(t, "ClickableElements", func() {
			clickableElements, err = adapter.ClickableElements(ctx, filter)
		})

		if err != nil {
			t.Fatalf("ClickableElements() error = %v, want nil", err)
		}

		seen := make(map[element.ID]int, len(clickableElements))

		for idx, found := range clickableElements {
			if found == nil {
				t.Fatalf("element %d is nil", idx)
			}

			if found.ID() == "" {
				t.Errorf("element %d has an empty ID", idx)
			}

			if prev, dup := seen[found.ID()]; dup {
				t.Errorf("elements %d and %d share ID %q", prev, idx, found.ID())
			}

			seen[found.ID()] = idx

			if bounds := found.Bounds(); bounds.Dx() < minSide || bounds.Dy() < minSide {
				t.Errorf(
					"element %d (%q) has bounds %v, smaller than the requested MinSize %v",
					idx, found.ID(), bounds, filter.MinSize,
				)
			}

			if found.Role() == element.RoleWindow {
				t.Errorf("element %d (%q) has an excluded role %q", idx, found.ID(), found.Role())
			}
		}

		t.Logf("live AX tree yielded %d clickable elements", len(clickableElements))
	})
}
