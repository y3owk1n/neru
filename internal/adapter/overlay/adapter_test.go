package overlay_test

import (
	"context"
	"errors"
	"image"
	"slices"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay"
	rendergrid "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	renderhints "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	renderrecursivegrid "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/domain/hint"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// testStyles is a StyleOwner for tests that don't check appearance. Every Style
// is the zero one and re-resolving does nothing.
type testStyles struct{}

func (testStyles) Style() overlay.Style   { return overlay.Style{} }
func (testStyles) Apply(_ *config.Config) {}
func (testStyles) Refresh()               {}

type supportedManager struct {
	headlessManager
}

type stubManager struct {
	headlessManager
}

func (m *supportedManager) OverlayCapabilities() ports.FeatureCapability {
	return ports.FeatureCapability{
		Status: ports.FeatureStatusSupported,
		Detail: "test overlay available",
	}
}

func (m *stubManager) OverlayCapabilities() ports.FeatureCapability {
	return ports.FeatureCapability{
		Status: ports.FeatureStatusStub,
		Detail: "test overlay unavailable",
	}
}

func TestAdapterHealth_BackendCapability(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name             string
		manager          overlay.ManagerInterface
		wantNotSupported bool
	}{
		{name: "headless", manager: &headlessManager{}},
		{name: "supported", manager: &supportedManager{}},
		{name: "stub", manager: &stubManager{}, wantNotSupported: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			err := overlay.NewAdapter(test.manager, testStyles{}, zap.NewNop()).
				Health(context.Background())

			if test.wantNotSupported {
				if !derrors.IsNotSupported(err) {
					t.Errorf(
						"Health() = %v (code %q), want CodeNotSupported",
						err,
						derrors.GetCode(err),
					)
				}

				return
			}

			if err != nil {
				t.Errorf("Health() = %v, want nil", err)
			}
		})
	}
}

// screenManager records what a user could see: whether the overlay is up, its
// mode, and what was last drawn. It doesn't record call order, which the Frame
// port may change.
type screenManager struct {
	headlessManager

	visible bool
	mode    overlay.Mode
	resizes int
	drawn   []*renderhints.Hint
	cleared int

	searchQuery   string
	searchResults int
	searchFrame   renderhints.SearchInputFrame
	searchDraws   int
	searchHides   int

	grid              *domainGrid.Grid
	gridInput         string
	gridDraws         int
	clearedBeforeGrid int
	matchPrefix       string
	hideUnmatched     bool
	subgridCell       *domainGrid.Cell
	subgridPointer    renderrecursivegrid.VirtualPointerState
	subgridOpens      int

	recursiveGrid      recursiveGridDraw
	recursiveGridDraws int

	pointer gridPointerDraw
}

// recursiveGridDraw is one recursive grid drawn on the overlay, kept as the
// values the caller passed.
type recursiveGridDraw struct {
	bounds   image.Rectangle
	depth    int
	keys     string
	dims     domain.GridDimensions
	nextKeys string
	nextDims domain.GridDimensions
	pointer  renderrecursivegrid.VirtualPointerState
}

// gridPointerDraw is the last virtual pointer drawn on a grid surface.
type gridPointerDraw struct {
	mode       overlay.Mode
	visible    bool
	point      image.Point
	appearance overlay.PointerAppearance
}

func newScreenManager() *screenManager {
	return &screenManager{mode: overlay.ModeIdle}
}

func (m *screenManager) Show() { m.visible = true }

func (m *screenManager) Hide() { m.visible = false }

func (m *screenManager) Clear() { m.cleared++ }

func (m *screenManager) ResizeToActiveScreen() { m.resizes++ }

func (m *screenManager) SwitchTo(next overlay.Mode) { m.mode = next }

func (m *screenManager) Mode() overlay.Mode { return m.mode }

func (m *screenManager) DrawHintsWithStyle(
	drawn []*renderhints.Hint,
	_ renderhints.StyleMode,
) error {
	m.drawn = drawn

	return nil
}

func (m *screenManager) DrawHintSearchInput(
	query string,
	resultCount int,
	frame renderhints.SearchInputFrame,
	_ renderhints.SearchInputStyle,
) error {
	m.searchQuery = query
	m.searchResults = resultCount
	m.searchFrame = frame
	m.searchDraws++

	return nil
}

func (m *screenManager) HideHintSearchInput() { m.searchHides++ }

func (m *screenManager) DrawGrid(
	drawn *domainGrid.Grid,
	input string,
	_ rendergrid.Style,
) error {
	m.grid = drawn
	m.gridInput = input
	m.gridDraws++
	m.clearedBeforeGrid = m.cleared

	return nil
}

func (m *screenManager) UpdateGridMatches(prefix string) {
	m.matchPrefix = prefix
}

func (m *screenManager) SetHideUnmatched(hide bool) { m.hideUnmatched = hide }

