//go:build darwin

package grid

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#include "../../../platform/darwin/overlay.h"
#include <stdlib.h>

// Callback function that Go can reference.
extern void gridResizeCompletionCallback(void* context);
*/
import "C"

import (
	"image"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/overlay/render/overlayutil"
	// The overlay.h included above only declares its symbols. Importing the
	// bridge is what links the Objective-C that defines them (ADR 0009).
	_ "github.com/y3owk1n/neru/internal/adapter/platform/darwin"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/domain"
	domainGrid "github.com/y3owk1n/neru/internal/domain/grid"
)

const (
	// DefaultGridLinesCount is the default number of grid lines.
	DefaultGridLinesCount = 4

	// NSWindowSharingNone hides the window from screen sharing.
	NSWindowSharingNone = 0
	// NSWindowSharingReadOnly shows the window in screen sharing.
	NSWindowSharingReadOnly = 1
)

//export gridResizeCompletionCallback
func gridResizeCompletionCallback(context unsafe.Pointer) {
	ctx := *(*overlayutil.CallbackContext)(context)

	// Copied, so free the C heap context.
	overlayutil.FreeCallbackContext(context)

	overlayutil.CompleteGlobalCallback(ctx.CallbackID, ctx.Generation)
}

var (
	gridCellSlicePool     sync.Pool
	gridLabelSlicePool    sync.Pool
	subgridCellSlicePool  sync.Pool
	subgridLabelSlicePool sync.Pool
	gridPoolOnce          sync.Once
)

// Overlay manages the rendering of grid overlays using native platform APIs.
type Overlay struct {
	window C.OverlayWindow
	config config.GridConfig
	logger *zap.Logger

	// configMu protects config from concurrent read/write.
	configMu sync.RWMutex

	callbackManager *overlayutil.CallbackManager

	// Cached C strings for style properties.
	styleCache *overlayutil.StyleCache
	labels     overlayutil.LabelCache

	// drawMu serializes draw operations against cache invalidation.
	// Draw paths hold RLock, and freeAllCaches holds Lock.
	drawMu sync.RWMutex

	// virtualPointerCfg is the config for drawing the virtual pointer.
	virtualPointerCfg   config.VirtualPointerUI
	virtualPointerColor string

	// Highlight lines, always 4.
	gridLineBuffer [DefaultGridLinesCount]C.CGRect

	// Last draw, for incremental updates.
	gridStateMu   sync.RWMutex
	previousGrid  *domainGrid.Grid
	previousInput string
	previousStyle Style

	// Viewport for lazy rendering.
	viewportMu sync.RWMutex
	viewport   image.Rectangle // Current visible area
	maxCells   int             // Maximum cells to render (0 = no limit)
}

// initGridPools initializes the grid object pools once.
func initGridPools() {
	gridPoolOnce.Do(func() {
		gridCellSlicePool = sync.Pool{New: func() any {
			s := make([]C.GridCell, 0)

			return &s
		}}
		gridLabelSlicePool = sync.Pool{New: func() any {
			s := make([]*C.char, 0)

			return &s
		}}
		subgridCellSlicePool = sync.Pool{New: func() any {
			s := make([]C.GridCell, 0)

			return &s
		}}
		subgridLabelSlicePool = sync.Pool{New: func() any {
			s := make([]*C.char, 0)

			return &s
		}}
	})
}

// getCommonGridSizes returns common screen resolutions to prewarm grids for.
func getCommonGridSizes() []image.Rectangle {
	return []image.Rectangle{
		image.Rect(0, 0, 1280, 800),  //nolint:mnd
		image.Rect(0, 0, 1366, 768),  //nolint:mnd
		image.Rect(0, 0, 1440, 900),  //nolint:mnd
		image.Rect(0, 0, 1920, 1080), //nolint:mnd
		image.Rect(0, 0, 2560, 1440), //nolint:mnd
		image.Rect(0, 0, 3440, 1440), //nolint:mnd
		image.Rect(0, 0, 3840, 2160), //nolint:mnd
	}
}

