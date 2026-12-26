//go:build darwin

package hints

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#include "../../../platform/darwin/overlay.h"
#include <stdlib.h>

// Callback function that Go can reference.
extern void resizeHintCompletionCallback(void* context);
*/
import "C"

import (
	"image"
	"sync"
	"time"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/overlayutil"
	// The overlay.h included above only declares its symbols. Importing the
	// bridge is what links the Objective-C that defines them (ADR 0009).
	_ "github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

//export resizeHintCompletionCallback
func resizeHintCompletionCallback(context unsafe.Pointer) {
	ctx := *(*overlayutil.CallbackContext)(context)

	// Copied, so free the C heap context.
	overlayutil.FreeCallbackContext(context)

	overlayutil.CompleteGlobalCallback(ctx.CallbackID, ctx.Generation)
}

var (
	hintDataPool sync.Pool
	hintPoolOnce sync.Once
)

func boolToInt(v bool) int {
	if v {
		return 1
	}

	return 0
}

// hintPlacementValue maps a configured placement to its overlay.h macro.
// internal/architecture/hint_placement_vocabulary_test.go checks each arm.
// Every value in config.HintPlacements() needs a branch. Anything else returns
// CodeNotSupported and the caller skips the draw, so a new placement can't
// silently draw at the bottom.
//
// Empty means no config has been applied yet. It uses the documented default,
// like Linux and Windows (`badge.ResolveHintOffset`).
func hintPlacementValue(placement string) (int, error) {
	if placement == "" {
		placement = config.HintPlacementDefault
	}

	switch placement {
	case config.HintPlacementTop:
		return int(C.HINT_PLACEMENT_TOP), nil
	case config.HintPlacementCenter:
		return int(C.HINT_PLACEMENT_CENTER), nil
	case config.HintPlacementBottom:
		return int(C.HINT_PLACEMENT_BOTTOM), nil
	default:
		return 0, derrors.New(
			derrors.CodeNotSupported,
			"hint placement is not drawn by the macos overlay",
		)
	}
}

// Overlay manages the rendering of hint overlays using native platform APIs.
type Overlay struct {
	window C.OverlayWindow
	config config.HintsConfig
	logger *zap.Logger
	// placementRefusal warns once per refused placement.
	placementRefusal overlayutil.WarnLatch

	// configMu protects config from concurrent read/write.
	configMu sync.RWMutex

	callbackManager *overlayutil.CallbackManager

	// Cached C strings for style properties.
	styleCache *overlayutil.StyleCache

	// Label C strings live until Clear() or Destroy(). The C overlay keeps the
	// pointers between draws for incremental updates, so evicting them early
	// blanks labels.
	labels overlayutil.LabelCache

	// drawMu serializes draw operations against cache invalidation.
	// Draw paths hold RLock, and freeAllCaches holds Lock.
	drawMu sync.RWMutex

	// Last draw, for incremental updates. Assumes Hint values don't change
	// between draws.
	hintStateMu   sync.RWMutex
	previousHints []*Hint
	previousInput string
	previousStyle StyleMode
}

func initPools() {
	hintPoolOnce.Do(func() {
		hintDataPool = sync.Pool{New: func() any {
			s := make([]C.HintData, 0)

			return &s
		}}
	})
}

// NewOverlayWithWindow creates a hint overlay instance using a shared window.
func NewOverlayWithWindow(
	config config.HintsConfig,
	logger *zap.Logger,
	windowPtr unsafe.Pointer,
) (*Overlay, error) {
	initPools()
	base := overlayutil.NewBaseOverlayWithWindow(logger, windowPtr)
	base.CallbackManager.SetComponent("hints")

	return &Overlay{
		window:          C.OverlayWindow(base.Window),
		config:          config,
		logger:          logger,
		callbackManager: base.CallbackManager,
		styleCache:      base.StyleCache,
	}, nil
}

// Window returns the underlying C overlay window.
func (o *Overlay) Window() C.OverlayWindow {
	return o.window
}

// Config returns the hints config.
func (o *Overlay) Config() config.HintsConfig {
	o.configMu.RLock()
	defer o.configMu.RUnlock()

	return o.config
}

// Logger returns the logger.
func (o *Overlay) Logger() *zap.Logger { return o.logger }

// Show shows the overlay.
func (o *Overlay) Show() {
	C.NeruShowOverlayWindow(o.window)
}

// Hide hides the overlay.
func (o *Overlay) Hide() {
	C.NeruHideOverlayWindow(o.window)
}

// Clear clears all hints from the overlay and resets state.
func (o *Overlay) Clear() {
	C.NeruClearOverlay(o.window)
	// Force a full redraw next time.
	o.hintStateMu.Lock()
	o.previousHints = nil
	o.previousInput = ""
	o.previousStyle = StyleMode{}
	o.hintStateMu.Unlock()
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
			C.ResizeCompletionCallback(C.resizeHintCompletionCallback),
			contextPtr,
		)
	})
	if !started {
		// Pool exhausted. Still move the overlay to the right screen.
		C.NeruResizeOverlayToActiveScreen(o.window)
	}
}

