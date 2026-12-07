//go:build linux

package linux

import (
	"image"
	"time"
)

var globalWlrootsModifierDispatcher = newWlrootsModifierDispatcher(waylandModifierEvent)

// WaylandMoveCursorToPoint moves the pointer to an absolute position. These
// entry points dispatch to zwlr_virtual_pointer or libei in
// system_wayland_input.go.
func WaylandMoveCursorToPoint(point image.Point) error {
	return waylandMoveCursorToPoint(point)
}

// WaylandCursorPosition returns the cached cursor position.
func WaylandCursorPosition() (image.Point, error) {
	return waylandCursorPosition()
}

// WaylandClick presses and releases button at point.
func WaylandClick(point image.Point, button int) error {
	return waylandClick(point, button)
}

// WaylandButtonEvent presses or releases a button at the given position.
func WaylandButtonEvent(point image.Point, button int, pressed bool) error {
	return waylandButtonEvent(point, button, pressed)
}

// WaylandButtonRelease releases a button at the current cursor position.
func WaylandButtonRelease(button int) error {
	return waylandButtonRelease(button)
}

// WaylandScrollContinuous sends one scroll step of any distance, in
// WlrootsScrollBatch's delta units. The compositor delivers it at once, which
// smooth scroll needs.
func WaylandScrollContinuous(axis int, delta float64) error {
	return waylandScrollContinuous(axis, delta)
}

// WlrootsScrollBatch sends several scroll events in one flush. deltas and
// discretes must be the same length. Without a virtual pointer (KDE, GNOME,
// COSMIC) it emits one libei wheel click per discretes entry.
func WlrootsScrollBatch(axis int, deltas, discretes []int) error {
	return waylandScrollBatch(axis, deltas, discretes)
}

// WaylandModifierEvent presses or releases a modifier key.
func WaylandModifierEvent(modifier string, isDown bool) error {
	return globalWlrootsModifierDispatcher.event(modifier, isDown)
}

// WaylandSyncModifiers waits until the compositor has handled the modifier
// events sent so far and reports whether it answered within timeout. It orders
// a virtual keyboard modifier before a uinput scroll. On false the caller
// waits a fixed period. Not used on KDE, since libei has no sync request.
func WaylandSyncModifiers(timeout time.Duration) bool {
	return wlrootsSync(timeout)
}

// ModifierReportMark is the compositor's count of modifier bits turned on
// before a pointer action pressed its modifiers.
type ModifierReportMark struct {
	risen uint32
	ok    bool
}

// WaylandMarkModifierReports records the count for WaylandAwaitModifierReports.
// Only libei needs it. On wlroots modifiers and pointer events share one
// connection and stay in order.
func WaylandMarkModifierReports() ModifierReportMark {
	hasVirtualPointer, err := wlrootsHasVirtualPointer()
	if err == nil && hasVirtualPointer {
		return ModifierReportMark{}
	}

	risen, ok := libeiModifiersRisen()

	return ModifierReportMark{risen: risen, ok: ok}
}

// WaylandAwaitModifierReports waits briefly until the compositor reports count
// modifiers pressed after mark. libei doesn't order keyboard and pointer
// devices, and Mutter delivers the click first (#1912).
func WaylandAwaitModifierReports(mark ModifierReportMark, count int) {
	if !mark.ok || count <= 0 {
		return
	}

	libeiAwaitModifiersRisen(mark.risen, uint32(count))
}

// WaylandFocusedAppID returns the focused toplevel's app_id, which keys per-app
// config. wlroots and KWin use wlr-foreign-toplevel-management, cosmic-comp
// uses ext-foreign-toplevel-list and zcosmic_toplevel_info_v1. false on GNOME,
// with nothing focused, or without CGO.
func WaylandFocusedAppID() (string, bool) {
	return wlrootsFocusedAppID()
}

// WaylandFocusedAppIdentity returns the focused toplevel's app_id and title,
// read under one lock. false when nothing is focused.
func WaylandFocusedAppIdentity() (string, string, bool) {
	return wlrootsFocusedAppIdentity()
}

// WaylandFocusedWindowGeometry returns the focused toplevel's global bounds in
// logical pixels on cosmic-comp, CodeNotSupported elsewhere. found=false with
// nil error means nothing focused or no position yet.
func WaylandFocusedWindowGeometry() (image.Rectangle, bool, error) {
	return wlrootsFocusedWindowGeometry()
}