func prewarm(config config.GridConfig) {
	if !config.PrewarmEnabled {
		return
	}

	options := domainGrid.Options{
		Characters:     config.Characters,
		RowLabels:      config.RowLabels,
		ColLabels:      config.ColLabels,
		MaxLabelLength: config.MaxLabelLength,
	}
	go func() {
		for _, rect := range getCommonGridSizes() {
			_ = domainGrid.NewGridWithOptions(options, rect, zap.NewNop())
		}
	}()
}

// NewOverlayWithWindow creates a grid overlay instance using a shared window and prewarms common grid sizes.
func NewOverlayWithWindow(
	config config.GridConfig,
	logger *zap.Logger,
	windowPtr unsafe.Pointer,
) *Overlay {
	initGridPools()
	prewarm(config)
	base := overlayutil.NewBaseOverlayWithWindow(logger, windowPtr)
	base.CallbackManager.SetComponent("grid")

	return &Overlay{
		window:          C.OverlayWindow(base.Window),
		config:          config,
		logger:          logger,
		callbackManager: base.CallbackManager,
		styleCache:      base.StyleCache,
	}
}

// Window returns the overlay window.
func (o *Overlay) Window() C.OverlayWindow {
	return o.window
}

// Config returns the grid config.
func (o *Overlay) Config() config.GridConfig {
	o.configMu.RLock()
	defer o.configMu.RUnlock()

	return o.config
}

// Logger returns the logger.
func (o *Overlay) Logger() *zap.Logger {
	return o.logger
}

// SetConfig updates the overlay's config (e.g., after config reload).
func (o *Overlay) SetConfig(config config.GridConfig) {
	o.configMu.Lock()
	o.config = config
	o.configMu.Unlock()

	o.freeAllCaches()
}

// SetVirtualPointerConfig stores the virtual pointer UI config. color is the
// text color hex, already resolved for the active theme.
func (o *Overlay) SetVirtualPointerConfig(cfg config.VirtualPointerUI, color string) {
	o.configMu.Lock()
	o.virtualPointerCfg = cfg
	o.virtualPointerColor = color
	o.configMu.Unlock()
}

// SetHideUnmatched sets whether to hide unmatched cells.
func (o *Overlay) SetHideUnmatched(hide bool) {
	hideInt := 0
	if hide {
		hideInt = 1
	}
	C.NeruSetHideUnmatched(o.window, C.int(hideInt))
}

// ShowVirtualPointer renders a virtual pointer at the current selection point.
func (o *Overlay) ShowVirtualPointer(
	point image.Point,
	size int,
	fillColor string,
) {
	o.configMu.RLock()
	appearance := o.virtualPointerCfg
	textColor := o.virtualPointerColor
	o.configMu.RUnlock()

	overlayutil.ShowCursorIndicator(
		unsafe.Pointer(o.window), point, size, fillColor, appearance, textColor,
	)
}

// HideVirtualPointer removes the virtual pointer from the overlay.
func (o *Overlay) HideVirtualPointer() {
	C.NeruHideCursorIndicator(o.window)
}

// Show displays the grid overlay.
func (o *Overlay) Show() {
	C.NeruShowOverlayWindow(o.window)
}

// Hide hides the grid overlay.
func (o *Overlay) Hide() {
	C.NeruHideOverlayWindow(o.window)
}

// Clear clears the grid overlay and resets state.
func (o *Overlay) Clear() {
	C.NeruClearOverlay(o.window)
	// Force a full redraw next time.
	o.gridStateMu.Lock()
	o.previousGrid = nil
	o.previousInput = ""
	o.previousStyle = Style{}
	o.gridStateMu.Unlock()
}

// Cleanup frees Go resources (callbackManager, styleCache, labels) but keeps
// the native window. Use it for overlays sharing the Manager's window.
func (o *Overlay) Cleanup() {
	if o.callbackManager != nil {
		o.callbackManager.Cleanup()
	}
	o.freeAllCaches()
}