// DrawHintsWithStyle draws hints with style. A placement this overlay can't
// draw returns CodeNotSupported and logs a warning, since the caller degrades
// quietly.
func (o *Overlay) DrawHintsWithStyle(hints []*Hint, style StyleMode) error {
	return o.drawHintsInternal(hints, style, true)
}

// DrawSearchInput draws the active hints search input.
func (o *Overlay) DrawSearchInput(
	query string,
	resultCount int,
	frame SearchInputFrame,
	style SearchInputStyle,
) error {
	cQuery := C.CString(query)

	defer C.free(unsafe.Pointer(cQuery))

	cFontFamily := C.CString(style.FontFamily())
	cBackgroundColor := C.CString(style.BackgroundColor())
	cTextColor := C.CString(style.TextColor())
	cBorderColor := C.CString(style.BorderColor())

	defer C.free(unsafe.Pointer(cFontFamily))

	defer C.free(unsafe.Pointer(cBackgroundColor))

	defer C.free(unsafe.Pointer(cTextColor))

	defer C.free(unsafe.Pointer(cBorderColor))

	input := C.SearchInputData{
		query:       cQuery,
		resultCount: C.int(resultCount),
		position: C.CGPoint{
			x: C.double(frame.Position().X),
			y: C.double(frame.Position().Y),
		},
		width: C.double(frame.Width()),
	}
	cStyle := C.SearchInputStyle{
		fontSize:        C.int(style.FontSize()),
		fontFamily:      cFontFamily,
		backgroundColor: cBackgroundColor,
		textColor:       cTextColor,
		borderColor:     cBorderColor,
		borderRadius:    C.int(style.BorderRadius()),
		borderWidth:     C.int(style.BorderWidth()),
		paddingX:        C.int(style.PaddingX()),
		paddingY:        C.int(style.PaddingY()),
	}

	C.NeruDrawHintSearchInput(o.window, input, cStyle)

	return nil
}

// HideSearchInput hides the hints search input.
func (o *Overlay) HideSearchInput() {
	C.NeruHideHintSearchInput(o.window)
}

// SetConfig sets the overlay configuration.
func (o *Overlay) SetConfig(config config.HintsConfig) {
	o.configMu.Lock()
	o.config = config
	o.configMu.Unlock()

	o.freeAllCaches()
}

// Cleanup frees Go resources (callbackManager, styleCache, labels) but keeps
// the native window. Use it for overlays sharing the Manager's window.
func (o *Overlay) Cleanup() {
	if o.callbackManager != nil {
		o.callbackManager.Cleanup()
	}
	o.freeAllCaches()
}

// Destroy destroys the overlay.
func (o *Overlay) Destroy() {
	o.Cleanup()

	if o.window != nil {
		C.NeruDestroyOverlayWindow(o.window)
		o.window = nil
	}
}

// freeAllCaches frees the style and label caches under drawMu, so no
// in-flight draw sees freed C pointers.
func (o *Overlay) freeAllCaches() {
	o.drawMu.Lock()
	defer o.drawMu.Unlock()

	o.styleCache.Free()
	o.labels.Free()
}

