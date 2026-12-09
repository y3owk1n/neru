//go:build windows

package windows

import (
	"context"
	"image"
	"strings"
	"sync"
	"unicode/utf8"
	"unsafe"

	"go.uber.org/zap"
	"golang.org/x/sys/windows"

	"github.com/y3owk1n/neru/internal/adapter/overlay/logonce"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
	gridcomponent "github.com/y3owk1n/neru/internal/adapter/overlay/render/grid"
	hintscomponent "github.com/y3owk1n/neru/internal/adapter/overlay/render/hints"
	recursivegridcomponent "github.com/y3owk1n/neru/internal/adapter/overlay/render/recursivegrid"
	winplatform "github.com/y3owk1n/neru/internal/adapter/platform/windows"
	"github.com/y3owk1n/neru/internal/domain"
	domainGrid "github.com/y3owk1n/neru/internal/domain/grid"
)

// The overlay window the manager draws on.
const (
	winSubgridFontScale = 0.7
)

// overlayWindow is the part of winplatform.OverlayWindow that winOverlay uses.
// Tests swap in a recording fake, since the real one needs a layered HWND on
// an interactive desktop.
type overlayWindow interface {
	HWND() windows.HWND
	Healthy() bool
	Visible() bool
	Bounds() image.Rectangle
	Backend() string
	DCompError() error
	Scale() float64
	Show()
	Hide()
	Clear()
	ResizeToActiveScreen() error
	Destroy()
	FillRect(bounds image.Rectangle, color uint32)
	StrokeRect(bounds image.Rectangle, color uint32, lineWidth float64)
	FillRoundedRect(bounds image.Rectangle, radius float64, color uint32)
	StrokeRoundedRect(bounds image.Rectangle, radius float64, color uint32, lineWidth float64)
	FillTriangle(vertexA, vertexB, vertexC image.Point, color uint32)
	DrawTextCentered(
		text string,
		bounds image.Rectangle,
		fontFamily string,
		fontSize float64,
		color uint32,
		bold bool,
	)
	DrawTextClipped(
		text string,
		bounds, clip image.Rectangle,
		fontFamily string,
		fontSize float64,
		color uint32,
		bold bool,
	)
	DrawPointerGlyph(center image.Point, size int, char string, fontFamily string, color uint32)
	Flush() error
}

type winOverlay struct {
	window overlayWindow
	logger *zap.Logger
	// recreateFailure and flushFailure warn once per run of failures.
	recreateFailure logonce.Latch
	flushFailure    logonce.Latch
	// renderMu is the manager's lock. Every draw runs under it, and the
	// transition goroutine takes it per frame.
	renderMu       *sync.Mutex
	currentPrefix  string
	hideUnmatched  bool
	currentSubgrid *domainGrid.Cell
	sublayerKeys   string
	cachedGrid     *domainGrid.Grid
	cachedStyle    gridcomponent.Style
	suppressDraw   bool
	// gridPointer is grid mode's virtual pointer, painted in the same pass as
	// the cells or subgrid, as on Linux (#1463).
	gridPointer recursivegridcomponent.VirtualPointerState

	lastHints     []*hintscomponent.Hint
	lastHintStyle hintscomponent.StyleMode
	// lastHintOffset is the placement of the last accepted hint draw. Redraws
	// replay it, since they have no way to report a refused placement.
	lastHintOffset badge.HintOffset

	// The recursive grid's last depth, which a depth change zooms from.
	// Cleared by forgetTransition.
	hasLast    bool
	lastDepth  int
	lastBounds image.Rectangle
	lastRects  []image.Rectangle
	// animRects are the cells of the last transition frame, so a depth change
	// mid zoom continues from the screen.
	animRects []image.Rectangle
	// animSettled is true once the transition that painted animRects ended.
	animSettled bool
	// animPointer is the pointer in the last transition frame, lastPointer in
	// the last settled frame. The next zoom starts from one of them.
	animPointer      image.Point
	lastPointer      recursivegridcomponent.VirtualPointerState
	transitionCancel context.CancelFunc
	transitionDone   chan struct{}
}

