//go:build linux && cgo

package linux

import (
	"image"
	"sync"
	"testing"

	recursivegridcomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/domain"
)

// A duration of 0 draws the new depth at once, as on macOS and Windows.
func TestSharedOverlay_RecursiveGridZeroDuration(t *testing.T) {
	t.Parallel()

	surface := &recordingSurface{scale: 1}
	overlay := &sharedOverlay{srf: surface, renderMu: &sync.Mutex{}}
	dims := domain.GridDimensions{Cols: 2, Rows: 2}

	for depth, bounds := range []image.Rectangle{image.Rect(0, 0, 400, 400), image.Rect(200, 200, 400, 400)} {
		overlay.drawRecursiveGridWithSubKeyPreview(
			bounds, depth, "abcd", dims, "", domain.GridDimensions{},
			recursivegridcomponent.Style{}, recursivegridcomponent.VirtualPointerState{},
			true, 0,
		)
	}

	if overlay.animStop != nil {
		overlay.cancelAnimation()
		t.Fatal("a zero duration started a transition")
	}
}