func (m *screenManager) ShowSubgrid(
	cell *domainGrid.Cell,
	_ rendergrid.Style,
	virtualPointer renderrecursivegrid.VirtualPointerState,
) {
	m.subgridCell = cell
	m.subgridPointer = virtualPointer
	m.subgridOpens++
}

func (m *screenManager) DrawRecursiveGrid(
	bounds image.Rectangle,
	depth int,
	keys string,
	dims domain.GridDimensions,
	nextKeys string,
	nextDims domain.GridDimensions,
	_ renderrecursivegrid.Style,
	virtualPointer renderrecursivegrid.VirtualPointerState,
) error {
	m.recursiveGrid = recursiveGridDraw{
		bounds:   bounds,
		depth:    depth,
		keys:     keys,
		dims:     dims,
		nextKeys: nextKeys,
		nextDims: nextDims,
		pointer:  virtualPointer,
	}
	m.recursiveGridDraws++

	return nil
}

// DrawBisect records the region like DrawRecursiveGrid, with bisect's 2x2
// shape.
func (m *screenManager) DrawBisect(
	bounds image.Rectangle,
	depth int,
	keys string,
	_ renderrecursivegrid.Style,
	virtualPointer renderrecursivegrid.VirtualPointerState,
) error {
	m.recursiveGrid = recursiveGridDraw{
		bounds:  bounds,
		depth:   depth,
		keys:    keys,
		dims:    domain.GridDimensions{Rows: 2, Cols: 2},
		pointer: virtualPointer,
	}
	m.recursiveGridDraws++

	return nil
}

func (m *screenManager) DrawGridPointer(
	mode overlay.Mode,
	point image.Point,
	appearance overlay.PointerAppearance,
) {
	m.pointer = gridPointerDraw{
		mode:       mode,
		visible:    true,
		point:      point,
		appearance: appearance,
	}
}

func (m *screenManager) HideGridPointer(mode overlay.Mode) {
	m.pointer = gridPointerDraw{mode: mode}
}

func (m *screenManager) drawnLabels() []string {
	labels := make([]string, len(m.drawn))
	for index, drawn := range m.drawn {
		labels[index] = drawn.Label()
	}

	return labels
}

// hintsFrame builds a one-label hints Frame on screen, with the label at point
// in global coordinates.
func hintsFrame(
	t *testing.T,
	screen image.Rectangle,
	label string,
	position image.Point,
) ports.HintsFrame {
	t.Helper()

	target, elementErr := element.NewElement(
		element.ID(label),
		image.Rectangle{Min: position, Max: position.Add(image.Pt(10, 10))},
		element.Role("button"),
	)
	if elementErr != nil {
		t.Fatalf("NewElement() error = %v", elementErr)
	}

	drawn, hintErr := hint.NewHint(label, target, position)
	if hintErr != nil {
		t.Fatalf("NewHint() error = %v", hintErr)
	}

	return ports.HintsFrame{Screen: screen, Hints: []*hint.Interface{drawn}}
}

func TestAdapterShowFrame_HintsMode(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, testStyles{}, zap.NewNop())

	frame := hintsFrame(t, image.Rect(0, 0, 1920, 1080), "ab", image.Pt(100, 200))

	err := adapter.ShowFrame(context.Background(), frame)
	if err != nil {
		t.Fatalf("ShowFrame() error = %v", err)
	}

	if !manager.visible {
		t.Error("the overlay is not on screen after a frame was shown")
	}

	if manager.mode != overlay.ModeHints {
		t.Errorf("overlay mode = %q, want %q", manager.mode, overlay.ModeHints)
	}

	if got := manager.drawnLabels(); !slices.Equal(got, []string{"ab"}) {
		t.Errorf("labels drawn = %v, want [ab]", got)
	}

	if !adapter.IsVisible() {
		t.Error("IsVisible() = false after a frame was shown")
	}
}

func TestAdapterShowFrame_HintsScreenLocal(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, testStyles{}, zap.NewNop())

	frame := hintsFrame(t, image.Rect(1920, 0, 3840, 1080), "cd", image.Pt(2020, 300))

	err := adapter.ShowFrame(context.Background(), frame)
	if err != nil {
		t.Fatalf("ShowFrame() error = %v", err)
	}

	if len(manager.drawn) != 1 {
		t.Fatalf("hints drawn = %d, want 1", len(manager.drawn))
	}

	want := image.Pt(100, 300)
	if got := manager.drawn[0].Position(); got != want {
		t.Errorf("hint drawn at %v, want %v: the screen origin was not subtracted", got, want)
	}
}