// createFailure warns once, since the manager retries the create on every
// draw.
var createFailure logonce.Latch

func newWinOverlay(logger *zap.Logger, renderMu *sync.Mutex) *winOverlay {
	window, err := winplatform.NewOverlayWindow()
	if err != nil {
		createFailure.Warn(logger, "", "Failed to create Windows overlay window", zap.Error(err))

		return nil
	}

	createFailure.Reset()

	if logger != nil {
		bounds := window.Bounds()
		logger.Info(
			"Windows overlay window ready",
			zap.String("backend", window.Backend()),
			zap.Int("x", bounds.Min.X),
			zap.Int("y", bounds.Min.Y),
			zap.Int("width", bounds.Dx()),
			zap.Int("height", bounds.Dy()),
		)

		reason := window.DCompError()
		if reason != nil {
			logger.Warn("Windows overlay fell back to GDI", zap.Error(reason))
		}

		// Per frame cost, logged on the UI thread after each present. A
		// backend change mid session means a lost device rebuilt on GDI.
		lastBackend := window.Backend()

		var presentFailure logonce.Latch

		window.SetFrameObserver(func(stats winplatform.FrameStats) {
			if stats.Err != nil {
				presentFailure.Warn(logger, "", "Overlay frame not presented", zap.Error(stats.Err))

				return
			}

			presentFailure.Reset()

			if stats.Backend != lastBackend {
				lastBackend = stats.Backend

				fallback := window.DCompError()
				if fallback != nil {
					logger.Warn("Windows overlay fell back to GDI", zap.Error(fallback))
				}
			}

			logger.Debug(
				"Overlay frame presented",
				zap.String("backend", stats.Backend),
				zap.Int("commands", stats.Commands),
				zap.Int("dirty_width", stats.Dirty.Dx()),
				zap.Int("dirty_height", stats.Dirty.Dy()),
				zap.Duration("raster", stats.Raster),
				zap.Duration("present", stats.Present),
			)
		})
	}

	return &winOverlay{window: window, logger: logger, renderMu: renderMu}
}

func (o *winOverlay) Healthy() bool {
	return o != nil && o.window != nil && o.window.Healthy()
}

// WindowPtr returns nil on Windows. An HWND isn't a memory pointer, and no
// caller reads this.
func (o *winOverlay) WindowPtr() unsafe.Pointer {
	return nil
}

func (o *winOverlay) Show() {
	if o == nil {
		return
	}

	o.ensureWindowForDraw()

	if o.window == nil {
		if o.logger != nil {
			o.logger.Debug("Show skipped, overlay window is nil")
		}

		return
	}

	o.suppressDraw = false

	if o.logger != nil {
		bounds := o.window.Bounds()
		o.logger.Debug("Showing overlay window",
			zap.Uintptr("hwnd", uintptr(o.window.HWND())),
			zap.Int("x", bounds.Min.X),
			zap.Int("y", bounds.Min.Y),
			zap.Int("width", bounds.Dx()),
			zap.Int("height", bounds.Dy()),
		)
	}

	// On reopen after Esc, redraw from cache once the HWND is about to be shown.
	if o.cachedGrid != nil {
		o.redrawGridWithoutFlush()
	}

	o.window.Show()
	o.flushOverlay("show")
}

func (o *winOverlay) Hide() {
	if o == nil {
		return
	}

	o.cancelTransition()
	o.suppressDraw = true
	o.currentSubgrid = nil
	o.gridPointer = recursivegridcomponent.VirtualPointerState{}

	if o.window != nil {
		o.window.Hide()
	}
}

func (o *winOverlay) Clear() {
	if o != nil && o.window != nil {
		o.window.Clear()
	}
}

