//go:build linux && cgo

package linux

import (
	"image"
	"slices"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	gridcomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	recursivegridcomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
)

// gridPointerAppearance is a pointer look no default produces, so a draw that
// uses it can't be confused with a fallback.
var gridPointerAppearance = manager.PointerAppearance{
	FillColor:  "#123456",
	FontFamily: "Test Sans",
	Char:       "✛",
	FontSize:   20,
}

// noGridPointer is the pointer state when the real cursor is on the selection
// and needs no stand-in.
var noGridPointer recursivegridcomponent.VirtualPointerState

// gridPointerAt is the pointer at point, in gridPointerAppearance.
func gridPointerAt(point image.Point) recursivegridcomponent.VirtualPointerState {
	return recursivegridcomponent.VirtualPointerState{
		Visible:   true,
		Position:  point,
		Size:      gridPointerAppearance.FontSize,
		FillColor: gridPointerAppearance.FillColor,
		Char:      gridPointerAppearance.Char,
		FontName:  gridPointerAppearance.FontFamily,
	}
}

// gridOnSurface draws a grid on a recording surface and forgets the recording,
// so a test sees only what the pointer call painted.
func gridOnSurface(t *testing.T) (*Manager, *recordingSurface) {
	t.Helper()

	overlayManager, surface := recordingManager()

	err := overlayManager.DrawGrid(
		domainGrid.NewGrid("ab", image.Rect(0, 0, 800, 600), zap.NewNop()),
		"",
		gridcomponent.Style{},
	)
	if err != nil {
		t.Fatalf("DrawGrid() error = %v", err)
	}

	surface.forget()

	return overlayManager, surface
}

// #1463. The grid pointer is painted in the grid's repaint, with no separate
// window.
func TestLinuxOverlayManager_PointerGlyph(t *testing.T) {
	t.Parallel()

	overlayManager, surface := gridOnSurface(t)

	overlayManager.DrawGridPointer(
		manager.ModeGrid,
		image.Pt(120, 240),
		gridPointerAppearance,
	)

	painted, found := surface.findText(gridPointerAppearance.Char)
	if !found {
		t.Fatalf("painted %v, want the pointer glyph among them", surface.paintedStrings())
	}

	if painted.center != image.Pt(120, 240) {
		t.Errorf("pointer centered at %v, want the position the mode named", painted.center)
	}

	if painted.fontFamily != gridPointerAppearance.FontFamily {
		t.Errorf("pointer drawn in %q, want the resolved family %q",
			painted.fontFamily, gridPointerAppearance.FontFamily)
	}

	// The surface reports scale 1, so the drawn size is the configured one.
	if painted.fontSize != float64(gridPointerAppearance.FontSize) {
		t.Errorf("pointer drawn at %v points, want the resolved %d",
			painted.fontSize, gridPointerAppearance.FontSize)
	}

	if painted.color != 0xFF123456 {
		t.Errorf("pointer fill = %#08x, want the resolved #123456", painted.color)
	}
}

func TestLinuxOverlayManager_PointerScreen(t *testing.T) {
	t.Parallel()

	overlayManager, surface := gridOnSurface(t)
	overlayManager.SetActiveScreen(image.Rect(1920, 0, 3840, 1080))

	overlayManager.DrawGridPointer(
		manager.ModeGrid,
		image.Pt(120, 240),
		gridPointerAppearance,
	)

	painted, found := surface.findText(gridPointerAppearance.Char)
	if !found {
		t.Fatalf("painted %v, want the pointer glyph among them", surface.paintedStrings())
	}

	if painted.center != image.Pt(2040, 240) {
		t.Errorf("pointer centered at %v, want it translated onto the active monitor",
			painted.center)
	}
}

func TestLinuxOverlayManager_HideRepaint(t *testing.T) {
	t.Parallel()

	overlayManager, surface := gridOnSurface(t)

	overlayManager.DrawGridPointer(
		manager.ModeGrid,
		image.Pt(120, 240),
		gridPointerAppearance,
	)
	surface.forget()

	overlayManager.HideGridPointer(manager.ModeGrid)

	if surface.paintedText(gridPointerAppearance.Char) {
		t.Error("the pointer glyph was painted again after the mode hid it")
	}

	if !surface.paintedText("AAAA") {
		t.Errorf("painted %v, want the grid's own cells back", surface.paintedStrings())
	}
}

// The mode sets the pointer once per chosen cell, so narrowing must keep it.
func TestLinuxOverlayManager_MatchesPointer(t *testing.T) {
	t.Parallel()

	overlayManager, surface := gridOnSurface(t)

	overlayManager.DrawGridPointer(
		manager.ModeGrid,
		image.Pt(120, 240),
		gridPointerAppearance,
	)
	surface.forget()

	overlayManager.UpdateGridMatches("a")

	if !surface.paintedText(gridPointerAppearance.Char) {
		t.Errorf("painted %v, want the pointer still among them", surface.paintedStrings())
	}
}