// Keeps grid and hint narrowing fast (ADR 0003).
func TestAdapterRedrawFrame_NoWindowSequence(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, testStyles{}, zap.NewNop())

	screen := image.Rect(0, 0, 1920, 1080)

	showErr := adapter.ShowFrame(
		context.Background(),
		hintsFrame(t, screen, "ab", image.Pt(10, 10)),
	)
	if showErr != nil {
		t.Fatalf("ShowFrame() error = %v", showErr)
	}

	resizesAfterShow := manager.resizes

	redrawErr := adapter.RedrawFrame(
		context.Background(),
		hintsFrame(t, screen, "ad", image.Pt(10, 10)),
	)
	if redrawErr != nil {
		t.Fatalf("RedrawFrame() error = %v", redrawErr)
	}

	if manager.resizes != resizesAfterShow {
		t.Errorf(
			"resizes after a redraw = %d, want %d: a redraw is paying for the window sequence",
			manager.resizes,
			resizesAfterShow,
		)
	}

	if got := manager.drawnLabels(); !slices.Equal(got, []string{"ad"}) {
		t.Errorf("labels drawn = %v, want [ad]: the redraw did not reach the screen", got)
	}
}

// gridFrame builds a grid Frame over a small labeled grid.
func gridFrame(t *testing.T, input string) ports.GridFrame {
	t.Helper()

	drawn := domainGrid.NewGridWithLabels(
		"abcd",
		"",
		"",
		image.Rect(0, 0, 400, 300),
		zap.NewNop(),
	)
	if drawn == nil {
		t.Fatal("NewGridWithLabels() returned nil")
	}

	return ports.GridFrame{Grid: drawn, Input: input}
}

func TestAdapterShowFrame_GridMode(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, testStyles{}, zap.NewNop())

	frame := gridFrame(t, "a")

	err := adapter.ShowFrame(context.Background(), frame)
	if err != nil {
		t.Fatalf("ShowFrame() error = %v", err)
	}

	if !manager.visible {
		t.Error("the overlay is not on screen after a grid frame was shown")
	}

	if manager.mode != overlay.ModeGrid {
		t.Errorf("overlay mode = %q, want %q", manager.mode, overlay.ModeGrid)
	}

	if manager.grid != frame.Grid {
		t.Error("the grid the frame carried never reached the screen")
	}

	if manager.gridInput != "a" {
		t.Errorf("grid drawn narrowed to %q, want %q", manager.gridInput, "a")
	}
}

func TestAdapterShowFrame_GridCleanSurface(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, testStyles{}, zap.NewNop())

	err := adapter.ShowFrame(context.Background(), gridFrame(t, ""))
	if err != nil {
		t.Fatalf("ShowFrame() error = %v", err)
	}

	if manager.gridDraws != 1 {
		t.Fatalf("grid draws = %d, want 1", manager.gridDraws)
	}

	if manager.clearedBeforeGrid == 0 {
		t.Error("the grid was drawn onto a surface that was never cleared")
	}
}

func TestAdapterRedrawFrame_GridNoClear(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, testStyles{}, zap.NewNop())

	err := adapter.RedrawFrame(context.Background(), gridFrame(t, "a"))
	if err != nil {
		t.Fatalf("RedrawFrame() error = %v", err)
	}

	if manager.gridDraws != 1 {
		t.Fatalf("grid draws = %d, want 1", manager.gridDraws)
	}

	if manager.cleared != 0 {
		t.Errorf("clears during a grid redraw = %d, want 0", manager.cleared)
	}
}

func TestAdapterRedrawFrame_ErasesSubgrid(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, testStyles{}, zap.NewNop())

	cells := gridFrame(t, "").Grid.Cells()
	if len(cells) == 0 {
		t.Fatal("fixture grid has no cells")
	}

	adapter.ShowGridSubgrid(cells[0], ports.GridPointer{})

	err := adapter.RedrawFrame(context.Background(), gridFrame(t, ""))
	if err != nil {
		t.Fatalf("RedrawFrame() error = %v", err)
	}

	if manager.clearedBeforeGrid == 0 {
		t.Error("the subgrid was left on the surface the grid was redrawn onto")
	}

	// Only once. The subgrid is gone, so the next redraw is plain again.
	clearedAfterRestore := manager.cleared

	redrawErr := adapter.RedrawFrame(context.Background(), gridFrame(t, "a"))
	if redrawErr != nil {
		t.Fatalf("RedrawFrame() error = %v", redrawErr)
	}

	if manager.cleared != clearedAfterRestore {
		t.Errorf("clears = %d after the second redraw, want %d: the subgrid was erased twice",
			manager.cleared, clearedAfterRestore)
	}
}