// Destroy destroys the grid overlay window.
func (o *Overlay) Destroy() {
	o.Cleanup()

	if o.window != nil {
		C.NeruDestroyOverlayWindow(o.window)
		o.window = nil
	}
}

// ResizeToMainScreen resizes the overlay window to the current main screen.
func (o *Overlay) ResizeToMainScreen() {
	C.NeruResizeOverlayToMainScreen(o.window)
}

// ResizeToActiveScreen resizes the overlay window with callback notification.
// Falls back to a non-callback resize if the callback ID pool is exhausted.
func (o *Overlay) ResizeToActiveScreen() {
	started := o.callbackManager.StartResizeOperation(func(callbackID uint64, generation uint64) {
		// CallbackIDToPointer packs the ID and generation in a form go vet
		// accepts.
		contextPtr := overlayutil.CallbackIDToPointer(callbackID, generation)

		C.NeruResizeOverlayToActiveScreenWithCallback(
			o.window,
			C.ResizeCompletionCallback(C.gridResizeCompletionCallback),
			contextPtr,
		)
	})
	if !started {
		// Pool exhausted. Still move the overlay to the right screen.
		C.NeruResizeOverlayToActiveScreen(o.window)
	}
}

// DrawGrid renders the flat grid with all 3-char cells visible.
func (o *Overlay) DrawGrid(grid *domainGrid.Grid, currentInput string, style Style) error {
	cells := grid.AllCells()

	if len(cells) == 0 {
		o.Clear()

		return nil
	}

	// runtime.ReadMemStats stops the world, so only call it at debug level.
	debugPerf := o.logger.Core().Enabled(zap.DebugLevel)

	var start time.Time
	var msBefore runtime.MemStats

	if debugPerf {
		start = time.Now()
		runtime.ReadMemStats(&msBefore)
	}

	o.gridStateMu.RLock()
	canIncrementalUpdate := o.previousGrid != nil
	o.gridStateMu.RUnlock()

	if canIncrementalUpdate {
		if o.drawGridIncremental(grid, currentInput, style) {
			o.gridStateMu.Lock()
			o.previousGrid = grid
			o.previousInput = currentInput
			o.previousStyle = style
			o.gridStateMu.Unlock()

			o.logger.Debug("Grid incremental update successful")
			// Caller still calls Show().

			return nil
		}
		o.logger.Debug("Grid incremental update failed, falling back to full redraw")
	}

	o.Clear()
	visibleCells := o.filterCellsByViewport(cells)
	o.drawGridCells(visibleCells, currentInput, style, style.LabelFontSizeFor(1, grid))

	o.gridStateMu.Lock()
	o.previousGrid = grid
	o.previousInput = currentInput
	o.previousStyle = style
	o.gridStateMu.Unlock()

	if debugPerf {
		var msAfter runtime.MemStats
		runtime.ReadMemStats(&msAfter)
		o.logger.Debug("Grid draw perf",
			zap.Int("cell_count", len(cells)),
			zap.Duration("duration", time.Since(start)),
			zap.Uint64("alloc_bytes_delta", msAfter.Alloc-msBefore.Alloc),
			zap.Uint64("sys_bytes_delta", msAfter.Sys-msBefore.Sys))
	}

	return nil
}

// UpdateMatches updates matched state without redrawing all cells.
func (o *Overlay) UpdateMatches(prefix string) {
	cPrefix := C.CString(prefix)
	defer C.free(unsafe.Pointer(cPrefix))
	C.NeruUpdateGridMatchPrefix(o.window, cPrefix)
}

