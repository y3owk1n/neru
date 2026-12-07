//go:build darwin

package stickyindicator

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#include "../../../platform/darwin/overlay.h"
#include <stdlib.h>
*/
import "C"

import (
	"sync"
	"time"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/overlay/render/overlayutil"
	// Links the Objective-C behind overlay.h. See ADR 0009.
	_ "github.com/y3owk1n/neru/internal/adapter/platform/darwin"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/ports"
)

const (
	// NSWindowSharingNone hides the window from screen sharing.
	NSWindowSharingNone = 0
	// NSWindowSharingReadOnly shows the window in screen sharing.
	NSWindowSharingReadOnly = 1
)

// Overlay manages the rendering of sticky modifiers indicator overlay.
type Overlay struct {
	window     C.OverlayWindow
	uiConfig   config.StickyModifiersUI
	theme      config.ThemeProvider
	logger     *zap.Logger
	styleCache *overlayutil.StyleCache

	configMu sync.RWMutex

	// Label C strings, reused across draws.
	labels overlayutil.LabelCache

	// drawMu serializes draw operations against cache invalidation.
	drawMu sync.Mutex

	memo overlayutil.IndicatorMemo[stickyDraw]
}

// stickyDraw holds the sticky indicator draw inputs that the configuration
// does not supply.
type stickyDraw struct {
	symbols string
	x, y    int
}

// NewOverlay creates a new sticky modifiers indicator overlay.
func NewOverlay(
	uiConfig config.StickyModifiersUI,
	theme config.ThemeProvider,
	logger *zap.Logger,
) (*Overlay, error) {
	base, err := overlayutil.NewBaseOverlay(logger)
	if err != nil {
		return nil, err
	}

	return &Overlay{
		window:     C.OverlayWindow(base.Window),
		uiConfig:   uiConfig,
		theme:      theme,
		logger:     logger,
		styleCache: base.StyleCache,
	}, nil
}

// Show displays the sticky modifiers indicator overlay window.
func (o *Overlay) Show() {
	if o.memo.Show(time.Now()) {
		C.NeruShowOverlayWindow(o.window)
	}
}

// Hide conceals the sticky modifiers indicator overlay window.
func (o *Overlay) Hide() {
	if o.memo.Hide() {
		C.NeruHideOverlayWindow(o.window)
	}
}

// Clear removes all content from the overlay.
func (o *Overlay) Clear() {
	if o.memo.Clear() {
		C.NeruClearOverlay(o.window)
	}
}

// ResizeToActiveScreen only forces the next draw, since a display change can
// map the same Quartz point to another Cocoa frame. Draw sizes and places the
// small window itself.
func (o *Overlay) ResizeToActiveScreen() {
	o.memo.Invalidate()
}

// Draw draws the sticky modifier symbols near the cursor, given in absolute
// Quartz coordinates. It uses a small window around the badge to save backing
// store, clamped natively to one display to avoid multi monitor flicker. The
// configured offsets are applied here. Call Show before Draw.
func (o *Overlay) Draw(xCoordinate, yCoordinate int, symbols string) {
	if symbols == "" {
		return
	}

	// Hold configMu for the whole draw so SetConfig can't write uiConfig.
	o.configMu.RLock()
	defer o.configMu.RUnlock()

	xOffset := o.uiConfig.IndicatorXOffset
	yOffset := o.uiConfig.IndicatorYOffset

	o.drawMu.Lock()
	defer o.drawMu.Unlock()

	draw := stickyDraw{symbols: symbols, x: xCoordinate, y: yCoordinate}

	unchanged, epoch := o.memo.BeginDraw(draw)
	if unchanged {
		return
	}

	label := (*C.char)(o.labels.Get(symbols))

	cachedStyle := o.styleCache.Get(func(cached *overlayutil.CachedStyle) {
		cached.FontFamily = unsafe.Pointer(
			C.CString(ports.ResolveFont(o.uiConfig.FontFamily)),
		)
		cached.BgColor = unsafe.Pointer(
			C.CString(
				o.uiConfig.BackgroundColor.ForTheme(
					o.theme,
					config.StickyModifiersBackgroundColorLight,
					config.StickyModifiersBackgroundColorDark,
				),
			),
		)
		cached.TextColor = unsafe.Pointer(
			C.CString(
				o.uiConfig.TextColor.ForTheme(
					o.theme,
					config.StickyModifiersTextColorLight,
					config.StickyModifiersTextColorDark,
				),
			),
		)
		// An indicator has no matching, so reuse TextColor.
		cached.MatchedTextColor = unsafe.Pointer(
			C.CString(
				o.uiConfig.TextColor.ForTheme(
					o.theme,
					config.StickyModifiersTextColorLight,
					config.StickyModifiersTextColorDark,
				),
			),
		)
		cached.BorderColor = unsafe.Pointer(
			C.CString(
				o.uiConfig.BorderColor.ForTheme(
					o.theme,
					config.StickyModifiersBorderColorLight,
					config.StickyModifiersBorderColorDark,
				),
			),
		)
	})

	style := C.HintStyle{
		fontSize:         C.int(o.uiConfig.FontSize),
		fontFamily:       (*C.char)(cachedStyle.FontFamily),
		backgroundColor:  (*C.char)(cachedStyle.BgColor),
		textColor:        (*C.char)(cachedStyle.TextColor),
		matchedTextColor: (*C.char)(cachedStyle.MatchedTextColor),
		borderColor:      (*C.char)(cachedStyle.BorderColor),
		borderRadius:     C.int(o.uiConfig.BorderRadius),
		borderWidth:      C.int(o.uiConfig.BorderWidth),
		paddingX:         C.int(o.uiConfig.PaddingX),
		paddingY:         C.int(o.uiConfig.PaddingY),
		showArrow:        0,
		forceFlush:       1, // Flush now, or the first show flashes an empty badge.
	}

	// Must not wait on the main queue. A mode exit waits for this draw while
	// holding the mode handler's lock.
	C.NeruShowHintIndicator(
		o.window,
		C.double(xCoordinate+xOffset),
		C.double(yCoordinate+yOffset),
		label,
		style,
	)

	o.memo.EndDraw(draw, epoch)
}

// SetConfig updates the overlay configuration.
func (o *Overlay) SetConfig(uiCfg config.StickyModifiersUI) {
	o.configMu.Lock()
	o.uiConfig = uiCfg

	o.configMu.Unlock()

	o.freeAllCaches()
}

// SetSharingType sets the window sharing type for screen sharing visibility.
func (o *Overlay) SetSharingType(hide bool) {
	sharingType := C.int(NSWindowSharingReadOnly)
	if hide {
		sharingType = C.int(NSWindowSharingNone)
	}
	C.NeruSetOverlaySharingType(o.window, sharingType)
}

// Destroy releases the overlay window resources.
func (o *Overlay) Destroy() {
	o.freeAllCaches()
	if o.window != nil {
		C.NeruDestroyOverlayWindow(o.window)
		o.window = nil
	}
}

func (o *Overlay) freeAllCaches() {
	o.drawMu.Lock()
	defer o.drawMu.Unlock()
	o.styleCache.Free()
	o.labels.Free()
	o.memo.Invalidate()
}