func TestAdapterShowFrame_RecursiveGrid(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, testStyles{}, zap.NewNop())

	// Non-square layouts, each the transpose of the other. Swapped rows and
	// columns give the same cell count, so only an asymmetric shape shows a swap.
	frame := ports.RecursiveGridFrame{
		Bounds: image.Rect(10, 20, 210, 220),
		Depth:  2,
		Layout: ports.RecursiveGridLayout{
			Keys:       "qwerty",
			Dimensions: domain.GridDimensions{Rows: 2, Cols: 3},
		},
		NextLayout: ports.RecursiveGridLayout{
			Keys:       "asdfgh",
			Dimensions: domain.GridDimensions{Rows: 3, Cols: 2},
		},
		Pointer: ports.GridPointer{Visible: true, Position: image.Pt(30, 40)},
	}

	err := adapter.ShowFrame(context.Background(), frame)
	if err != nil {
		t.Fatalf("ShowFrame() error = %v", err)
	}

	if manager.mode != overlay.ModeRecursiveGrid {
		t.Errorf("overlay mode = %q, want %q", manager.mode, overlay.ModeRecursiveGrid)
	}

	drawn := manager.recursiveGrid
	if drawn.bounds != frame.Bounds || drawn.depth != frame.Depth ||
		drawn.keys != frame.Layout.Keys {
		t.Errorf("recursive grid drawn as %+v, want the frame's bounds, depth and keys", drawn)
	}

	if drawn.dims != frame.Layout.Dimensions {
		t.Errorf("recursive grid drawn as %+v, want %+v",
			drawn.dims, frame.Layout.Dimensions)
	}

	if drawn.nextKeys != frame.NextLayout.Keys || drawn.nextDims != frame.NextLayout.Dimensions {
		t.Error("the next depth's preview never reached the screen")
	}

	if !drawn.pointer.Visible || drawn.pointer.Position != frame.Pointer.Position {
		t.Errorf("pointer drawn as %+v, want visible at %v",
			drawn.pointer, frame.Pointer.Position)
	}
}

func TestAdapterRedrawFrame_RecursiveNoClear(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, testStyles{}, zap.NewNop())

	frame := ports.RecursiveGridFrame{
		Bounds: image.Rect(0, 0, 100, 100),
		Layout: ports.RecursiveGridLayout{
			Keys:       "qwer",
			Dimensions: domain.GridDimensions{Rows: 2, Cols: 2},
		},
	}

	showErr := adapter.ShowFrame(context.Background(), frame)
	if showErr != nil {
		t.Fatalf("ShowFrame() error = %v", showErr)
	}

	clearedAfterShow := manager.cleared

	redrawErr := adapter.RedrawFrame(context.Background(), frame)
	if redrawErr != nil {
		t.Fatalf("RedrawFrame() error = %v", redrawErr)
	}

	if manager.cleared != clearedAfterShow {
		t.Errorf("clears after a recursive-grid redraw = %d, want %d",
			manager.cleared, clearedAfterShow)
	}

	if manager.recursiveGridDraws != 2 {
		t.Errorf("recursive grid draws = %d, want 2", manager.recursiveGridDraws)
	}
}

func TestAdapterGridUpdates_NoFrame(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, testStyles{}, zap.NewNop())

	adapter.SetGridHideUnmatched(true)
	adapter.UpdateGridMatches("ab")

	if !manager.hideUnmatched {
		t.Error("unmatched cells were not asked to hide")
	}

	if manager.matchPrefix != "ab" {
		t.Errorf("grid narrowed to %q, want %q", manager.matchPrefix, "ab")
	}

	if manager.gridDraws != 0 || manager.resizes != 0 || manager.visible {
		t.Error("a grid update paid for a draw or the window sequence")
	}
}

// #1492 (one repaint per key).
func TestAdapterShowGridSubgrid_WithPointer(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, pointerStyles{}, zap.NewNop())

	cells := gridFrame(t, "").Grid.Cells()
	if len(cells) == 0 {
		t.Fatal("fixture grid has no cells")
	}

	adapter.ShowGridSubgrid(cells[0], ports.GridPointer{
		Visible:  true,
		Position: image.Pt(120, 240),
	})

	if manager.subgridOpens != 1 {
		t.Fatalf("subgrid opened %d times, want 1", manager.subgridOpens)
	}

	want := renderrecursivegrid.VirtualPointerState{
		Visible:   true,
		Position:  image.Pt(120, 240),
		Size:      pointerSize,
		FillColor: pointerFill,
		Char:      pointerChar,
		FontName:  pointerFontFamily,
	}
	if manager.subgridPointer != want {
		t.Errorf("subgrid opened with pointer %+v, want %+v", manager.subgridPointer, want)
	}

	if manager.pointer.mode != "" {
		t.Errorf("the open also made a pointer call of its own (%+v); one call paints both",
			manager.pointer)
	}
}