// drawHintsInternal draws hints. The placement is resolved once up front, so
// Objective-C never gets an unhandled one. An empty set clears the overlay
// even with a bad placement, so stale labels don't stay on screen.
func (o *Overlay) drawHintsInternal(hints []*Hint, style StyleMode, showArrow bool) error {
	if len(hints) == 0 {
		o.Clear()

		return nil
	}

	placement, placementErr := hintPlacementValue(style.Placement())
	if placementErr != nil {
		// The mode handler degrades quietly on CodeNotSupported, so warn here.
		// The placement is a config keyword, safe to log.
		o.placementRefusal.Warn(o.logger, style.Placement(),
			"Hint placement not drawn by the macos overlay",
			zap.String("placement", style.Placement()),
		)

		return placementErr
	}

	o.placementRefusal.Reset()

	start := time.Now()

	// Current input is the first non-empty matched prefix.
	currentInput := ""
	for _, hint := range hints {
		if len(hint.MatchedPrefix()) > 0 {
			currentInput = hint.MatchedPrefix()

			break
		}
	}

	o.hintStateMu.RLock()
	canIncrementalUpdate := len(o.previousHints) > 0
	o.hintStateMu.RUnlock()

	if canIncrementalUpdate {
		if o.drawHintsIncremental(hints, currentInput, style, placement, showArrow) {
			o.hintStateMu.Lock()
			o.previousHints = make([]*Hint, len(hints))
			copy(o.previousHints, hints)
			o.previousInput = currentInput
			o.previousStyle = style
			o.hintStateMu.Unlock()

			if ce := o.logger.Check(
				zap.DebugLevel,
				"Hints incremental update successful",
			); ce != nil {
				ce.Write()
			}

			return nil
		}
		if ce := o.logger.Check(
			zap.DebugLevel,
			"Hints incremental update failed, falling back to full redraw",
		); ce != nil {
			ce.Write()
		}
	}

	// Hold drawMu.RLock from label lookup through the C draw so freeAllCaches
	// can't free strings the HintData slice still points to.
	o.drawMu.RLock()

	tmpHints := hintDataPool.Get()
	cHintsPtr, _ := tmpHints.(*[]C.HintData)
	if cap(*cHintsPtr) < len(hints) {
		s := make([]C.HintData, len(hints))
		cHintsPtr = &s
	} else {
		*cHintsPtr = (*cHintsPtr)[:len(hints)]
	}
	cHints := *cHintsPtr

	matchedCount := 0
	for i, hint := range hints {
		cLabel := (*C.char)(o.labels.Get(hint.Label()))
		cHints[i] = C.HintData{
			label: cLabel,
			position: C.CGPoint{
				x: C.double(hint.Position().X),
				y: C.double(hint.Position().Y),
			},
			size: C.CGSize{
				width:  C.double(hint.Size().X),
				height: C.double(hint.Size().Y),
			},
			matchedPrefixLength: C.int(len(hint.MatchedPrefix())),
		}

		if len(hint.MatchedPrefix()) > 0 {
			matchedCount++
		}
	}

	if ce := o.logger.Check(zap.DebugLevel, "Hint match statistics"); ce != nil {
		ce.Write(
			zap.Int("total_hints", len(hints)),
			zap.Int("matched_hints", matchedCount))
	}

	// Reuse cached style strings.
	cachedStyle := o.styleCache.Get(func(_cachedStyle *overlayutil.CachedStyle) {
		_cachedStyle.FontFamily = unsafe.Pointer(C.CString(style.FontFamily()))
		_cachedStyle.BgColor = unsafe.Pointer(C.CString(style.BackgroundColor()))
		_cachedStyle.TextColor = unsafe.Pointer(C.CString(style.TextColor()))
		_cachedStyle.MatchedTextColor = unsafe.Pointer(C.CString(style.MatchedTextColor()))
		_cachedStyle.BorderColor = unsafe.Pointer(C.CString(style.BorderColor()))
		_cachedStyle.BoundaryBgColor = unsafe.Pointer(C.CString(style.BoundaryBackgroundColor()))
		_cachedStyle.BoundaryBorderColor = unsafe.Pointer(C.CString(style.BoundaryBorderColor()))
	})

	arrowFlag := 0
	if showArrow {
		arrowFlag = 1
	}

	finalStyle := C.HintStyle{
		fontSize:                 C.int(style.FontSize()),
		fontFamily:               (*C.char)(cachedStyle.FontFamily),
		backgroundColor:          (*C.char)(cachedStyle.BgColor),
		textColor:                (*C.char)(cachedStyle.TextColor),
		matchedTextColor:         (*C.char)(cachedStyle.MatchedTextColor),
		borderColor:              (*C.char)(cachedStyle.BorderColor),
		borderRadius:             C.int(style.BorderRadius()),
		borderWidth:              C.int(style.BorderWidth()),
		paddingX:                 C.int(style.PaddingX()),
		paddingY:                 C.int(style.PaddingY()),
		showArrow:                C.int(arrowFlag),
		placement:                C.int(placement),
		xOffset:                  C.int(style.XOffset()),
		yOffset:                  C.int(style.YOffset()),
		boundaryHighlightEnabled: C.int(boolToInt(style.BoundaryHighlightEnabled())),
		boundaryBorderWidth:      C.int(style.BoundaryBorderWidth()),
		boundaryBorderRadius:     C.int(style.BoundaryBorderRadius()),
		boundaryBackgroundColor:  (*C.char)(cachedStyle.BoundaryBgColor),
		boundaryBorderColor:      (*C.char)(cachedStyle.BoundaryBorderColor),
	}

	C.NeruDrawHints(o.window, &cHints[0], C.int(len(cHints)), finalStyle)

	o.drawMu.RUnlock()

	// Nil the cached label pointers before pooling. freeAllCaches may free
	// them once drawMu is released.
	for i := range *cHintsPtr {
		(*cHintsPtr)[i].label = nil
	}

	*cHintsPtr = (*cHintsPtr)[:0]
	hintDataPool.Put(cHintsPtr)
	// Cached label and style strings outlive the draw, so don't free them here.

	o.hintStateMu.Lock()
	o.previousHints = make([]*Hint, len(hints))
	copy(o.previousHints, hints)
	o.previousInput = currentInput
	o.previousStyle = style
	o.hintStateMu.Unlock()

	if ce := o.logger.Check(zap.DebugLevel, "Hints queued for drawing"); ce != nil {
		ce.Write(zap.Duration("duration", time.Since(start)))
	}

	return nil
}

