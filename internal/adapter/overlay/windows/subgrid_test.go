//go:build windows

package windows

import (
	"image"
	"slices"
	"testing"

	"go.uber.org/zap"
	"golang.org/x/sys/windows"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	gridcomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	recursivegridcomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
)

// recordingWindow is an overlayWindow that paints nothing and records each
// paint call, so tests need no desktop. It's always healthy and on screen.
type recordingWindow struct {
	// texts is every string painted, in order, pointer glyph included.
	texts []string
	// bolds is, per entry of texts, whether it was painted bold.
	bolds []bool
	// sizes is, per entry of texts, the font size it was painted at, in
	// device pixels.
	sizes []float64
	// colors and clips are, per entry of texts, its color and clip. An
	// unclipped paint has an empty clip.
	colors []uint32
	clips  []image.Rectangle
	// rects is every rectangle filled or stroked, in order.
	rects []image.Rectangle
	// fills is every rectangle FillRect painted, in order.
	fills []image.Rectangle
	// scale is what Scale returns. Zero means 1, a 100% display.
	scale float64
	// clears counts Clear calls.
	clears int
}

func (w *recordingWindow) HWND() windows.HWND { return 0 }

func (w *recordingWindow) Healthy() bool { return true }

func (w *recordingWindow) Visible() bool { return true }

func (w *recordingWindow) Bounds() image.Rectangle { return image.Rect(0, 0, 800, 600) }

func (w *recordingWindow) Backend() string   { return "recording" }
func (w *recordingWindow) DCompError() error { return nil }

func (w *recordingWindow) Scale() float64 {
	if w.scale <= 0 {
		return 1
	}

	return w.scale
}

func (w *recordingWindow) Show() {}

func (w *recordingWindow) Hide() {}

func (w *recordingWindow) Clear() { w.clears++ }

func (w *recordingWindow) ResizeToActiveScreen() error { return nil }

func (w *recordingWindow) Destroy() {}

func (w *recordingWindow) FillRect(bounds image.Rectangle, _ uint32) {
	w.rects = append(w.rects, bounds)
	w.fills = append(w.fills, bounds)
}

func (w *recordingWindow) StrokeRect(bounds image.Rectangle, _ uint32, _ float64) {
	w.rects = append(w.rects, bounds)
}

func (w *recordingWindow) FillRoundedRect(bounds image.Rectangle, _ float64, _ uint32) {
	w.rects = append(w.rects, bounds)
}

func (w *recordingWindow) StrokeRoundedRect(
	bounds image.Rectangle,
	_ float64,
	_ uint32,
	_ float64,
) {
	w.rects = append(w.rects, bounds)
}

func (w *recordingWindow) FillTriangle(_, _, _ image.Point, _ uint32) {}

func (w *recordingWindow) DrawTextCentered(
	text string,
	bounds image.Rectangle,
	fontFamily string,
	fontSize float64,
	color uint32,
	bold bool,
) {
	w.DrawTextClipped(text, bounds, image.Rectangle{}, fontFamily, fontSize, color, bold)
}

func (w *recordingWindow) DrawTextClipped(
	text string,
	_, clip image.Rectangle,
	_ string,
	fontSize float64,
	color uint32,
	bold bool,
) {
	w.texts = append(w.texts, text)
	w.bolds = append(w.bolds, bold)
	w.sizes = append(w.sizes, fontSize)
	w.colors = append(w.colors, color)
	w.clips = append(w.clips, clip)
}

func (w *recordingWindow) DrawPointerGlyph(
	_ image.Point,
	_ int,
	char string,
	_ string,
	color uint32,
) {
	w.texts = append(w.texts, char)
	w.bolds = append(w.bolds, false)
	w.colors = append(w.colors, color)
	w.clips = append(w.clips, image.Rectangle{})
}

func (w *recordingWindow) Flush() error { return nil }

// forget clears everything painted so far.
func (w *recordingWindow) forget() {
	w.texts = nil
	w.bolds = nil
	w.rects = nil
	w.fills = nil
}

// fixedTheme is a ThemeProvider that always reports one mode.
type fixedTheme bool

func (t fixedTheme) IsDarkMode() bool { return bool(t) }