// ClearCache drops cached grid and hint state so Show doesn't redraw a
// previous mode. Call it on mode exit.
func (o *winOverlay) ClearCache() {
	if o == nil {
		return
	}

	o.forgetTransition()
	o.cachedGrid = nil
	o.cachedStyle = gridcomponent.Style{}
	o.currentPrefix = ""
	o.currentSubgrid = nil
	o.gridPointer = recursivegridcomponent.VirtualPointerState{}
	o.lastHints = nil
	o.lastHintStyle = hintscomponent.StyleMode{}
	o.lastHintOffset = badge.HintOnTarget
}

func (o *winOverlay) Resize() {
	if o == nil || o.window == nil {
		return
	}

	before := o.window.Bounds()

	err := o.window.ResizeToActiveScreen()
	if err != nil && o.logger != nil {
		o.logger.Warn("Failed to resize Windows overlay", zap.Error(err))
	}

	// Every recursive grid draw resizes first, so only forget on a real move.
	if o.window.Bounds() != before {
		o.forgetTransition()
	}
}

func (o *winOverlay) Destroy() {
	o.cancelTransition()

	if o != nil && o.window != nil {
		o.window.Destroy()
		o.window = nil
	}
}

func (o *winOverlay) UpdateGridMatches(prefix string) {
	if o == nil || o.cachedGrid == nil || o.suppressDraw {
		return
	}

	if o.window != nil && !o.window.Visible() {
		o.currentPrefix = strings.ToUpper(prefix)

		return
	}

	o.currentPrefix = strings.ToUpper(prefix)
	o.redrawGrid()
}

// ShowSubgrid opens the subgrid inside cell and paints pointer in the same
// pass (#1492). A nil cell records nothing.
func (o *winOverlay) ShowSubgrid(
	cell *domainGrid.Cell,
	_ gridcomponent.Style,
	pointer recursivegridcomponent.VirtualPointerState,
) {
	if o == nil || o.window == nil || cell == nil {
		return
	}

	o.currentSubgrid = cell
	o.gridPointer = pointer
	o.redrawGrid()
}

// SetGridPointer records grid mode's virtual pointer and repaints. An
// unchanged state paints nothing, since grid mode sends it on every key. The
// record is kept while hidden, for the next Show.
func (o *winOverlay) SetGridPointer(pointer recursivegridcomponent.VirtualPointerState) {
	if o == nil || pointer == o.gridPointer {
		return
	}

	o.gridPointer = pointer

	if o.cachedGrid == nil || o.suppressDraw || o.window == nil || !o.window.Visible() {
		return
	}

	o.redrawGrid()
}

func (o *winOverlay) SetHideUnmatched(hide bool) {
	o.hideUnmatched = hide
}

func (o *winOverlay) DrawGrid(gridValue *domainGrid.Grid, input string, style gridcomponent.Style) {
	if o == nil {
		return
	}

	o.ensureWindowForDraw()

	if o.window == nil {
		if o.logger != nil {
			o.logger.Debug("Grid draw skipped, overlay window is nil")
		}

		return
	}

	if gridValue == nil {
		if o.logger != nil {
			o.logger.Error("Grid draw aborted, grid is nil")
		}

		return
	}

	o.forgetTransition()
	o.cachedGrid = gridValue
	o.cachedStyle = style
	o.currentPrefix = strings.ToUpper(input)
	o.currentSubgrid = nil
	// A new grid drops the selection. Keeping the old pointer would flash it
	// for one paint.
	o.gridPointer = recursivegridcomponent.VirtualPointerState{}
	o.suppressDraw = false
	o.redrawGrid()
}

func (o *winOverlay) recreateWindow() {
	if o == nil {
		return
	}

	if o.window != nil {
		o.window.Destroy()
		o.window = nil
	}

	window, err := winplatform.NewOverlayWindow()
	if err != nil {
		o.recreateFailure.Warn(o.logger, "", "Failed to recreate overlay window", zap.Error(err))

		return
	}

	o.recreateFailure.Reset()
	o.window = window

	if o.logger != nil {
		bounds := window.Bounds()
		o.logger.Debug(
			"Recreated overlay window",
			zap.Uintptr("hwnd", uintptr(window.HWND())),
			zap.Int("width", bounds.Dx()),
			zap.Int("height", bounds.Dy()),
		)
	}
}

