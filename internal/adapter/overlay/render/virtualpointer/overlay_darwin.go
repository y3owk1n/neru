//go:build darwin

package virtualpointer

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

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/overlayutil"
	// Links the Objective-C behind overlay.h. See ADR 0009.
	_ "github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
	"github.com/y3owk1n/neru/v2/internal/config"
)

const (
	// NSWindowSharingNone hides the window from screen sharing.
	NSWindowSharingNone = 0
	// NSWindowSharingReadOnly shows the window in screen sharing.
	NSWindowSharingReadOnly = 1
)

// Overlay renders a virtual pointer that follows the cursor in a small window.
type Overlay struct {
	window C.OverlayWindow
	config config.VirtualPointerConfig
	theme  config.ThemeProvider
	logger *zap.Logger

	configMu sync.RWMutex

	memo overlayutil.IndicatorMemo[pointerDraw]
}

// pointerDraw holds the virtual pointer draw inputs that the configuration
// does not supply.
type pointerDraw struct {
	x, y, size int
	fillColor  string
}

// NewOverlay creates a dedicated virtual pointer overlay window.
func NewOverlay(
	cfg config.VirtualPointerConfig,
	theme config.ThemeProvider,
	logger *zap.Logger,
) (*Overlay, error) {
	base, err := overlayutil.NewBaseOverlay(logger)
	if err != nil {
		return nil, err
	}

	return &Overlay{
		window: C.OverlayWindow(base.Window),
		config: cfg,
		theme:  theme,
		logger: logger,
	}, nil
}

// SetConfig updates the virtual pointer configuration.
func (o *Overlay) SetConfig(cfg config.VirtualPointerConfig) {
	o.configMu.Lock()
	defer o.configMu.Unlock()

	o.config = cfg
	o.memo.Invalidate()
}

// Show displays the virtual pointer overlay window.
func (o *Overlay) Show() {
	if o.memo.Show(time.Now()) {
		C.NeruShowOverlayWindow(o.window)
	}
}

// Hide conceals the virtual pointer overlay window.
func (o *Overlay) Hide() {
	if o.memo.Hide() {
		C.NeruHideOverlayWindow(o.window)
	}
}

// Clear removes the virtual pointer from the overlay.
func (o *Overlay) Clear() {
	if o.memo.Clear() {
		C.NeruHideCursorIndicator(o.window)
	}
}

// SetSharingType sets the window sharing type for screen sharing visibility.
func (o *Overlay) SetSharingType(hide bool) {
	sharingType := C.int(NSWindowSharingReadOnly)
	if hide {
		sharingType = C.int(NSWindowSharingNone)
	}

	C.NeruSetOverlaySharingType(o.window, sharingType)
}

// ResizeToActiveScreen forces the next draw, since a display change can map
// the same Quartz point to another Cocoa frame.
func (o *Overlay) ResizeToActiveScreen() {
	o.memo.Invalidate()
}

// Draw moves the overlay to the cursor and draws the pointer. A configured char
// is drawn in the configured font and text color, otherwise a circle in
// fillColor.
func (o *Overlay) Draw(xCoordinate, yCoordinate, size int, fillColor string) {
	if size < 1 || fillColor == "" {
		return
	}

	draw := pointerDraw{x: xCoordinate, y: yCoordinate, size: size, fillColor: fillColor}

	unchanged, epoch := o.memo.BeginDraw(draw)
	if unchanged {
		return
	}

	o.configMu.RLock()
	cfg := o.config
	o.configMu.RUnlock()

	cFillColor := C.CString(fillColor)
	cLabelChar := C.CString(cfg.UI.Char)
	cFontFamily := C.CString(cfg.UI.FontFamily)
	cTextColor := C.CString(cfg.UI.TextColor.ForTheme(
		o.theme, config.VirtualPointerTextColorLight, config.VirtualPointerTextColorDark,
	))

	defer C.free(unsafe.Pointer(cFillColor))
	defer C.free(unsafe.Pointer(cLabelChar))
	defer C.free(unsafe.Pointer(cFontFamily))
	defer C.free(unsafe.Pointer(cTextColor))

	C.NeruPositionAndDrawVirtualPointer(
		o.window,
		C.double(xCoordinate),
		C.double(yCoordinate),
		C.CursorIndicatorStyle{
			radius:     C.double(size),
			fillColor:  cFillColor,
			labelChar:  cLabelChar,
			fontFamily: cFontFamily,
			fontSize:   C.int(cfg.UI.FontSize),
			textColor:  cTextColor,
		},
	)

	o.memo.EndDraw(draw, epoch)
}

// Destroy releases the overlay window.
func (o *Overlay) Destroy() {
	if o.window != nil {
		C.NeruDestroyOverlayWindow(o.window)
		o.window = nil
	}
}
