//go:build integration && darwin

package accessibility_test

import (
	"image"
	"sync"
	"testing"
	"time"

	darwinplatform "github.com/y3owk1n/neru/internal/adapter/platform/darwin"
)

// These tests are for the darwin platform package but live here because they
// share the global cursor with TestAccessibilityAdapterIntegration. Packages
// run concurrently and would fight over it.
//
// eventMouseMoved is kCGEventMouseMoved for the CGEvent bridge.
const (
	eventMouseMoved = 5
	// buttonLeft is kCGMouseButtonLeft. Plain moves ignore the button.
	buttonLeft = 0
)

// TestSmoothCursorSettles matters most under Accessibility Zoom, where
// each step also pans the viewport and drags the cursor.
func TestSmoothCursorSettles(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	requireDesktop(t)
	requireInputPermission(t)

	zoomed := darwinplatform.IsScreenZoomed()
	if zoomed {
		t.Log("Accessibility Zoom is engaged — exercising the zoomed path")
	}

	bounds := darwinplatform.ActiveScreenBounds()
	if bounds.Empty() {
		t.Skip("no active screen bounds")
	}

	startPos := darwinplatform.CursorPosition()
	defer darwinplatform.MoveMouse(startPos, true)

	width := bounds.Dx()
	height := bounds.Dy()
	targets := []image.Point{
		{X: bounds.Min.X + width/10, Y: bounds.Min.Y + height/10},
		{X: bounds.Min.X + width*9/10, Y: bounds.Min.Y + height*9/10},
		{X: bounds.Min.X + width/2, Y: bounds.Min.Y + height/2},
		{X: bounds.Min.X + width/10, Y: bounds.Min.Y + height*9/10},
	}

	const (
		tolerance     = 1
		settleTimeout = 3 * time.Second
	)

	for _, target := range targets {
		darwinplatform.MoveMouseSmooth(target, 20, eventMouseMoved, buttonLeft)

		var landed image.Point

		deadline := time.Now().Add(settleTimeout)

		for {
			landed = darwinplatform.CursorPosition()

			offset := landed.Sub(target)
			if offset.X >= -tolerance && offset.X <= tolerance &&
				offset.Y >= -tolerance && offset.Y <= tolerance {
				break
			}

			if time.Now().After(deadline) {
				t.Errorf(
					"MoveMouseSmooth(%v) settled at %v, off by %v; zoomed=%t",
					target, landed, offset, zoomed,
				)

				break
			}

			time.Sleep(10 * time.Millisecond)
		}

		// While zoomed, the viewport must follow too or the cursor is off
		// screen.
		if viewport, ok := darwinplatform.ZoomViewportAt(landed); ok && !landed.In(viewport) {
			t.Errorf(
				"MoveMouseSmooth(%v) landed at %v, outside the zoom viewport %v",
				target, landed, viewport,
			)
		}
	}
}

// TestDirectMoveMidAnimation is timing dependent, so the delay
// sweeps a whole animation.
func TestDirectMoveMidAnimation(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	requireDesktop(t)
	requireInputPermission(t)

	bounds := darwinplatform.ActiveScreenBounds()
	if bounds.Empty() {
		t.Skip("no active screen bounds")
	}

	startPos := darwinplatform.CursorPosition()
	defer darwinplatform.MoveMouse(startPos, true)

	animationTarget := image.Point{
		X: bounds.Min.X + bounds.Dx()*9/10,
		Y: bounds.Min.Y + bounds.Dy()*9/10,
	}
	directTarget := image.Point{
		X: bounds.Min.X + bounds.Dx()/6,
		Y: bounds.Min.Y + bounds.Dy()/4,
	}

	const (
		maxInterruptDelayMs = 40
		repeats             = 2
	)

	for delayMs := range maxInterruptDelayMs + 1 {
		for range repeats {
			darwinplatform.MoveMouseSmooth(animationTarget, 20, eventMouseMoved, buttonLeft)
			time.Sleep(time.Duration(delayMs) * time.Millisecond)
			darwinplatform.MoveMouse(directTarget, true)

			time.Sleep(60 * time.Millisecond)

			landed := darwinplatform.CursorPosition()
			if landed != directTarget {
				t.Fatalf(
					"interrupting a smooth move after %dms left the cursor at %v, want %v (off by %v) — "+
						"a canceled animation step landed after the direct move",
					delayMs,
					landed,
					directTarget,
					landed.Sub(directTarget),
				)
			}
		}
	}
}

// TestConcurrentMovesInViewport matters while zoomed, where
// interleaved pan and post halves can leave the cursor outside the magnified
// region.
func TestConcurrentMovesInViewport(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	requireDesktop(t)

	bounds := darwinplatform.ActiveScreenBounds()
	if bounds.Empty() {
		t.Skip("no active screen bounds")
	}

	if _, zoomed := darwinplatform.ZoomViewportAt(darwinplatform.CursorPosition()); !zoomed {
		t.Log("Accessibility Zoom is not engaged — this only checks for races, not visibility")
	}

	startPos := darwinplatform.CursorPosition()
	defer darwinplatform.MoveMouse(startPos, true)

	// Far apart so an interleaved pan and post can't agree by chance.
	targets := []image.Point{
		{X: bounds.Min.X + bounds.Dx()/10, Y: bounds.Min.Y + bounds.Dy()/10},
		{X: bounds.Min.X + bounds.Dx()*9/10, Y: bounds.Min.Y + bounds.Dy()*9/10},
		{X: bounds.Min.X + bounds.Dx()*9/10, Y: bounds.Min.Y + bounds.Dy()/10},
		{X: bounds.Min.X + bounds.Dx()/10, Y: bounds.Min.Y + bounds.Dy()*9/10},
	}

	const (
		rounds        = 40
		movesPerRound = 6
	)

	for round := range rounds {
		var movers sync.WaitGroup

		for _, target := range targets {
			movers.Add(1)

			go func(destination image.Point) {
				defer movers.Done()

				for range movesPerRound {
					darwinplatform.MoveMouse(destination, true)
				}
			}(target)
		}

		movers.Wait()
		time.Sleep(80 * time.Millisecond)

		landed := darwinplatform.CursorPosition()

		viewport, zoomed := darwinplatform.ZoomViewportAt(landed)
		if !zoomed {
			continue
		}

		if !landed.In(viewport) {
			t.Fatalf(
				"round %d: concurrent moves left the cursor at %v, outside the magnified region %v — "+
					"a pan and a post from different moves interleaved",
				round,
				landed,
				viewport,
			)
		}
	}
}