// ShowSubgrid draws a 3x3 subgrid inside the selected cell.
func (o *Overlay) ShowSubgrid(cell *domainGrid.Cell, style Style) {
	// Snapshot under configMu to avoid racing SetConfig. Keys arrive resolved
	// (config.ResolveSublayerKeys), so don't add a fallback here.
	o.configMu.RLock()
	keys := o.config.SublayerKeys
	o.configMu.RUnlock()

	// Hold drawMu.RLock from label lookup through the C draw so freeAllCaches
	// can't free labels mid-draw.
	o.drawMu.RLock()

	// Same keys the mode layer selects on (internal/domain/grid/subgrid_keys.go).
	chars := domainGrid.SubgridKeys(keys, domainGrid.MaxKeyIndex)
	count := len(chars)

	tmpCells := subgridCellSlicePool.Get()
	cellsPtr, _ := tmpCells.(*[]C.GridCell)
	if cap(*cellsPtr) < count {
		s := make([]C.GridCell, count)
		cellsPtr = &s
	} else {
		*cellsPtr = (*cellsPtr)[:count]
	}
	cells := *cellsPtr
	tmpLabels := subgridLabelSlicePool.Get()
	labelsPtr, _ := tmpLabels.(*[]*C.char)
	if cap(*labelsPtr) < count {
		s := make([]*C.char, count)
		labelsPtr = &s
	} else {
		*labelsPtr = (*labelsPtr)[:count]
	}
	labels := *labelsPtr

	// Same rects the mode layer moves the cursor into
	// (internal/domain/grid/subgrid_cells.go).
	subCells := domainGrid.SubgridCells(cell.Bounds(), domain.SubgridDimensions())

	// One cell per key. Fewer keys than cells leaves the last cells unlabelled.
	// MaxKeyIndex caps keys at the cell count.
	for cellIndex := range cells {
		label := string(chars[cellIndex])
		labels[cellIndex] = (*C.char)(o.labels.Get(label))
		subCell := subCells[cellIndex]

		var gridCell C.GridCell
		gridCell.label = labels[cellIndex]
		gridCell.bounds.origin.x = C.double(subCell.Min.X)
		gridCell.bounds.origin.y = C.double(subCell.Min.Y)
		gridCell.bounds.size.width = C.double(subCell.Dx())
		gridCell.bounds.size.height = C.double(subCell.Dy())
		gridCell.isMatched = C.int(0)
		gridCell.isSubgrid = C.int(1)
		gridCell.matchedPrefixLength = C.int(0)

		cells[cellIndex] = gridCell
	}

	// Reuse cached style strings.
	cachedStyle := o.styleCache.Get(func(cached *overlayutil.CachedStyle) {
		cached.FontFamily = unsafe.Pointer(C.CString(style.FontFamily()))
		cached.BgColor = unsafe.Pointer(C.CString(style.BackgroundColor()))
		cached.TextColor = unsafe.Pointer(C.CString(style.TextColor()))
		cached.MatchedTextColor = unsafe.Pointer(C.CString(style.MatchedTextColor()))
		cached.MatchedBgColor = unsafe.Pointer(C.CString(style.MatchedBackgroundColor()))
		cached.MatchedBorderColor = unsafe.Pointer(C.CString(style.MatchedBorderColor()))
		cached.BorderColor = unsafe.Pointer(C.CString(style.BorderColor()))
	})

	finalStyle := C.GridCellStyle{
		fontSize:               C.int(style.SubgridLabelFontSizeIn(1, 1, subCells)),
		fontFamily:             (*C.char)(cachedStyle.FontFamily),
		backgroundColor:        (*C.char)(cachedStyle.BgColor),
		textColor:              (*C.char)(cachedStyle.TextColor),
		matchedTextColor:       (*C.char)(cachedStyle.MatchedTextColor),
		matchedBackgroundColor: (*C.char)(cachedStyle.MatchedBgColor),
		matchedBorderColor:     (*C.char)(cachedStyle.MatchedBorderColor),
		borderColor:            (*C.char)(cachedStyle.BorderColor),
		borderWidth:            C.int(style.BorderWidth()),
	}

	C.NeruClearOverlay(o.window)
	C.NeruDrawGridCells(o.window, &cells[0], C.int(len(cells)), finalStyle)

	o.drawMu.RUnlock()

	// Nil the cached label pointers before pooling. freeAllCaches may free
	// them once drawMu is released.
	for i := range *cellsPtr {
		(*cellsPtr)[i].label = nil
	}
	for i := range *labelsPtr {
		(*labelsPtr)[i] = nil
	}

	*cellsPtr = (*cellsPtr)[:0]
	*labelsPtr = (*labelsPtr)[:0]
	subgridCellSlicePool.Put(cellsPtr)
	subgridLabelSlicePool.Put(labelsPtr)
	// Cached style strings outlive the draw, so don't free them here.
}