// drawHintsIncremental redraws only changed hints. placement is already
// resolved and validated by the caller.
func (o *Overlay) drawHintsIncremental(
	hints []*Hint,
	currentInput string,
	style StyleMode,
	placement int,
	showArrow bool,
) bool {
	o.hintStateMu.RLock()
	previousHints := o.previousHints
	previousInput := o.previousInput
	previousStyle := o.previousStyle
	o.hintStateMu.RUnlock()

	if len(previousHints) == 0 {
		return false
	}

	if o.hintsAreStructurallyEqual(hints, previousHints) && style == previousStyle {
		// Only the input changed, so update the match states in place.
		if currentInput != previousInput {
			o.updateMatchesIncremental(currentInput)

			return true
		}
		// Nothing changed, but the overlay may have been cleared between
		// activations. Empty input with no previous input may be the first
		// draw after a clear, so redraw.
		if currentInput == "" && previousInput == "" {
			return false
		}
		// Assume the overlay is still showing.
		return true
	}

	return o.drawHintsIncrementalStructural(
		hints,
		previousHints,
		currentInput,
		style,
		previousInput,
		previousStyle,
		placement,
		showArrow,
	)
}

// hintsAreStructurallyEqual reports whether both lists hold the same hints at
// the same positions. It compares by index first, which usually matches since
// previousHints is a copy, and falls back to a map lookup.
func (o *Overlay) hintsAreStructurallyEqual(hintsA, hintsB []*Hint) bool {
	if len(hintsA) != len(hintsB) {
		return false
	}

	// Fast path: same order, no allocation.
	fastEqual := true
	for i, hintA := range hintsA {
		hintB := hintsB[i]
		if hintA.Position() != hintB.Position() ||
			hintA.Label() != hintB.Label() ||
			hintA.Size() != hintB.Size() {
			fastEqual = false

			break
		}
	}

	if fastEqual {
		return true
	}

	// Slow path: order differs.
	hintsBMap := make(map[image.Point]*Hint, len(hintsB))
	for _, hint := range hintsB {
		hintsBMap[hint.Position()] = hint
	}

	for _, hintA := range hintsA {
		hintB, exists := hintsBMap[hintA.Position()]
		if !exists {
			return false
		}
		if hintA.Label() != hintB.Label() || hintA.Size() != hintB.Size() {
			return false
		}
	}

	return true
}

