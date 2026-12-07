//go:build darwin

package modeindicator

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
	// The overlay.h included above only declares its symbols. Importing the
	// bridge is what links the Objective-C that defines them (ADR 0009).
	_ "github.com/y3owk1n/neru/internal/adapter/platform/darwin"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/ports"
)

const (
	// NSWindowSharingNone hides the window from screen sharing.
	NSWindowSharingNone = 0
	// NSWindowSharingReadOnly shows the window in screen sharing.
	NSWindowSharingReadOnly = 1
)

// Overlay manages the rendering of mode indicator overlays using native platform APIs.
type Overlay struct {
	window          C.OverlayWindow
	indicatorConfig config.ModeIndicatorConfig
	// customLabels maps declared mode names to their indicator text. Their
	// colors use the shared UI defaults.
	customLabels map[string]string
	theme        config.ThemeProvider
	logger       *zap.Logger

	// styleCache holds C style strings for the last drawn mode and is freed
	// when the mode changes. Assumes one caller of DrawModeIndicator at a time
	// (startModeIndicatorPolling's single-poller guard). Concurrent draws
	// would need a per-mode cache.
	styleCache *overlayutil.StyleCache

	// configMu protects indicatorConfig from concurrent read/write.
	configMu sync.RWMutex

	// lastDrawnMode is the mode whose colors styleCache holds.
	lastDrawnMode string

	// Cached C strings for indicator labels.
	labels overlayutil.LabelCache
	// drawMu serializes draw operations against cache invalidation.
	// DrawModeIndicator and freeAllCaches both hold Lock.
	drawMu sync.Mutex

	memo overlayutil.IndicatorMemo[modeDraw]
}

// modeDraw holds the draw inputs config doesn't supply.
type modeDraw struct {
	mode string
	x, y int
}

// NewOverlay creates a new mode indicator overlay instance with its own window.
func NewOverlay(
	indicatorCfg config.ModeIndicatorConfig,
	customLabels map[string]string,
	theme config.ThemeProvider,
	logger *zap.Logger,
) (*Overlay, error) {
	base, err := overlayutil.NewBaseOverlay(logger)
	if err != nil {
		return nil, err
	}

	return &Overlay{
		window:          C.OverlayWindow(base.Window),
		indicatorConfig: indicatorCfg,
		customLabels:    customLabels,
		theme:           theme,
		logger:          logger,
		styleCache:      base.StyleCache,
	}, nil
}

// Window returns the underlying C overlay window.
func (o *Overlay) Window() C.OverlayWindow {
	return o.window
}

// Logger returns the logger.
func (o *Overlay) Logger() *zap.Logger {
	return o.logger
}

// Show displays the mode indicator overlay window.
func (o *Overlay) Show() {
	if o.memo.Show(time.Now()) {
		C.NeruShowOverlayWindow(o.window)
	}
}

// Hide conceals the mode indicator overlay window.
func (o *Overlay) Hide() {
	if o.memo.Hide() {
		C.NeruHideOverlayWindow(o.window)
	}
}

// Clear removes all highlights from the overlay.
func (o *Overlay) Clear() {
	if o.memo.Clear() {
		C.NeruClearOverlay(o.window)
	}
}

// ResizeToActiveScreen forces the next draw, since a display change can move
// a Quartz point to a different Cocoa frame. The window stays small and is
// placed per draw, so it isn't resized to the screen.
func (o *Overlay) ResizeToActiveScreen() {
	o.memo.Invalidate()
}