func TestAdapterUpdateGridPointer(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, pointerStyles{}, zap.NewNop())

	adapter.UpdateGridPointer(
		domain.ModeGrid,
		ports.GridPointer{Visible: true, Position: image.Pt(12, 34)},
	)

	if manager.pointer.mode != overlay.ModeGrid || !manager.pointer.visible {
		t.Errorf("pointer drawn as %+v, want visible on the grid surface", manager.pointer)
	}

	if manager.pointer.point != image.Pt(12, 34) {
		t.Errorf("pointer drawn at %v, want (12,34)", manager.pointer.point)
	}

	want := overlay.PointerAppearance{
		FillColor:  pointerFill,
		FontFamily: pointerFontFamily,
		Char:       pointerChar,
		FontSize:   pointerSize,
	}
	if manager.pointer.appearance != want {
		t.Errorf("pointer appearance = %+v, want the resolved style %+v",
			manager.pointer.appearance, want)
	}

	adapter.UpdateGridPointer(domain.ModeRecursiveGrid, ports.GridPointer{})

	if manager.pointer.mode != overlay.ModeRecursiveGrid || manager.pointer.visible {
		t.Errorf("pointer left as %+v, want hidden on the recursive-grid surface", manager.pointer)
	}
}

// pointerSize and pointerFill are the virtual pointer style pointerStyles
// resolves.
const (
	pointerSize       = 24
	pointerFill       = "#abcdef"
	pointerChar       = "✛"
	pointerFontFamily = "Test Sans"
)

// pointerStyles resolves only the virtual pointer's appearance.
type pointerStyles struct{}

func (pointerStyles) Apply(_ *config.Config) {}
func (pointerStyles) Refresh()               {}

func (pointerStyles) Style() overlay.Style {
	return overlay.Style{
		VirtualPointer: overlay.VirtualPointerStyle{
			FontSize:   pointerSize,
			FillColor:  pointerFill,
			Char:       pointerChar,
			FontFamily: pointerFontFamily,
		},
	}
}

func TestAdapterClearFrame_OffScreen(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, testStyles{}, zap.NewNop())

	screen := image.Rect(0, 0, 1920, 1080)

	showErr := adapter.ShowFrame(
		context.Background(),
		hintsFrame(t, screen, "ab", image.Pt(10, 10)),
	)
	if showErr != nil {
		t.Fatalf("ShowFrame() error = %v", showErr)
	}

	clearErr := adapter.ClearFrame(context.Background())
	if clearErr != nil {
		t.Fatalf("ClearFrame() error = %v", clearErr)
	}

	if manager.visible {
		t.Error("the overlay is still on screen after the frame was cleared")
	}

	if manager.mode != overlay.ModeIdle {
		t.Errorf("overlay mode = %q, want %q", manager.mode, overlay.ModeIdle)
	}

	if manager.cleared == 0 {
		t.Error("the frame's content was never cleared")
	}

	if adapter.IsVisible() {
		t.Error("IsVisible() = true after the frame was cleared")
	}
}

// #1492. Otherwise the hide unmatched flag returns next session.
func TestAdapterClearFrame_GridUpdates(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, pointerStyles{}, zap.NewNop())

	adapter.SetGridHideUnmatched(true)
	adapter.UpdateGridPointer(
		domain.ModeGrid,
		ports.GridPointer{Visible: true, Position: image.Pt(12, 34)},
	)

	clearErr := adapter.ClearFrame(context.Background())
	if clearErr != nil {
		t.Fatalf("ClearFrame() error = %v", clearErr)
	}

	if manager.hideUnmatched {
		t.Error("unmatched cells are still asked to hide after the frame was cleared")
	}

	if manager.pointer.mode != overlay.ModeGrid || manager.pointer.visible {
		t.Errorf("grid pointer left as %+v, want it taken off the grid surface",
			manager.pointer)
	}

	// The clear comes first, so neither reset had a surface to paint on.
	if manager.cleared == 0 {
		t.Error("the surface was never cleared, so the resets ran against a live one")
	}
}

func TestAdapterFrame_CanceledContext(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, testStyles{}, zap.NewNop())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	frame := hintsFrame(t, image.Rect(0, 0, 1920, 1080), "ab", image.Pt(10, 10))

	showErr := adapter.ShowFrame(ctx, frame)
	if !errors.Is(showErr, context.Canceled) {
		t.Errorf("ShowFrame() error = %v, want %v", showErr, context.Canceled)
	}

	redrawErr := adapter.RedrawFrame(ctx, frame)
	if !errors.Is(redrawErr, context.Canceled) {
		t.Errorf("RedrawFrame() error = %v, want %v", redrawErr, context.Canceled)
	}

	clearErr := adapter.ClearFrame(ctx)
	if !errors.Is(clearErr, context.Canceled) {
		t.Errorf("ClearFrame() error = %v, want %v", clearErr, context.Canceled)
	}

	if manager.visible {
		t.Error("a canceled context still put the overlay on screen")
	}
}

// searchStyles is a StyleSource that resolves only the search input's geometry,
// the part placement depends on.
type searchStyles struct {
	layout overlay.SearchInputLayout
}