// SetViewport sets the current viewport for lazy rendering and forces a full redraw on next draw.
func (o *Overlay) SetViewport(viewport image.Rectangle) {
	o.viewportMu.Lock()
	o.viewport = viewport
	o.viewportMu.Unlock()

	// Force a full redraw on the next DrawGrid.
	o.gridStateMu.Lock()
	o.previousGrid = nil
	o.previousInput = ""
	o.previousStyle = Style{}
	o.gridStateMu.Unlock()
}

// SetMaxCells sets the maximum number of cells to render (0 = no limit).
func (o *Overlay) SetMaxCells(maxCells int) {
	o.viewportMu.Lock()
	defer o.viewportMu.Unlock()
	o.maxCells = maxCells
}

// SetSharingType sets the window sharing type for screen sharing visibility.
func (o *Overlay) SetSharingType(hide bool) {
	sharingType := C.int(NSWindowSharingReadOnly)
	if hide {
		sharingType = C.int(NSWindowSharingNone)
	}

	C.NeruSetOverlaySharingType(o.window, sharingType)
}

// drawGridIncremental performs incremental updates by only redrawing changed cells.
func (o *Overlay) drawGridIncremental(
	grid *domainGrid.Grid,
	currentInput string,
	style Style,
) bool {
	o.gridStateMu.RLock()
	previousGrid := o.previousGrid
	previousInput := o.previousInput
	previousStyle := o.previousStyle
	o.gridStateMu.RUnlock()

	if previousGrid == nil {
		return false
	}

	if o.gridsAreStructurallyEqual(grid, previousGrid) && style == previousStyle {
		// Only the input changed, so update the match states in place.
		if currentInput != previousInput {
			o.updateMatchesIncremental(grid, currentInput, previousInput)

			return true
		}
		// Nothing changed, but the overlay may have been cleared between
		// activations and Go can't ask. Empty input on both sides may be the
		// first draw after a clear, so redraw.
		if currentInput == "" && previousInput == "" {
			return false
		}
		// Assume the overlay is still showing.
		return true
	}

	return o.drawGridIncrementalStructural(
		grid,
		previousGrid,
		currentInput,
		style,
		previousInput,
		previousStyle,
	)
}

// gridsAreStructurallyEqual reports whether a and b have the same cells in the
// same positions.
func (o *Overlay) gridsAreStructurallyEqual(a, b *domainGrid.Grid) bool {
	aCells := a.AllCells()
	bCells := b.AllCells()

	if len(aCells) != len(bCells) {
		return false
	}

	for i, aCell := range aCells {
		bCell := bCells[i]
		if aCell.Coordinate() != bCell.Coordinate() ||
			aCell.Bounds() != bCell.Bounds() {
			return false
		}
	}

	return true
}

// updateMatchesIncremental updates match states incrementally when input changes.
func (o *Overlay) updateMatchesIncremental(grid *domainGrid.Grid, newInput, oldInput string) {
	o.UpdateMatches(newInput)

	o.logger.Debug("Incremental match update",
		zap.Int("old_input_length", len(oldInput)),
		zap.Int("new_input_length", len(newInput)))
}

