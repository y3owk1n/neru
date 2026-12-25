//go:build linux && cgo

package linux

import (
	"image"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	gridcomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
)

// subgridCancelWait is how long the cancel below gets before the test calls it
// missing. Generous because only a failure waits this long.
const subgridCancelWait = 10 * time.Second

// subgridTestKeys is one key per subgrid cell. These managers have no render
// components, so the test sets the keys on the backend. Without them the
// subgrid draws with no labels.
const subgridTestKeys = "abcdefghi"

// beginFrame picks the writable Wayland buffer. Clearing first wipes the buffer
// on screen and wlroots shows a stale grid.
func TestLinuxOverlayManager_SubgridBegin(t *testing.T) {
	t.Parallel()

	overlayManager, surface := gridOnSurface(t)

	overlayManager.ShowSubgrid(firstGridCell(), gridcomponent.Style{}, noGridPointer)

	want := []string{"beginFrame", "surfaceClear", "surfaceFlush"}
	if !slices.Equal(surface.frameOps, want) {
		t.Errorf("frame ran %v, want %v", surface.frameOps, want)
	}
}

// The fake animation below needs renderMu after the stop. It uses TryLock, so a
// deadlock fails the test and doesn't hang it.
func TestLinuxOverlayManager_SubgridCancel(t *testing.T) {
	t.Parallel()

	overlayManager, _ := recordingManager()

	animStop := make(chan struct{})
	animDone := make(chan struct{})
	overlayManager.x11.animStop = animStop
	overlayManager.x11.animDone = animDone

	var lockWasFree atomic.Bool

	go func() {
		defer close(animDone)

		<-animStop

		if overlayManager.renderMu.TryLock() {
			lockWasFree.Store(true)
			overlayManager.renderMu.Unlock()
		}
	}()

	overlayManager.ShowSubgrid(firstGridCell(), gridcomponent.Style{}, noGridPointer)

	select {
	case <-animDone:
	case <-time.After(subgridCancelWait):
		t.Fatal("the animation was never canceled; it would paint over the subgrid")
	}

	if !lockWasFree.Load() {
		t.Error("the animation was canceled with renderMu held; " +
			"a goroutine that takes it on every frame never reaches the stop signal")
	}
}

// #1491. wantSubgridOnly is the expected screen (see paintSubgridSurface in
// overlay_shared_cgo.go).
func TestLinuxOverlayManager_SubgridRedraw(t *testing.T) {
	t.Parallel()

	// wantSubgridOnly is everything an open subgrid puts on this surface: one
	// upper-cased label per subgridTestKeys character, then the pointer stand-in. A
	// parent cell label ("AAAA" and its fifteen siblings) anywhere here is the bug.
	wantSubgridOnly := []string{
		"A", "B", "C", "D", "E", "F", "G", "H", "I",
		gridPointerAppearance.Char,
	}

	// The pointer arrives with the open (#1492), so moving it below repaints the
	// same content.
	repaints := []struct {
		name    string
		repaint func(*Manager)
	}{
		{
			name: "a narrowing keystroke",
			repaint: func(overlayManager *Manager) {
				overlayManager.UpdateGridMatches("a")
			},
		},
		{
			name: "the pointer moving",
			repaint: func(overlayManager *Manager) {
				overlayManager.DrawGridPointer(
					manager.ModeGrid,
					image.Pt(300, 300),
					gridPointerAppearance,
				)
			},
		},
	}

	for _, testCase := range repaints {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			overlayManager, surface := gridOnSurface(t)
			overlayManager.x11.sublayerKeys = subgridTestKeys

			overlayManager.ShowSubgrid(
				firstGridCell(),
				gridcomponent.Style{},
				gridPointerAt(image.Pt(120, 240)),
			)

			opened := surface.paintedStrings()
			openedRects := slices.Clone(surface.rects)

			if !slices.Equal(opened, wantSubgridOnly) {
				t.Fatalf("the open painted %v, want %v — the subgrid and nothing under it",
					opened, wantSubgridOnly)
			}

			surface.forget()

			testCase.repaint(overlayManager)

			if !slices.Equal(surface.paintedStrings(), opened) {
				t.Errorf("the repaint painted %v, want the %v the open left",
					surface.paintedStrings(), opened)
			}

			if !slices.Equal(surface.rects, openedRects) {
				t.Errorf("the repaint drew %d rectangles, want the %d the open left, unmoved",
					len(surface.rects), len(openedRects))
			}
		})
	}
}