func (o *winOverlay) ensureWindowForDraw() {
	if o == nil {
		return
	}

	// The HWND may be hidden between sessions. Recreate only when invalid.
	if o.window == nil || !o.window.Healthy() {
		o.recreateWindow()
	}
}

func (o *winOverlay) screenBounds() (image.Rectangle, bool) {
	if o == nil || o.window == nil {
		return image.Rectangle{}, false
	}

	bounds := o.window.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return image.Rectangle{}, false
	}

	return bounds, true
}

// backendName reports which surface the window presents through, for the
// capability detail.
func (o *winOverlay) backendName() string {
	if o == nil || o.window == nil {
		return ""
	}

	return o.window.Backend()
}

// dcompError is why the window is not on DirectComposition, or nil.
func (o *winOverlay) dcompError() error {
	if o == nil || o.window == nil {
		return nil
	}

	return o.window.DCompError()
}

// redrawGrid paints the grid surface, either the open subgrid or the cells,
// plus the virtual pointer. Every repaint goes through here. An open subgrid
// replaces the parent cells entirely, matching macOS and Linux (#1491, #1610).
func (o *winOverlay) redrawGrid() {
	o.redrawGridWithoutFlush()
	o.flushOverlay("grid")
}

func (o *winOverlay) redrawGridWithoutFlush() {
	if o == nil {
		return
	}

	if o.window == nil {
		if o.logger != nil {
			o.logger.Debug("Grid redraw skipped, overlay window is nil")
		}

		return
	}

	if o.cachedGrid == nil {
		if o.logger != nil {
			o.logger.Debug("Grid redraw skipped, no cached grid")
		}

		return
	}

	o.Clear()

	if o.currentSubgrid != nil {
		o.drawSubgrid(o.currentSubgrid.Bounds(), o.cachedStyle)
	} else {
		o.drawGridCells()
	}

	o.drawGridPointer(o.gridPointer)

	if o.logger != nil {
		o.logger.Debug(
			"Grid redraw complete",
			zap.Int("cells", len(o.cachedGrid.AllCells())),
			zap.Bool("subgrid", o.currentSubgrid != nil),
			zap.Bool("healthy", o.window.Healthy()),
		)
	}
}

// drawGridCells paints the cached grid's cells, marked against the typed
// prefix and filtered by hide unmatched.
func (o *winOverlay) drawGridCells() {
	style := o.cachedStyle
	prefix := o.currentPrefix
	scale := o.scale()

	// One size for the whole grid, fitted once per draw.
	labelSize := style.LabelFontSizeFor(scale, o.cachedGrid)

	for _, cell := range o.cachedGrid.AllCells() {
		label := strings.ToUpper(cell.Coordinate())

		matched := strings.HasPrefix(label, prefix)
		if o.hideUnmatched && prefix != "" && !matched {
			continue
		}

		fill := style.BackgroundColorARGB()
		border := style.LineColorARGB()
		matchedRunes := 0

		if matched && prefix != "" {
			fill = style.MatchedBackgroundColorARGB()
			border = style.MatchedBorderColorARGB()
			matchedRunes = utf8.RuneCountInString(prefix)
		}

		o.drawCellFill(cell.Bounds(), fill)
		o.drawCellBorder(cell.Bounds(), border, style.LineWidth()*scale)

		if style.ShowLabels() {
			o.drawMatchedText(
				label,
				matchedRunes,
				cell.Bounds(),
				style.FontFamily(),
				labelSize*scale,
				style.TextColorARGB(),
				style.MatchedTextColorARGB(),
				false,
			)
		}
	}
}

func (o *winOverlay) flushOverlay(context string) {
	if o == nil || o.window == nil {
		return
	}

	err := o.window.Flush()
	if err != nil {
		o.flushFailure.Warn(o.logger, "", "Overlay paint failed",
			zap.String("context", context),
			zap.Error(err),
		)

		return
	}

	o.flushFailure.Reset()
}