// drawGridIncrementalStructural handles structural changes using the incremental C API.
func (o *Overlay) drawGridIncrementalStructural(
	currentGrid *domainGrid.Grid,
	previousGrid *domainGrid.Grid,
	currentInput string,
	currentStyle Style,
	previousInput string,
	previousStyle Style,
) bool {
	currentCells := currentGrid.AllCells()
	previousCells := previousGrid.AllCells()

	// Reuse the grids' prebuilt coordinate index.
	previousCellMap := previousGrid.Index()
	currentCellMap := currentGrid.Index()

	// New, moved, or restyled cells.
	var cellsToAdd []*domainGrid.Cell
	for _, cell := range currentCells {
		prevCell, exists := previousCellMap[cell.Coordinate()]
		if !exists { //nolint:gocritic
			cellsToAdd = append(cellsToAdd, cell)
		} else if cell.Bounds() != prevCell.Bounds() {
			cellsToAdd = append(cellsToAdd, cell)
		} else if currentInput != previousInput || currentStyle != previousStyle {
			cellsToAdd = append(cellsToAdd, cell)
		}
	}

	// Cells gone from the current grid.
	var cellsToRemove []image.Rectangle
	for _, cell := range previousCells {
		if _, exists := currentCellMap[cell.Coordinate()]; !exists {
			cellsToRemove = append(cellsToRemove, cell.Bounds())
		}
	}

	// Every cell changed, likely a cleared overlay, so do a full redraw.
	if len(cellsToAdd) == len(currentCells) && len(cellsToRemove) == len(previousCells) {
		return false
	}

	if len(cellsToAdd) == 0 && len(cellsToRemove) == 0 {
		return true
	}

	// Hold drawMu.RLock from label lookup through the C draw so freeAllCaches
	// can't free labels mid-draw.
	o.drawMu.RLock()

	cellsToAddC := o.convertCellsToC(cellsToAdd, currentInput)

	var cellsToRemoveC []C.CGRect
	if len(cellsToRemove) > 0 {
		cellsToRemoveC = make([]C.CGRect, len(cellsToRemove))
		for i, bounds := range cellsToRemove {
			cellsToRemoveC[i] = C.CGRect{
				origin: C.CGPoint{
					x: C.double(bounds.Min.X),
					y: C.double(bounds.Min.Y),
				},
				size: C.CGSize{
					width:  C.double(bounds.Dx()),
					height: C.double(bounds.Dy()),
				},
			}
		}
	}

	cachedStyle := o.styleCache.Get(func(cached *overlayutil.CachedStyle) {
		cached.FontFamily = unsafe.Pointer(C.CString(currentStyle.FontFamily()))
		cached.BgColor = unsafe.Pointer(C.CString(currentStyle.BackgroundColor()))
		cached.TextColor = unsafe.Pointer(C.CString(currentStyle.TextColor()))
		cached.MatchedTextColor = unsafe.Pointer(C.CString(currentStyle.MatchedTextColor()))
		cached.MatchedBgColor = unsafe.Pointer(C.CString(currentStyle.MatchedBackgroundColor()))
		cached.MatchedBorderColor = unsafe.Pointer(C.CString(currentStyle.MatchedBorderColor()))
		cached.BorderColor = unsafe.Pointer(C.CString(currentStyle.BorderColor()))
	})

	finalStyle := C.GridCellStyle{
		fontSize:               C.int(currentStyle.LabelFontSizeFor(1, currentGrid)),
		fontFamily:             (*C.char)(cachedStyle.FontFamily),
		backgroundColor:        (*C.char)(cachedStyle.BgColor),
		textColor:              (*C.char)(cachedStyle.TextColor),
		matchedTextColor:       (*C.char)(cachedStyle.MatchedTextColor),
		matchedBackgroundColor: (*C.char)(cachedStyle.MatchedBgColor),
		matchedBorderColor:     (*C.char)(cachedStyle.MatchedBorderColor),
		borderColor:            (*C.char)(cachedStyle.BorderColor),
		borderWidth:            C.int(currentStyle.BorderWidth()),
	}

	var cellsToAddPtr *C.GridCell
	var cellsToRemovePtr *C.CGRect
	if len(cellsToAddC) > 0 {
		cellsToAddPtr = &cellsToAddC[0]
	}
	if len(cellsToRemoveC) > 0 {
		cellsToRemovePtr = &cellsToRemoveC[0]
	}

	C.NeruDrawIncrementGrid(
		o.window,
		cellsToAddPtr,
		C.int(len(cellsToAddC)),
		cellsToRemovePtr,
		C.int(len(cellsToRemoveC)),
		finalStyle,
	)

	o.drawMu.RUnlock()

	o.logger.Debug("Incremental structural update",
		zap.Int("cells_added", len(cellsToAdd)),
		zap.Int("cells_removed", len(cellsToRemove)))

	return true
}