func (searchStyles) Apply(_ *config.Config) {}
func (searchStyles) Refresh()               {}

func (s searchStyles) Style() overlay.Style {
	return overlay.Style{HintSearchLayout: s.layout}
}

// wantSearchInputBounds maps each accepted anchor to where a 200x40 input with
// a 10/20 inset goes on a 1000x800 screen. A new position needs an entry here
// and a branch in the overlay.
func wantSearchInputBounds() map[string]image.Rectangle {
	return map[string]image.Rectangle{
		config.SearchInputPositionTopLeft:      image.Rect(10, 20, 210, 60),
		config.SearchInputPositionTopCenter:    image.Rect(410, 20, 610, 60),
		config.SearchInputPositionTopRight:     image.Rect(790, 20, 990, 60),
		config.SearchInputPositionCenter:       image.Rect(410, 400, 610, 440),
		config.SearchInputPositionBottomLeft:   image.Rect(10, 740, 210, 780),
		config.SearchInputPositionBottomCenter: image.Rect(410, 740, 610, 780),
		config.SearchInputPositionBottomRight:  image.Rect(790, 740, 990, 780),
	}
}

// drawnSearchBounds is the rectangle the last search input draw covered.
func drawnSearchBounds(manager *screenManager, height int) image.Rectangle {
	position := manager.searchFrame.Position()

	return image.Rectangle{
		Min: position,
		Max: position.Add(image.Pt(manager.searchFrame.Width(), height)),
	}
}

// #1210.
func TestAdapterDrawHintSearch_AllPositions(t *testing.T) {
	t.Parallel()

	screen := image.Rect(0, 0, 1000, 800)

	layout := overlay.SearchInputLayout{
		Width:   200,
		Height:  40,
		XOffset: 10,
		YOffset: 20,
	}

	positions := config.SearchInputPositions()
	if len(positions) == 0 {
		t.Fatal("config.SearchInputPositions() is empty; there is no vocabulary to place")
	}

	wanted := wantSearchInputBounds()
	if len(wanted) != len(positions) {
		t.Errorf("%d placements expected for %d accepted positions",
			len(wanted), len(positions))
	}

	for _, position := range positions {
		t.Run(position, func(t *testing.T) {
			t.Parallel()

			want, expected := wanted[position]
			if !expected {
				t.Fatalf("%q is accepted but no placement is expected for it", position)
			}

			styles := searchStyles{layout: layout}
			styles.layout.Position = position

			manager := newScreenManager()
			adapter := overlay.NewAdapter(manager, styles, zap.NewNop())

			err := adapter.DrawHintSearch(ports.HintSearch{Screen: screen})
			if err != nil {
				t.Fatalf("DrawHintSearch() error = %v", err)
			}

			if got := drawnSearchBounds(manager, layout.Height); got != want {
				t.Errorf("search input drawn over %v, want %v", got, want)
			}
		})
	}
}

// A search box off screen couldn't be canceled.
func TestAdapterDrawHintSearch_OnScreen(t *testing.T) {
	t.Parallel()

	styles := searchStyles{layout: overlay.SearchInputLayout{
		Position: config.SearchInputPositionTopLeft,
		Width:    200,
		Height:   40,
		XOffset:  5000,
		YOffset:  5000,
	}}

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, styles, zap.NewNop())

	err := adapter.DrawHintSearch(
		ports.HintSearch{Screen: image.Rect(0, 0, 1000, 800)},
	)
	if err != nil {
		t.Fatalf("DrawHintSearch() error = %v", err)
	}

	got := drawnSearchBounds(manager, styles.layout.Height)
	if want := image.Rect(800, 760, 1000, 800); got != want {
		t.Errorf("search input drawn over %v, want %v", got, want)
	}
}

func TestAdapterDrawHintSearch_QueryAndCount(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	styles := searchStyles{layout: overlay.SearchInputLayout{
		Position: config.SearchInputPositionTopLeft,
		Width:    200,
		Height:   40,
		XOffset:  10,
		YOffset:  20,
	}}

	adapter := overlay.NewAdapter(manager, styles, zap.NewNop())

	err := adapter.DrawHintSearch(ports.HintSearch{
		Screen:      image.Rect(0, 0, 1000, 800),
		Query:       "sett",
		ResultCount: 3,
	})
	if err != nil {
		t.Fatalf("DrawHintSearch() error = %v", err)
	}

	if manager.searchQuery != "sett" {
		t.Errorf("query drawn = %q, want %q", manager.searchQuery, "sett")
	}

	if manager.searchResults != 3 {
		t.Errorf("result count drawn = %d, want 3", manager.searchResults)
	}

	adapter.HideHintSearch()

	if manager.searchHides != 1 {
		t.Errorf("search input hidden %d times, want 1", manager.searchHides)
	}
}