// drawSubgrid paints the subgrid inside one cell, with the keys the manager
// synced on its last draw.
func (o *winOverlay) drawSubgrid(bounds image.Rectangle, style gridcomponent.Style) {
	// Same keys the mode selects on (internal/domain/grid/subgrid_keys.go).
	keyRunes := domainGrid.SubgridKeys(o.sublayerKeys, domainGrid.MaxKeyIndex)

	// Same cells the mode moves into (internal/domain/grid/subgrid_cells.go).
	cells := domainGrid.SubgridCells(bounds, domain.SubgridDimensions())
	scale := o.scale()
	labelSize := style.SubgridLabelFontSizeIn(scale, winSubgridFontScale, cells)

	// One cell per key, capped at MaxKeyIndex. Fewer keys leave the last cells
	// unlabeled.
	for index, key := range keyRunes {
		cell := cells[index]

		o.drawCellBorder(cell, style.LineColorARGB(), style.LineWidth()*scale)
		o.drawTextCentered(
			string(key),
			cell,
			style.FontFamily(),
			labelSize*scale,
			style.TextColorARGB(),
			false,
		)
	}
}

// scale is the DPI factor of the monitor the window sits on (scale.go), or 1
// before there is a window.
func (o *winOverlay) scale() float64 {
	if o == nil || o.window == nil {
		return 1
	}

	return o.window.Scale()
}

func (o *winOverlay) drawCellFill(bounds image.Rectangle, fill uint32) {
	if o == nil || o.window == nil {
		return
	}

	o.window.FillRect(bounds, fill)
}

// drawCellBorder draws only the grid outline. Cell interiors stay transparent.
func (o *winOverlay) drawCellBorder(
	bounds image.Rectangle,
	border uint32,
	lineWidth float64,
) {
	if o == nil || o.window == nil || lineWidth <= 0 {
		return
	}

	o.window.StrokeRect(bounds, border, lineWidth)
}

// drawMatchedText draws label centered in bounds with its first matched runes
// in matchedColor. GDI and DirectWrite draw one color per call, so the label
// is drawn once per color, each clipped to its side of the prefix
// (badge.MatchedSplit). fontSize is scaled.
func (o *winOverlay) drawMatchedText(
	label string,
	matched int,
	bounds image.Rectangle,
	fontFamily string,
	fontSize float64,
	color, matchedColor uint32,
	bold bool,
) {
	if matched <= 0 {
		o.drawTextCentered(label, bounds, fontFamily, fontSize, color, bold)

		return
	}

	if matched >= utf8.RuneCountInString(label) {
		o.drawTextCentered(label, bounds, fontFamily, fontSize, matchedColor, bold)

		return
	}

	if o == nil || o.window == nil {
		return
	}

	split := badge.MatchedSplit(
		label, matched, bounds, badge.TextFont{Family: fontFamily, Size: fontSize, Bold: bold},
	)
	// Glyphs can ink past bounds, so the outer edges reach well beyond it.
	outer := bounds.Inset(-bounds.Dy())
	prefix := image.Rect(outer.Min.X, outer.Min.Y, split, outer.Max.Y)
	rest := image.Rect(split, outer.Min.Y, outer.Max.X, outer.Max.Y)

	o.window.DrawTextClipped(label, bounds, prefix, fontFamily, fontSize, matchedColor, bold)
	o.window.DrawTextClipped(label, bounds, rest, fontFamily, fontSize, color, bold)
}

// drawTextCentered draws text in fontFamily without resolving it. Families
// come from a Style the StyleResolver built, the one place ports.ResolveFont
// runs (#1305). The indicator badges resolve their own, since they read raw
// config.
func (o *winOverlay) drawTextCentered(
	text string,
	bounds image.Rectangle,
	fontFamily string,
	fontSize float64,
	color uint32,
	bold bool,
) {
	if o == nil || o.window == nil {
		return
	}

	o.window.DrawTextCentered(text, bounds, fontFamily, fontSize, color, bold)
}