// updateMatchesIncremental updates match states incrementally when input changes.
func (o *Overlay) updateMatchesIncremental(newInput string) {
	cPrefix := C.CString(newInput)
	defer C.free(unsafe.Pointer(cPrefix))

	C.NeruUpdateHintMatchPrefix(o.window, cPrefix)

	if ce := o.logger.Check(zap.DebugLevel, "Incremental match update"); ce != nil {
		ce.Write(zap.Int("input_length", len(newInput)))
	}
}

// drawHintsIncrementalStructural applies added, removed and changed hints
// through the incremental C API.
func (o *Overlay) drawHintsIncrementalStructural(
	currentHints []*Hint,
	previousHints []*Hint,
	currentInput string,
	currentStyle StyleMode,
	previousInput string,
	previousStyle StyleMode,
	placement int,
	showArrow bool,
) bool {
	previousHintMap := make(map[image.Point]*Hint, len(previousHints))
	for _, hint := range previousHints {
		previousHintMap[hint.Position()] = hint
	}
	currentHintMap := make(map[image.Point]*Hint, len(currentHints))
	for _, hint := range currentHints {
		currentHintMap[hint.Position()] = hint
	}

	// New, relabelled, or restyled hints.
	var hintsToAdd []*Hint
	for _, hint := range currentHints {
		prevHint, exists := previousHintMap[hint.Position()]
		if !exists { //nolint:gocritic
			hintsToAdd = append(hintsToAdd, hint)
		} else if hint.Label() != prevHint.Label() {
			hintsToAdd = append(hintsToAdd, hint)
		} else if currentInput != previousInput || currentStyle != previousStyle {
			hintsToAdd = append(hintsToAdd, hint)
		}
	}

	// Hints gone from the current set.
	var positionsToRemove []image.Point
	for _, hint := range previousHints {
		if _, exists := currentHintMap[hint.Position()]; !exists {
			positionsToRemove = append(positionsToRemove, hint.Position())
		}
	}

	// Every hint changed, likely a cleared overlay, so do a full redraw.
	if len(hintsToAdd) == len(currentHints) && len(positionsToRemove) == len(previousHints) {
		return false
	}

	if len(hintsToAdd) == 0 && len(positionsToRemove) == 0 {
		return true
	}

	// Hold drawMu.RLock from label lookup through the C draw so freeAllCaches
	// can't free labels mid-draw.
	o.drawMu.RLock()

	// Labels come from the cache and outlive the call.
	hintsToAddC := o.convertHintsToC(hintsToAdd, currentInput)

	var positionsToRemoveC []C.CGPoint
	if len(positionsToRemove) > 0 {
		positionsToRemoveC = make([]C.CGPoint, len(positionsToRemove))
		for i, pos := range positionsToRemove {
			positionsToRemoveC[i] = C.CGPoint{
				x: C.double(pos.X),
				y: C.double(pos.Y),
			}
		}
	}

	cachedStyle := o.styleCache.Get(func(_cachedStyle *overlayutil.CachedStyle) {
		_cachedStyle.FontFamily = unsafe.Pointer(C.CString(currentStyle.FontFamily()))
		_cachedStyle.BgColor = unsafe.Pointer(C.CString(currentStyle.BackgroundColor()))
		_cachedStyle.TextColor = unsafe.Pointer(C.CString(currentStyle.TextColor()))
		_cachedStyle.MatchedTextColor = unsafe.Pointer(C.CString(currentStyle.MatchedTextColor()))
		_cachedStyle.BorderColor = unsafe.Pointer(C.CString(currentStyle.BorderColor()))
		_cachedStyle.BoundaryBgColor = unsafe.Pointer(
			C.CString(currentStyle.BoundaryBackgroundColor()),
		)
		_cachedStyle.BoundaryBorderColor = unsafe.Pointer(
			C.CString(currentStyle.BoundaryBorderColor()),
		)
	})

	arrowFlag := 0
	if showArrow {
		arrowFlag = 1
	}

	finalStyle := C.HintStyle{
		fontSize:                 C.int(currentStyle.FontSize()),
		fontFamily:               (*C.char)(cachedStyle.FontFamily),
		backgroundColor:          (*C.char)(cachedStyle.BgColor),
		textColor:                (*C.char)(cachedStyle.TextColor),
		matchedTextColor:         (*C.char)(cachedStyle.MatchedTextColor),
		borderColor:              (*C.char)(cachedStyle.BorderColor),
		borderRadius:             C.int(currentStyle.BorderRadius()),
		borderWidth:              C.int(currentStyle.BorderWidth()),
		paddingX:                 C.int(currentStyle.PaddingX()),
		paddingY:                 C.int(currentStyle.PaddingY()),
		showArrow:                C.int(arrowFlag),
		placement:                C.int(placement),
		xOffset:                  C.int(currentStyle.XOffset()),
		yOffset:                  C.int(currentStyle.YOffset()),
		boundaryHighlightEnabled: C.int(boolToInt(currentStyle.BoundaryHighlightEnabled())),
		boundaryBorderWidth:      C.int(currentStyle.BoundaryBorderWidth()),
		boundaryBorderRadius:     C.int(currentStyle.BoundaryBorderRadius()),
		boundaryBackgroundColor:  (*C.char)(cachedStyle.BoundaryBgColor),
		boundaryBorderColor:      (*C.char)(cachedStyle.BoundaryBorderColor),
	}

	var hintsToAddPtr *C.HintData
	var positionsToRemovePtr *C.CGPoint
	if len(hintsToAddC) > 0 {
		hintsToAddPtr = &hintsToAddC[0]
	}
	if len(positionsToRemoveC) > 0 {
		positionsToRemovePtr = &positionsToRemoveC[0]
	}

	C.NeruDrawIncrementHints(
		o.window,
		hintsToAddPtr,
		C.int(len(hintsToAddC)),
		positionsToRemovePtr,
		C.int(len(positionsToRemoveC)),
		finalStyle,
	)

	o.drawMu.RUnlock()

	if ce := o.logger.Check(zap.DebugLevel, "Incremental structural update"); ce != nil {
		ce.Write(
			zap.Int("hints_added", len(hintsToAdd)),
			zap.Int("hints_removed", len(positionsToRemove)))
	}

	return true
}

// convertHintsToC converts hints to C HintData. Caller must hold drawMu.RLock
// while the result is in use, since it points at cached labels.
func (o *Overlay) convertHintsToC(hintsGo []*Hint, currentInput string) []C.HintData {
	if len(hintsGo) == 0 {
		return nil
	}

	cHints := make([]C.HintData, len(hintsGo))

	for hintIndex, hint := range hintsGo {
		cLabel := (*C.char)(o.labels.Get(hint.Label()))

		matchedPrefixLength := 0
		if currentInput != "" {
			matchedPrefixLength = len(hint.MatchedPrefix())
		}

		cHints[hintIndex] = C.HintData{
			label: cLabel,
			position: C.CGPoint{
				x: C.double(hint.Position().X),
				y: C.double(hint.Position().Y),
			},
			size: C.CGSize{
				width:  C.double(hint.Size().X),
				height: C.double(hint.Size().Y),
			},
			matchedPrefixLength: C.int(matchedPrefixLength),
		}
	}

	return cHints
}