// unknownSearchAnchor is a `hints.search_input_ui.position` value the
// vocabulary doesn't declare, shaped like a new anchor added to config without
// the overlay.
const unknownSearchAnchor = "floating"

// anchoredSearchStyles is a resolved search input geometry that varies only by
// anchor.
func anchoredSearchStyles(position string) searchStyles {
	return searchStyles{layout: overlay.SearchInputLayout{
		Position: position,
		Width:    200,
		Height:   40,
	}}
}

func TestAdapterDrawHintSearch_UnknownAnchor(t *testing.T) {
	t.Parallel()

	screen := image.Rect(0, 0, 1000, 800)

	for _, anchor := range []string{unknownSearchAnchor, ""} {
		manager := newScreenManager()
		adapter := overlay.NewAdapter(manager, anchoredSearchStyles(anchor), zap.NewNop())

		err := adapter.DrawHintSearch(ports.HintSearch{
			Screen:      screen,
			Query:       "abc",
			ResultCount: 3,
		})
		if !derrors.IsNotSupported(err) {
			t.Errorf(
				"DrawHintSearch() with anchor %q = %v (code %q), want CodeNotSupported",
				anchor, err, derrors.GetCode(err),
			)
		}

		if manager.searchDraws != 0 {
			t.Errorf(
				"search input drawn %d times for anchor %q, want 0: "+
					"it would have been drawn in the top-left corner",
				manager.searchDraws, anchor,
			)
		}
	}

	// Declared anchors still draw.
	for _, position := range config.SearchInputPositions() {
		drawn := newScreenManager()

		drawErr := overlay.NewAdapter(drawn, anchoredSearchStyles(position), zap.NewNop()).
			DrawHintSearch(ports.HintSearch{Screen: screen})
		if drawErr != nil {
			t.Errorf("DrawHintSearch() with %q = %v, want nil", position, drawErr)
		}

		if drawn.searchDraws != 1 {
			t.Errorf("search input drawn %d times for %q, want 1", drawn.searchDraws, position)
		}
	}
}

// monitorSelectManager is a backend with the optional monitor select
// capability, like the darwin and Linux ones.
type monitorSelectManager struct {
	*screenManager

	panels []overlay.MonitorSelectTarget
	style  overlay.MonitorSelectStyle
	draws  int
	hides  int
}

func newMonitorSelectManager() *monitorSelectManager {
	return &monitorSelectManager{screenManager: newScreenManager()}
}

func (m *monitorSelectManager) DrawMonitorSelect(
	targets []overlay.MonitorSelectTarget,
	style overlay.MonitorSelectStyle,
) error {
	m.panels = targets
	m.style = style
	m.draws++

	return nil
}

func (m *monitorSelectManager) HideMonitorSelect() { m.hides++ }

// monitorSelectStyles resolves a monitor select Style, so a test can tell the
// panels got the overlay's own appearance.
type monitorSelectStyles struct{}

func (monitorSelectStyles) Apply(_ *config.Config) {}
func (monitorSelectStyles) Refresh()               {}

func (monitorSelectStyles) Style() overlay.Style {
	return overlay.Style{
		MonitorSelect: overlay.MonitorSelectStyle{FontSize: 42, TextColor: "#abcdef"},
	}
}

func TestAdapterShowFrame_MonitorPicker(t *testing.T) {
	t.Parallel()

	manager := newMonitorSelectManager()
	adapter := overlay.NewAdapter(manager, monitorSelectStyles{}, zap.NewNop())

	second := image.Rect(1920, 0, 3840, 1080)

	showErr := adapter.ShowFrame(context.Background(), ports.MonitorSelectFrame{
		Targets: []ports.MonitorSelectTarget{
			{
				Bounds:           second,
				Label:            "b",
				Name:             "SecondDisplay",
				Selected:         true,
				MatchedPrefixLen: 1,
			},
		},
	})
	if showErr != nil {
		t.Fatalf("ShowFrame() error = %v", showErr)
	}

	if manager.mode != overlay.ModeMonitorSelect {
		t.Errorf("overlay mode = %q, want %q", manager.mode, overlay.ModeMonitorSelect)
	}

	if len(manager.panels) != 1 {
		t.Fatalf("panels drawn = %d, want 1", len(manager.panels))
	}

	panel := manager.panels[0]
	if panel.Bounds != second || panel.Label != "b" || panel.Subtitle != "SecondDisplay" {
		t.Errorf("panel drawn = %+v, want the display the frame named", panel)
	}

	if !panel.Selected || panel.MatchedPrefixLen != 1 {
		t.Errorf("panel drawn = %+v, want the selection and match the frame carried", panel)
	}

	if manager.style.FontSize != 42 {
		t.Errorf("panel style = %+v, want the Style the overlay resolved", manager.style)
	}

	// The picker uses separate panels, so the shared overlay window stays down.
	if manager.visible {
		t.Error("the shared overlay window was shown for a surface that does not draw on it")
	}
}