// gridPointerAppearance is a look no default produces, so a draw that falls
// back is caught.
var gridPointerAppearance = manager.PointerAppearance{
	FillColor:  "#123456",
	FontFamily: "Test Sans",
	Char:       "✛",
	FontSize:   20,
}

// subgridTestKeys is a key per subgrid cell. The test sets it on the surface
// directly since this manager has no render components, and with none it
// keeps the last keys (syncSublayerKeysLocked). Drawn labels are upper-cased.
const subgridTestKeys = "abcdefghi"

// gridPointerAt is the pointer at point with the appearance above.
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

// testGrid is a grid the size of the recording window.
func testGrid() *domainGrid.Grid {
	return domainGrid.NewGrid("ab", image.Rect(0, 0, 800, 600), zap.NewNop())
}

// gridOnWindow builds a Manager over a recording window, draws a labeled grid
// and forgets it. Tests see only later paints.
func gridOnWindow(t *testing.T) (*Manager, *recordingWindow) {
	t.Helper()

	window := &recordingWindow{}
	overlayManager := &Manager{Base: manager.NewBase(zap.NewNop())}
	overlayManager.win = &winOverlay{window: window, renderMu: &overlayManager.renderMu}

	style := gridcomponent.BuildStyle(config.DefaultConfig().Grid, fixedTheme(false))

	err := overlayManager.DrawGrid(testGrid(), "", style)
	if err != nil {
		t.Fatalf("DrawGrid() error = %v", err)
	}

	window.forget()

	return overlayManager, window
}

// TestWindowsOverlayManager_SubgridRedraw is for
// #1610. The Linux version is for #1491.
func TestWindowsOverlayManager_SubgridRedraw(t *testing.T) {
	t.Parallel()

	// One label per subgridTestKeys character, then the pointer stand-in. Any
	// parent cell label ("AA" and siblings) here is the defect.
	wantSubgridOnly := []string{
		"A", "B", "C", "D", "E", "F", "G", "H", "I",
		gridPointerAppearance.Char,
	}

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
		{
			// The toggle paints nothing by itself. The next repaint reads it.
			name: "hide-unmatched toggled before a narrowing keystroke",
			repaint: func(overlayManager *Manager) {
				overlayManager.SetHideUnmatched(true)
				overlayManager.UpdateGridMatches("a")
			},
		},
	}

	for _, testCase := range repaints {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			overlayManager, window := gridOnWindow(t)
			overlayManager.win.sublayerKeys = subgridTestKeys

			overlayManager.ShowSubgrid(
				testGrid().AllCells()[0],
				gridcomponent.Style{},
				gridPointerAt(image.Pt(120, 240)),
			)

			opened := slices.Clone(window.texts)
			openedRects := slices.Clone(window.rects)

			if !slices.Equal(opened, wantSubgridOnly) {
				t.Fatalf("the open painted %v, want %v, the subgrid and nothing under it",
					opened, wantSubgridOnly)
			}

			window.forget()

			testCase.repaint(overlayManager)

			if !slices.Equal(window.texts, opened) {
				t.Errorf("the repaint painted %v, want the %v the open left",
					window.texts, opened)
			}

			if !slices.Equal(window.rects, openedRects) {
				t.Errorf("the repaint drew %d rectangles, want the %d the open left, unmoved",
					len(window.rects), len(openedRects))
			}
		})
	}
}

// TestWindowsOverlayManager_SubgridFill checks every sub-cell is filled with
// the grid background, as on Linux and macOS.
func TestWindowsOverlayManager_SubgridFill(t *testing.T) {
	t.Parallel()

	overlayManager, window := gridOnWindow(t)
	overlayManager.win.sublayerKeys = subgridTestKeys

	cell := testGrid().AllCells()[0]
	overlayManager.ShowSubgrid(cell, gridcomponent.Style{}, gridPointerAt(image.Pt(120, 240)))

	for _, subCell := range domainGrid.SubgridCells(cell.Bounds(), domain.SubgridDimensions()) {
		if !slices.Contains(window.fills, subCell) {
			t.Errorf("sub-cell %v was not filled, fills = %v", subCell, window.fills)
		}
	}
}