// convertCellsToC converts domain grid cells to C GridCells. Caller must hold
// drawMu.RLock while the result is in use, since it points at cached labels.
func (o *Overlay) convertCellsToC(cellsGo []*domainGrid.Cell, currentInput string) []C.GridCell {
	if len(cellsGo) == 0 {
		return nil
	}

	cGridCells := make([]C.GridCell, len(cellsGo))
	cLabels := make([]*C.char, len(cellsGo))

	for cellIndex, cell := range cellsGo {
		cLabels[cellIndex] = (*C.char)(o.labels.Get(cell.Coordinate()))

		isMatched := 0
		matchedPrefixLength := 0
		if currentInput != "" && strings.HasPrefix(cell.Coordinate(), currentInput) {
			isMatched = 1
			matchedPrefixLength = len(currentInput)
		}

		cGridCells[cellIndex] = C.GridCell{
			label: cLabels[cellIndex],
			bounds: C.CGRect{
				origin: C.CGPoint{
					x: C.double(cell.Bounds().Min.X),
					y: C.double(cell.Bounds().Min.Y),
				},
				size: C.CGSize{
					width:  C.double(cell.Bounds().Dx()),
					height: C.double(cell.Bounds().Dy()),
				},
			},
			isMatched:           C.int(isMatched),
			isSubgrid:           C.int(0),
			matchedPrefixLength: C.int(matchedPrefixLength),
		}
	}

	return cGridCells
}

// filterCellsByViewport returns only cells that intersect with the viewport.
func (o *Overlay) filterCellsByViewport(cells []*domainGrid.Cell) []*domainGrid.Cell {
	o.viewportMu.RLock()
	viewport := o.viewport
	maxCells := o.maxCells
	o.viewportMu.RUnlock()

	if viewport.Empty() || maxCells == 0 {
		return cells
	}

	var visibleCells []*domainGrid.Cell

	for _, cell := range cells {
		if cell.Bounds().Overlaps(viewport) {
			visibleCells = append(visibleCells, cell)
		}
	}

	if maxCells > 0 && len(visibleCells) > maxCells {
		visibleCells = visibleCells[:maxCells]
	}

	return visibleCells
}

// freeAllCaches frees the style and label caches under drawMu, so no
// in-flight draw sees freed C pointers.
func (o *Overlay) freeAllCaches() {
	o.drawMu.Lock()
	defer o.drawMu.Unlock()

	o.styleCache.Free()
	o.labels.Free()
}