func TestAdapterShowFrame_PickerUnsupported(t *testing.T) {
	t.Parallel()

	adapter := overlay.NewAdapter(newScreenManager(), testStyles{}, zap.NewNop())

	showErr := adapter.ShowFrame(context.Background(), ports.MonitorSelectFrame{
		Targets: []ports.MonitorSelectTarget{{Bounds: image.Rect(0, 0, 10, 10), Label: "a"}},
	})
	if !derrors.IsNotSupported(showErr) {
		t.Fatalf("ShowFrame() error = %v, want CodeNotSupported", showErr)
	}
}

func TestAdapterShowFrame_VimUnsupported(t *testing.T) {
	t.Parallel()

	adapter := overlay.NewAdapter(newScreenManager(), testStyles{}, zap.NewNop())

	showErr := adapter.ShowFrame(context.Background(), ports.VimFrame{
		Screen: image.Rect(0, 0, 100, 100),
		Region: image.Rect(0, 0, 100, 100),
		Cursor: image.Rect(10, 10, 20, 20),
	})
	if !derrors.IsNotSupported(showErr) {
		t.Fatalf("ShowFrame() error = %v, want CodeNotSupported", showErr)
	}
}

func TestAdapterClearFrame_MonitorPanels(t *testing.T) {
	t.Parallel()

	manager := newMonitorSelectManager()
	adapter := overlay.NewAdapter(manager, monitorSelectStyles{}, zap.NewNop())

	clearErr := adapter.ClearFrame(context.Background())
	if clearErr != nil {
		t.Fatalf("ClearFrame() error = %v", clearErr)
	}

	if manager.hides != 0 {
		t.Errorf("panels hidden %d times before any were drawn, want 0", manager.hides)
	}

	showErr := adapter.ShowFrame(context.Background(), ports.MonitorSelectFrame{
		Targets: []ports.MonitorSelectTarget{{Bounds: image.Rect(0, 0, 10, 10), Label: "a"}},
	})
	if showErr != nil {
		t.Fatalf("ShowFrame() error = %v", showErr)
	}

	clearErr = adapter.ClearFrame(context.Background())
	if clearErr != nil {
		t.Fatalf("ClearFrame() error = %v", clearErr)
	}

	if manager.hides != 1 {
		t.Errorf("panels hidden %d times after being drawn, want 1", manager.hides)
	}
}

// The window still comes up because Linux paints the mode indicators on it.
func TestAdapterShowFrame_ScrollNoDraw(t *testing.T) {
	t.Parallel()

	manager := newScreenManager()
	adapter := overlay.NewAdapter(manager, testStyles{}, zap.NewNop())

	showErr := adapter.ShowFrame(context.Background(), ports.ScrollFrame{})
	if showErr != nil {
		t.Fatalf("ShowFrame() error = %v", showErr)
	}

	if manager.mode != overlay.ModeScroll {
		t.Errorf("overlay mode = %q, want %q", manager.mode, overlay.ModeScroll)
	}

	if manager.cleared != 1 {
		t.Errorf("surface cleared %d times, want 1", manager.cleared)
	}

	if !manager.visible {
		t.Error("the overlay the mode indicator is painted on was left hidden")
	}

	if manager.gridDraws != 0 || len(manager.drawn) != 0 {
		t.Error("scroll drew content of its own on the shared surface")
	}
}

// scaledVimManager draws the vim surface's fonts scaled by a DPI factor, as
// the Windows backend does.
type scaledVimManager struct {
	headlessManager

	scale float64
}

func (m *scaledVimManager) VimScale(image.Rectangle) float64 { return m.scale }

// vimFontStyles resolves a vim status bar font of 13 points.
type vimFontStyles struct{ testStyles }

func (vimFontStyles) Style() overlay.Style {
	return overlay.Style{Vim: overlay.VimStyle{FontSize: 13}}
}

// Unscaled, the strip at 200% was shorter than the bar and vim moved over
// hidden text.
func TestAdapter_VimStatusBarFontScale(t *testing.T) {
	t.Parallel()

	region := image.Rect(0, 0, 1000, 800)

	plain := overlay.NewAdapter(&headlessManager{}, vimFontStyles{}, zap.NewNop()).
		VimStatusBar(region)
	doubled := overlay.NewAdapter(&scaledVimManager{scale: 2}, vimFontStyles{}, zap.NewNop()).
		VimStatusBar(region)

	if doubled.Dy() <= plain.Dy() || doubled.Max != region.Max {
		t.Fatalf(
			"status bar at 2x = %v, at 1x = %v, want a taller strip at the bottom",
			doubled,
			plain,
		)
	}
}
