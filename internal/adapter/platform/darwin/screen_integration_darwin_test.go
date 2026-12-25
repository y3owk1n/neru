//go:build integration && darwin

package darwin_test

import (
	"image"
	"os"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
)

// A cursor on the primary's top row is on the primary, not on a display
// stacked above it. Needs that arrangement, and moves the cursor.
func TestActiveScreenBounds_TopRow(t *testing.T) {
	if os.Getenv("NERU_DESKTOP_TESTS") == "" {
		t.Skip("skipping desktop-driving test; run `just test-desktop` to include it")
	}

	var primary, above image.Rectangle

	for _, screen := range darwin.Screens() {
		if screen.Bounds.Min == (image.Point{}) {
			primary = screen.Bounds
		}
	}

	for _, screen := range darwin.Screens() {
		bounds := screen.Bounds
		if bounds.Max.Y == primary.Min.Y && bounds.Min.X < primary.Max.X &&
			bounds.Max.X > primary.Min.X {
			above = bounds
		}
	}

	if primary.Empty() || above.Empty() {
		t.Skip("needs a display stacked directly above the primary")
	}

	before := darwin.CursorPosition()
	t.Cleanup(func() { darwin.MoveMouse(before, true) })

	target := image.Point{X: max(primary.Min.X, above.Min.X) + 10, Y: primary.Min.Y}
	darwin.MoveMouse(target, true)

	// The move is posted, so wait for the cursor to land.
	for deadline := time.Now().Add(time.Second); darwin.CursorPosition() != target; {
		if time.Now().After(deadline) {
			t.Fatalf("cursor at %v, never reached %v", darwin.CursorPosition(), target)
		}

		time.Sleep(10 * time.Millisecond)
	}

	if got := darwin.ActiveScreenBounds(); got != primary {
		t.Errorf(
			"active screen = %v with the cursor on the primary's top row, want %v",
			got,
			primary,
		)
	}
}
