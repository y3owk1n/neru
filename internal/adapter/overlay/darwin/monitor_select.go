//go:build darwin

package darwin

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#include "../../platform/darwin/overlay.h"
#include <stdlib.h>
*/
import "C"

import (
	"unsafe"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
)

var _ manager.MonitorSelector = (*Manager)(nil)

// DrawMonitorSelect draws one labeled panel per monitor. Callers hold the
// handler lock, so the C side copies its inputs and draws with dispatch_async.
// On the main thread it draws inline, since shutdown runs there after the
// Cocoa loop stops.
func (m *Manager) DrawMonitorSelect(
	targets []manager.MonitorSelectTarget,
	style manager.MonitorSelectStyle,
) error {
	if len(targets) == 0 {
		C.NeruHideMonitorSelectPanels()

		return nil
	}

	cTargets := make([]C.MonitorSelectTargetData, len(targets))
	for idx, target := range targets {
		// Fit text per monitor. Scale is 1 since points are pixels here.
		// Measuring calls CoreText directly and never touches the main queue,
		// which matters with the handler lock held.
		fitted := style.FittedTo(target, 1)

		// The same layout as Linux and Windows, within the monitor's panel.
		panel, labelRect, subtitleRect, radius := manager.LayoutMonitorSelectPanel(
			target.Bounds.Sub(target.Bounds.Min),
			target.Label,
			target.Subtitle,
			fitted,
			1,
		)

		cTargets[idx] = C.MonitorSelectTargetData{
			fontSize:         C.int(fitted.FontSize),
			subtitleFontSize: C.int(fitted.SubtitleFontSize),
			x:                C.int(target.Bounds.Min.X),
			y:                C.int(target.Bounds.Min.Y),
			width:            C.int(target.Bounds.Dx()),
			height:           C.int(target.Bounds.Dy()),
			label:            C.CString(target.Label),
			subtitle:         C.CString(target.Subtitle),
			isSelected:       C.int(boolToInt(target.Selected)),
			matchedPrefixLen: C.int(target.MatchedPrefixLen),
			panel:            cRect(panel),
			labelRect:        cRect(labelRect),
			subtitleRect:     cRect(subtitleRect),
			radius:           C.double(radius),
		}
	}

	cStyle := C.MonitorSelectStyle{
		fontFamily:         cStringOrNil(style.FontFamily),
		subtitleFontFamily: cStringOrNil(style.SubtitleFontFamily),
		borderWidth:        C.int(style.BorderWidth),
		backgroundColor:    cStringOrNil(style.BackgroundColor),
		textColor:          cStringOrNil(style.TextColor),
		matchedTextColor:   cStringOrNil(style.MatchedTextColor),
		borderColor:        cStringOrNil(style.BorderColor),
		backdropColor:      cStringOrNil(style.BackdropColor),
		subtitleTextColor:  cStringOrNil(style.SubtitleTextColor),
		hideInScreenShare:  C.int(boolToInt(style.HideInScreenShare)),
	}

	C.NeruShowMonitorSelectPanels(&cTargets[0], C.int(len(cTargets)), cStyle)

	for idx := range cTargets {
		C.free(unsafe.Pointer(cTargets[idx].label))
		C.free(unsafe.Pointer(cTargets[idx].subtitle))
	}
	freeMonitorSelectStyle(cStyle)

	return nil
}

// HideMonitorSelect removes the monitor select panels.
func (m *Manager) HideMonitorSelect() {
	C.NeruHideMonitorSelectPanels()
}

func cStringOrNil(s string) *C.char {
	if s == "" {
		return nil
	}

	return C.CString(s)
}

func freeMonitorSelectStyle(styl C.MonitorSelectStyle) {
	for _, ptr := range []*C.char{
		styl.fontFamily,
		styl.subtitleFontFamily,
		styl.backgroundColor,
		styl.textColor,
		styl.matchedTextColor,
		styl.borderColor,
		styl.backdropColor,
		styl.subtitleTextColor,
	} {
		if ptr != nil {
			C.free(unsafe.Pointer(ptr))
		}
	}
}