// Only the typed prefix takes the matched color, as on macOS.
func TestLinuxOverlayManager_MatchedPrefix(t *testing.T) {
	t.Parallel()

	overlayManager, surface := gridOnSurface(t)

	overlayManager.UpdateGridMatches("a")

	painted, found := surface.findText("AAAA")
	if !found || painted.matched != "A" {
		t.Fatalf("AAAA painted %+v, want its matched prefix A", painted)
	}

	for _, other := range surface.texts {
		if !strings.HasPrefix(other.text, "A") && other.matched != "" {
			t.Errorf("unmatched %q painted with matched prefix %q", other.text, other.matched)
		}
	}
}

// #1492 wants one repaint for the subgrid and its pointer. The pointer starts
// elsewhere, so the open has to move it.
func TestLinuxOverlayManager_SubgridPointer(t *testing.T) {
	t.Parallel()

	overlayManager, surface := gridOnSurface(t)
	overlayManager.x11.sublayerKeys = subgridTestKeys

	overlayManager.DrawGridPointer(
		manager.ModeGrid,
		image.Pt(10, 20),
		gridPointerAppearance,
	)
	surface.forget()

	overlayManager.ShowSubgrid(
		firstGridCell(),
		gridcomponent.Style{},
		gridPointerAt(image.Pt(120, 240)),
	)

	if surface.flushes != 1 {
		t.Errorf("the selection keystroke flushed the surface %d times, want 1", surface.flushes)
	}

	painted, found := surface.findText(gridPointerAppearance.Char)
	if !found {
		t.Fatalf("painted %v, want the pointer among them", surface.paintedStrings())
	}

	if painted.center != image.Pt(120, 240) {
		t.Errorf("pointer centered at %v, want the place the selection moved to",
			painted.center)
	}
}

func TestLinuxOverlayManager_SubgridNoPointer(t *testing.T) {
	t.Parallel()

	overlayManager, surface := gridOnSurface(t)
	overlayManager.x11.sublayerKeys = subgridTestKeys

	overlayManager.DrawGridPointer(
		manager.ModeGrid,
		image.Pt(120, 240),
		gridPointerAppearance,
	)
	surface.forget()

	overlayManager.ShowSubgrid(firstGridCell(), gridcomponent.Style{}, noGridPointer)

	if surface.paintedText(gridPointerAppearance.Char) {
		t.Errorf("painted %v, want no pointer: the open carried none",
			surface.paintedStrings())
	}
}

// beginFrame picks the writable Wayland buffer. A clear before it wipes the
// buffer on screen.
func TestLinuxOverlayManager_PointerBegin(t *testing.T) {
	t.Parallel()

	overlayManager, surface := gridOnSurface(t)

	cell := domainGrid.NewGrid("ab", image.Rect(0, 0, 800, 600), zap.NewNop()).AllCells()[0]
	overlayManager.ShowSubgrid(cell, gridcomponent.Style{}, noGridPointer)
	surface.forget()

	overlayManager.DrawGridPointer(
		manager.ModeGrid,
		image.Pt(120, 240),
		gridPointerAppearance,
	)

	want := []string{"beginFrame", "surfaceClear", "surfaceFlush"}
	if !slices.Equal(surface.frameOps, want) {
		t.Errorf("frame ran %v, want %v", surface.frameOps, want)
	}
}

func TestLinuxOverlayManager_PointerRecursive(t *testing.T) {
	t.Parallel()

	overlayManager, surface := gridOnSurface(t)

	overlayManager.DrawGridPointer(
		manager.ModeRecursiveGrid,
		image.Pt(120, 240),
		gridPointerAppearance,
	)

	if len(surface.texts) != 0 || surface.flushes != 0 {
		t.Errorf("recursive grid's pointer painted %v and flushed %d times, want neither",
			surface.paintedStrings(), surface.flushes)
	}
}

// Teardown clears the surface, then hides the pointer (#1492). The flush count
// matters because a repaint without the glyph still counts.
func TestLinuxOverlayManager_HideAfterClear(t *testing.T) {
	t.Parallel()

	overlayManager, surface := gridOnSurface(t)

	overlayManager.DrawGridPointer(
		manager.ModeGrid,
		image.Pt(120, 240),
		gridPointerAppearance,
	)
	overlayManager.Clear()
	surface.forget()

	overlayManager.HideGridPointer(manager.ModeGrid)

	if surface.flushes != 0 {
		t.Errorf("hiding the pointer after a clear flushed the surface %d times, want 0",
			surface.flushes)
	}

	if len(surface.paintedStrings()) != 0 {
		t.Errorf("painted %v onto a surface that was just cleared, want nothing",
			surface.paintedStrings())
	}
}

func TestLinuxOverlayManager_ClearPointer(t *testing.T) {
	t.Parallel()

	overlayManager, surface := gridOnSurface(t)

	overlayManager.DrawGridPointer(
		manager.ModeGrid,
		image.Pt(120, 240),
		gridPointerAppearance,
	)
	overlayManager.Clear()
	surface.forget()

	overlayManager.UpdateGridMatches("a")

	if surface.paintedText(gridPointerAppearance.Char) {
		t.Errorf(
			"painted %v, want no pointer after the surface was cleared",
			surface.paintedStrings(),
		)
	}
}