// drawGridCells draws all grid cells with their labels.
func (o *Overlay) drawGridCells(
	cellsGo []*domainGrid.Cell,
	currentInput string,
	style Style,
	labelSize float64,
) {
	// Hold drawMu.RLock from label lookup through the C draw so freeAllCaches
	// can't free labels mid-draw.
	o.drawMu.RLock()

	tmpCells := gridCellSlicePool.Get()
	cGridCellsPtr, ok := tmpCells.(*[]C.GridCell)
	if !ok {
		s := make([]C.GridCell, len(cellsGo))
		cGridCellsPtr = &s
	} else {
		if cap(*cGridCellsPtr) < len(cellsGo) {
			s := make([]C.GridCell, len(cellsGo))
			cGridCellsPtr = &s
		} else {
			*cGridCellsPtr = (*cGridCellsPtr)[:len(cellsGo)]
		}
	}
	cGridCells := *cGridCellsPtr
	tmpLabels := gridLabelSlicePool.Get()
	cLabelsPtr, typeOk := tmpLabels.(*[]*C.char)
	if !typeOk {
		s := make([]*C.char, len(cellsGo))
		cLabelsPtr = &s
	} else {
		if cap(*cLabelsPtr) < len(cellsGo) {
			s := make([]*C.char, len(cellsGo))
			cLabelsPtr = &s
		} else {
			*cLabelsPtr = (*cLabelsPtr)[:len(cellsGo)]
		}
	}
	cLabels := *cLabelsPtr

	matchedCount := 0
	for cellIndex, cell := range cellsGo {
		cLabels[cellIndex] = (*C.char)(o.labels.Get(cell.Coordinate()))

		isMatched := 0
		matchedPrefixLength := 0
		if currentInput != "" && strings.HasPrefix(cell.Coordinate(), currentInput) {
			isMatched = 1
			matchedCount++
			matchedPrefixLength = len(currentInput)
		}

		var cGridCell C.GridCell
		cGridCell.label = cLabels[cellIndex]
		cGridCell.bounds.origin.x = C.double(cell.Bounds().Min.X)
		cGridCell.bounds.origin.y = C.double(cell.Bounds().Min.Y)
		cGridCell.bounds.size.width = C.double(cell.Bounds().Dx())
		cGridCell.bounds.size.height = C.double(cell.Bounds().Dy())
		cGridCell.isMatched = C.int(isMatched)
		cGridCell.isSubgrid = C.int(0)
		cGridCell.matchedPrefixLength = C.int(matchedPrefixLength)

		cGridCells[cellIndex] = cGridCell
	}

	o.logger.Debug("Grid cell match statistics",
		zap.Int("total_cells", len(cellsGo)),
		zap.Int("matched_cells", matchedCount))

	// Reuse cached style strings.
	cachedStyle := o.styleCache.Get(func(cached *overlayutil.CachedStyle) {
		cached.FontFamily = unsafe.Pointer(C.CString(style.FontFamily()))
		cached.BgColor = unsafe.Pointer(C.CString(style.BackgroundColor()))
		cached.TextColor = unsafe.Pointer(C.CString(style.TextColor()))
		cached.MatchedTextColor = unsafe.Pointer(C.CString(style.MatchedTextColor()))
		cached.MatchedBgColor = unsafe.Pointer(C.CString(style.MatchedBackgroundColor()))
		cached.MatchedBorderColor = unsafe.Pointer(C.CString(style.MatchedBorderColor()))
		cached.BorderColor = unsafe.Pointer(C.CString(style.BorderColor()))
	})

	finalStyle := C.GridCellStyle{
		fontSize:               C.int(labelSize),
		fontFamily:             (*C.char)(cachedStyle.FontFamily),
		backgroundColor:        (*C.char)(cachedStyle.BgColor),
		textColor:              (*C.char)(cachedStyle.TextColor),
		matchedTextColor:       (*C.char)(cachedStyle.MatchedTextColor),
		matchedBackgroundColor: (*C.char)(cachedStyle.MatchedBgColor),
		matchedBorderColor:     (*C.char)(cachedStyle.MatchedBorderColor),
		borderColor:            (*C.char)(cachedStyle.BorderColor),
		borderWidth:            C.int(style.BorderWidth()),
	}

	C.NeruClearOverlay(o.window)
	C.NeruDrawGridCells(o.window, &cGridCells[0], C.int(len(cGridCells)), finalStyle)

	o.drawMu.RUnlock()

	// Nil the cached label pointers before pooling. freeAllCaches may free
	// them once drawMu is released.
	for i := range *cGridCellsPtr {
		(*cGridCellsPtr)[i].label = nil
	}
	for i := range *cLabelsPtr {
		(*cLabelsPtr)[i] = nil
	}

	*cGridCellsPtr = (*cGridCellsPtr)[:0]
	*cLabelsPtr = (*cLabelsPtr)[:0]
	gridCellSlicePool.Put(cGridCellsPtr)
	gridLabelSlicePool.Put(cLabelsPtr)
	// Cached style strings outlive the draw, so don't free them here.
}
