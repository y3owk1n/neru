//go:build darwin

package overlayutil

/*
#include "../../../platform/darwin/overlay.h"
#include <stdlib.h>
*/
import "C"

import (
	"sync"
	"time"
	"unsafe"

	"go.uber.org/zap"
)

const (
	nsWindowSharingNone     = 0
	nsWindowSharingReadOnly = 1
)

// Badge is an indicator badge in its own small overlay window, used by the
// mode and sticky modifiers indicators. K holds the draw inputs the config
// doesn't supply.
type Badge[K comparable] struct {
	window C.OverlayWindow
	styles *StyleCache
	// styleKey is the key the colors in styles were resolved for.
	styleKey string

	// Label C strings, reused across draws.
	labels LabelCache

	// drawMu serializes draws against cache invalidation.
	drawMu sync.Mutex

	memo IndicatorMemo[K]
}

// BadgeColors are a badge's resolved colors and font family.
type BadgeColors struct {
	FontFamily, Background, Text, Border string
}

// BadgeSizes are a badge's sizes from config, in points.
type BadgeSizes struct {
	FontSize, BorderRadius, BorderWidth, PaddingX, PaddingY int
}

// NewBadge creates a badge with its own overlay window.
func NewBadge[K comparable](logger *zap.Logger) (*Badge[K], error) {
	base, err := NewBaseOverlay(logger)
	if err != nil {
		return nil, err
	}

	return &Badge[K]{window: C.OverlayWindow(base.Window), styles: base.StyleCache}, nil
}

// Show displays the badge window.
func (b *Badge[K]) Show() {
	if b.memo.Show(time.Now()) {
		C.NeruShowOverlayWindow(b.window)
	}
}

// Hide conceals the badge window.
func (b *Badge[K]) Hide() {
	if b.memo.Hide() {
		C.NeruHideOverlayWindow(b.window)
	}
}

// Clear removes the badge from its window.
func (b *Badge[K]) Clear() {
	if b.memo.Clear() {
		C.NeruClearOverlay(b.window)
	}
}

// ResizeToActiveScreen only forces the next draw, since a display change can
// map the same Quartz point to another Cocoa frame. Draw sizes and places the
// small window itself.
func (b *Badge[K]) ResizeToActiveScreen() {
	b.memo.Invalidate()
}

// SetSharingType sets the window sharing type for screen sharing visibility.
func (b *Badge[K]) SetSharingType(hide bool) {
	sharingType := C.int(nsWindowSharingReadOnly)
	if hide {
		sharingType = C.int(nsWindowSharingNone)
	}

	C.NeruSetOverlaySharingType(b.window, sharingType)
}

// Destroy releases the badge window resources.
func (b *Badge[K]) Destroy() {
	b.FreeCaches()

	if b.window != nil {
		C.NeruDestroyOverlayWindow(b.window)
		b.window = nil
	}
}

// FreeCaches frees the style and label caches and forces the next draw. It
// holds drawMu so no in-flight draw sees freed C pointers.
func (b *Badge[K]) FreeCaches() {
	b.drawMu.Lock()
	defer b.drawMu.Unlock()

	b.styles.Free()
	b.styleKey = ""
	b.labels.Free()
	b.memo.Invalidate()
}

// Draw draws label at posX and posY, absolute Quartz coordinates with offsets
// applied. The native side clamps the badge to one display. It skips a draw
// whose key matches the last one. colors runs only when the cached colors
// are missing or styleKey changed.
func (b *Badge[K]) Draw(
	key K,
	posX, posY int,
	label, styleKey string,
	sizes BadgeSizes,
	colors func() BadgeColors,
) {
	b.drawMu.Lock()
	defer b.drawMu.Unlock()

	unchanged, epoch := b.memo.BeginDraw(key)
	if unchanged {
		return
	}

	if styleKey != b.styleKey {
		b.styles.Free()
		b.styleKey = styleKey
	}

	cLabel := (*C.char)(b.labels.Get(label))

	cached := b.styles.Get(func(cached *CachedStyle) {
		resolved := colors()
		cached.FontFamily = unsafe.Pointer(C.CString(resolved.FontFamily))
		cached.BgColor = unsafe.Pointer(C.CString(resolved.Background))
		cached.TextColor = unsafe.Pointer(C.CString(resolved.Text))
		// A badge has no matching, so reuse the text color.
		cached.MatchedTextColor = unsafe.Pointer(C.CString(resolved.Text))
		cached.BorderColor = unsafe.Pointer(C.CString(resolved.Border))
	})

	style := C.HintStyle{
		fontSize:         C.int(sizes.FontSize),
		fontFamily:       (*C.char)(cached.FontFamily),
		backgroundColor:  (*C.char)(cached.BgColor),
		textColor:        (*C.char)(cached.TextColor),
		matchedTextColor: (*C.char)(cached.MatchedTextColor),
		borderColor:      (*C.char)(cached.BorderColor),
		borderRadius:     C.int(sizes.BorderRadius),
		borderWidth:      C.int(sizes.BorderWidth),
		paddingX:         C.int(sizes.PaddingX),
		paddingY:         C.int(sizes.PaddingY),
		showArrow:        0,
		forceFlush:       1, // Flush now, or the first show flashes an empty badge.
	}

	// Must not wait on the main queue. A mode exit waits for this draw while
	// holding the mode handler's lock.
	C.NeruShowHintIndicator(b.window, C.double(posX), C.double(posY), cLabel, style)

	b.memo.EndDraw(key, epoch)
}