// DrawModeIndicator draws the label for mode (a domain.ModeName* string) at
// absolute Quartz coordinates. The native side clamps the badge to one
// display. Single goroutine only, since styleCache is refilled per mode. The
// single-poller guard enforces it.
func (o *Overlay) DrawModeIndicator(mode string, xCoordinate, yCoordinate int) {
	// Hold configMu.RLock for the whole draw so SetConfig can't race it.
	o.configMu.RLock()
	defer o.configMu.RUnlock()

	labelText := o.resolveLabelText(mode)
	if labelText == "" {
		return
	}

	xOffset := o.indicatorConfig.UI.IndicatorXOffset
	yOffset := o.indicatorConfig.UI.IndicatorYOffset

	// Hold drawMu.Lock from cache invalidation through the C draw so
	// freeAllCaches can't slip in between. One poller draws at a time, so the
	// wide lock costs nothing.
	o.drawMu.Lock()
	defer o.drawMu.Unlock()

	draw := modeDraw{mode: mode, x: xCoordinate, y: yCoordinate}

	unchanged, epoch := o.memo.BeginDraw(draw)
	if unchanged {
		return
	}

	// New mode, so re-resolve its color overrides.
	if mode != o.lastDrawnMode {
		o.styleCache.Free()
		o.lastDrawnMode = mode
	}

	label := (*C.char)(o.labels.Get(labelText))

	// Per-mode color overrides, falling back to UI defaults.
	modeConfig := o.resolveModeConfig(mode)

	if modeConfig == nil {
		return
	}

	// Cached style strings, held across draws.
	cachedStyle := o.styleCache.Get(func(cached *overlayutil.CachedStyle) {
		cached.FontFamily = unsafe.Pointer(
			C.CString(ports.ResolveFont(o.indicatorConfig.UI.FontFamily)),
		)
		cached.BgColor = unsafe.Pointer(
			C.CString(
				modeConfig.BackgroundColor.ForThemeWithOverride(
					o.indicatorConfig.UI.BackgroundColor,
					o.theme,
					config.ModeIndicatorBackgroundColorLight,
					config.ModeIndicatorBackgroundColorDark,
				),
			),
		)
		cached.TextColor = unsafe.Pointer(
			C.CString(
				modeConfig.TextColor.ForThemeWithOverride(
					o.indicatorConfig.UI.TextColor,
					o.theme,
					config.ModeIndicatorTextColorLight,
					config.ModeIndicatorTextColorDark,
				),
			),
		)
		cached.MatchedTextColor = unsafe.Pointer(
			C.CString(
				modeConfig.TextColor.ForThemeWithOverride(
					o.indicatorConfig.UI.TextColor,
					o.theme,
					config.ModeIndicatorTextColorLight,
					config.ModeIndicatorTextColorDark,
				),
			),
		) // The indicator never matches.
		cached.BorderColor = unsafe.Pointer(
			C.CString(
				modeConfig.BorderColor.ForThemeWithOverride(
					o.indicatorConfig.UI.BorderColor,
					o.theme,
					config.ModeIndicatorBorderColorLight,
					config.ModeIndicatorBorderColorDark,
				),
			),
		)
	})

	style := C.HintStyle{
		fontSize:         C.int(o.indicatorConfig.UI.FontSize),
		fontFamily:       (*C.char)(cachedStyle.FontFamily),
		backgroundColor:  (*C.char)(cachedStyle.BgColor),
		textColor:        (*C.char)(cachedStyle.TextColor),
		matchedTextColor: (*C.char)(cachedStyle.MatchedTextColor),
		borderColor:      (*C.char)(cachedStyle.BorderColor),
		borderRadius:     C.int(o.indicatorConfig.UI.BorderRadius),
		borderWidth:      C.int(o.indicatorConfig.UI.BorderWidth),
		paddingX:         C.int(o.indicatorConfig.UI.PaddingX),
		paddingY:         C.int(o.indicatorConfig.UI.PaddingY),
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

// SetConfig sets the overlay config and the declared modes' labels.
func (o *Overlay) SetConfig(
	indicatorCfg config.ModeIndicatorConfig,
	customLabels map[string]string,
) {
	o.configMu.Lock()
	o.indicatorConfig = indicatorCfg
	o.customLabels = customLabels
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

// resolveModeConfig returns the per-mode config for the given mode.
// Caller must hold configMu.RLock.
func (o *Overlay) resolveModeConfig(mode string) *config.ModeIndicatorModeConfig {
	switch mode {
	case domain.ModeNameHints:
		return &o.indicatorConfig.Hints
	case domain.ModeNameGrid:
		return &o.indicatorConfig.Grid
	case domain.ModeNameScroll:
		return &o.indicatorConfig.Scroll
	case domain.ModeNameRecursiveGrid:
		return &o.indicatorConfig.RecursiveGrid
	case domain.ModeNameBisect:
		return &o.indicatorConfig.Bisect
	case domain.ModeNameVim:
		return &o.indicatorConfig.Vim
	default:
		return customModeConfig(o.customLabels, mode)
	}
}

// resolveLabelText returns the configured label text for the given mode.
// Caller must hold configMu.RLock.
func (o *Overlay) resolveLabelText(mode string) string {
	mc := o.resolveModeConfig(mode)
	if mc == nil {
		return ""
	}

	return mc.Text
}

// freeAllCaches frees the style and label caches under drawMu, so no
// in-flight draw sees freed C pointers.
func (o *Overlay) freeAllCaches() {
	o.drawMu.Lock()
	defer o.drawMu.Unlock()
	o.styleCache.Free()
	o.lastDrawnMode = ""
	o.labels.Free()
	o.memo.Invalidate()
}
