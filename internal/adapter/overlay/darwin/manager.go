//go:build darwin

package darwin

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#include "../../platform/darwin/overlay.h"
#include <stdlib.h>
*/
import "C"

import (
	"image"
	"sync"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/virtualpointer"
	_ "github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin" // links the Objective-C behind overlay.h (ADR 0009)
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

const (
	// NSWindowSharingNone hides the window from screen sharing.
	NSWindowSharingNone = 0
	// NSWindowSharingReadOnly shows the window in screen sharing.
	NSWindowSharingReadOnly = 1
)

func boolToInt(v bool) int {
	if v {
		return 1
	}

	return 0
}

// Manager manages multiple overlay windows.
type Manager struct {
	manager.Base

	window C.OverlayWindow
	logger *zap.Logger

	// shareMu protects hideInScreenShare and the window handles SetSharingType
	// uses. The screen share callback runs on a separate goroutine
	// (state.AppState uses `go callback(...)`), so Destroy takes it too to
	// avoid a use after free. Separate from Base's mutex. SetSharingType only
	// makes dispatch_async calls, so a holder never waits on the main thread.
	// Destroy makes sync calls, so it must run on the main thread.
	shareMu           sync.RWMutex
	hideInScreenShare bool
}

var (
	instance *Manager
	once     sync.Once
)

// Init initializes the singleton overlay manager with a new overlay window.
func Init(logger *zap.Logger) *Manager {
	once.Do(func() {
		window := C.NeruCreateOverlayWindow()
		C.NeruSetOverlayKeyTimed(window)
		instance = &Manager{
			Base:   manager.NewBase(logger),
			window: window,
			logger: logger,
		}
	})

	return instance
}

// WindowPtr returns the window pointer.
func (m *Manager) WindowPtr() unsafe.Pointer {
	return unsafe.Pointer(m.window)
}

var _ manager.HeadlessReporter = (*Manager)(nil)

// Headless reports whether the overlay window failed to be created.
func (m *Manager) Headless() bool {
	return m == nil || m.window == nil
}

// BuildComponents builds the render components on this manager's window and
// applies the current screen share setting to the virtual pointer, which has
// a separate window.
func (m *Manager) BuildComponents(
	cfg *config.Config,
	theme config.ThemeProvider,
) (manager.Components, error) {
	if m == nil {
		return manager.Components{}, nil
	}

	built, err := m.Base.BuildComponents(manager.ComponentSpec{
		Config:   cfg,
		Theme:    theme,
		Logger:   m.logger,
		Window:   m.WindowPtr(),
		Headless: m.Headless(),
	})
	if err != nil {
		return manager.Components{}, err
	}

	m.UseVirtualPointerOverlay(built.VirtualPointer)

	return built, nil
}

// WaylandKeyboardChannel returns nil for macOS (not applicable).
func (m *Manager) WaylandKeyboardChannel() <-chan manager.TypedKey {
	return nil
}

// Logger returns the logger.
func (m *Manager) Logger() *zap.Logger {
	return m.logger
}

// OverlayCapabilities reports current darwin overlay support.
func (m *Manager) OverlayCapabilities() ports.FeatureCapability {
	if m.Headless() {
		return ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: "the overlay window could not be created",
		}
	}

	return ports.FeatureCapability{
		Status: ports.FeatureStatusSupported,
		Detail: "native darwin overlays are available",
	}
}

// Show shows the overlay window.
func (m *Manager) Show() {
	C.NeruShowOverlayWindow(m.window)
}

// Hide hides the overlay window.
func (m *Manager) Hide() {
	C.NeruHideOverlayWindow(m.window)

	if m.ModeIndicatorOverlay() != nil {
		m.ModeIndicatorOverlay().Hide()
	}

	if m.StickyModifiersOverlay() != nil {
		m.StickyModifiersOverlay().Hide()
	}

	if m.RecursiveGridOverlay() != nil {
		m.RecursiveGridOverlay().Hide()
	}

	if m.BisectOverlay() != nil {
		m.BisectOverlay().Hide()
	}
}

// Clear clears the overlay window.
func (m *Manager) Clear() {
	C.NeruClearOverlay(m.window)
	if m.GridOverlay() != nil {
		m.GridOverlay().Clear()
	}
	if m.HintOverlay() != nil {
		m.HintOverlay().Clear()
	}

	if m.ModeIndicatorOverlay() != nil {
		m.ModeIndicatorOverlay().Clear()
	}

	if m.StickyModifiersOverlay() != nil {
		m.StickyModifiersOverlay().Clear()
	}

	if m.RecursiveGridOverlay() != nil {
		m.RecursiveGridOverlay().Clear()
	}

	if m.BisectOverlay() != nil {
		m.BisectOverlay().Clear()
	}

	C.NeruClearVim(m.window)
}

// ClearCache is a no-op on Darwin. Each overlay has a separate NSWindow and
// keeps no cache across modes.
func (m *Manager) ClearCache() {}

// ResizeToActiveScreen resizes the overlay window to the active screen.
func (m *Manager) ResizeToActiveScreen() {
	C.NeruResizeOverlayToActiveScreen(m.window)

	if m.ModeIndicatorOverlay() != nil {
		m.ModeIndicatorOverlay().ResizeToActiveScreen()
	}

	if m.StickyModifiersOverlay() != nil {
		m.StickyModifiersOverlay().ResizeToActiveScreen()
	}
}

// SetKeyboardCaptureEnabled is a no-op on Darwin.
func (m *Manager) SetKeyboardCaptureEnabled(_ bool) {}

// SetActiveScreen is a no-op on Darwin. The overlay window sits at the
// screen origin, so content is already window local.
func (m *Manager) SetActiveScreen(_ image.Rectangle) {}

// Destroy releases the overlay window and every render overlay. It holds
// shareMu so a running SetSharingType can't overlap it.
//
// Call it on the main thread. Both callers do: App.Cleanup (after the Cocoa
// loop stops in cmd/neru/daemon_host_darwin.go) and the startup unwind. Off
// it, the native release is a dispatch_sync held under shareMu.
func (m *Manager) Destroy() {
	m.shareMu.Lock()
	defer m.shareMu.Unlock()

	// Overlays on the shared window get Cleanup, since Destroy would free
	// that window twice.
	if m.HintOverlay() != nil {
		m.HintOverlay().Cleanup()
		m.UseHintOverlay(nil)
	}
	if m.GridOverlay() != nil {
		m.GridOverlay().Cleanup()
		m.UseGridOverlay(nil)
	}
	if m.RecursiveGridOverlay() != nil {
		m.RecursiveGridOverlay().Cleanup()
		m.UseRecursiveGridOverlay(nil)
	}
	if m.BisectOverlay() != nil {
		m.BisectOverlay().Cleanup()
		m.UseBisectOverlay(nil)
	}

	// Separate window, so Destroy.
	if m.ModeIndicatorOverlay() != nil {
		m.ModeIndicatorOverlay().Destroy()
		m.UseModeIndicatorOverlay(nil)
	}

	// Separate window, so Destroy.
	if m.StickyModifiersOverlay() != nil {
		m.StickyModifiersOverlay().Destroy()
		m.UseStickyModifiersOverlay(nil)
	}

	// Separate window too. Use Base's setter, since ours takes shareMu.
	if m.VirtualPointerOverlay() != nil {
		m.VirtualPointerOverlay().Destroy()
		m.Base.UseVirtualPointerOverlay(nil)
	}

	// Clear the handle first so a second Destroy can't release it twice.
	window := m.window
	m.window = nil

	if window != nil {
		C.NeruDestroyOverlayWindow(window)
	}
}

// UseVirtualPointerOverlay overrides Base to also apply the screen share
// setting to the virtual pointer.
func (m *Manager) UseVirtualPointerOverlay(overlay *virtualpointer.Overlay) {
	m.Base.UseVirtualPointerOverlay(overlay)

	m.shareMu.RLock()
	hideInScreenShare := m.hideInScreenShare
	m.shareMu.RUnlock()

	if overlay != nil && hideInScreenShare {
		overlay.SetSharingType(true)
	}
}

// DrawHintsWithStyle draws hints. CodeNotSupported for an undrawable placement
// (#1333) passes through unwrapped so the caller can degrade.
func (m *Manager) DrawHintsWithStyle(hs []*hints.Hint, style hints.StyleMode) error {
	if m.HintOverlay() == nil {
		return nil
	}
	drawHintsErr := m.HintOverlay().DrawHintsWithStyle(hs, style)
	if drawHintsErr != nil {
		if derrors.IsNotSupported(drawHintsErr) {
			return drawHintsErr
		}

		return derrors.Wrap(
			drawHintsErr,
			derrors.CodeOverlayFailed,
			"failed to draw hints with style",
		)
	}

	return nil
}

// DrawHintSearchInput draws the hint search input.
func (m *Manager) DrawHintSearchInput(
	query string,
	resultCount int,
	frame hints.SearchInputFrame,
	style hints.SearchInputStyle,
) error {
	if m.HintOverlay() == nil {
		return nil
	}

	err := m.HintOverlay().DrawSearchInput(query, resultCount, frame, style)
	if err != nil {
		return derrors.Wrap(err, derrors.CodeOverlayFailed, "failed to draw hint search input")
	}

	return nil
}

// HideHintSearchInput hides the hints search input.
func (m *Manager) HideHintSearchInput() {
	if m.HintOverlay() == nil {
		return
	}

	m.HintOverlay().HideSearchInput()
}

// DrawModeIndicator draws the mode indicator.
func (m *Manager) DrawModeIndicator(xCoordinate, yCoordinate int) {
	if m.ModeIndicatorOverlay() == nil {
		return
	}

	mode := m.Mode()
	if mode == manager.ModeIdle {
		return
	}

	m.ModeIndicatorOverlay().DrawModeIndicator(string(mode), xCoordinate, yCoordinate)
}

// DrawStickyModifiersIndicator draws the sticky modifiers indicator.
func (m *Manager) DrawStickyModifiersIndicator(xCoordinate, yCoordinate int, symbols string) {
	if m.StickyModifiersOverlay() == nil {
		return
	}

	mode := m.Mode()
	if mode == manager.ModeIdle {
		return
	}

	m.StickyModifiersOverlay().Draw(xCoordinate, yCoordinate, symbols)
}

// DrawVirtualPointer draws the virtual pointer.
func (m *Manager) DrawVirtualPointer(xCoordinate, yCoordinate, size int, fillColor string) {
	if m.VirtualPointerOverlay() == nil {
		return
	}

	m.VirtualPointerOverlay().Draw(xCoordinate, yCoordinate, size, fillColor)
}

// DrawMouseActionIndicator draws a mouse action indicator in a
// separate window.
func (m *Manager) DrawMouseActionIndicator(
	point image.Point,
	style ports.MouseActionIndicatorStyle,
) {
	m.shareMu.RLock()
	hideInScreenShare := m.hideInScreenShare
	m.shareMu.RUnlock()

	backgroundColor := C.CString(style.BackgroundColor)
	borderColor := C.CString(style.BorderColor)
	shape := C.CString(style.Shape)
	easing := C.CString(style.Easing)

	defer C.free(unsafe.Pointer(backgroundColor))
	defer C.free(unsafe.Pointer(borderColor))
	defer C.free(unsafe.Pointer(shape))
	defer C.free(unsafe.Pointer(easing))

	C.NeruShowMouseActionIndicator(
		C.CGPoint{x: C.double(point.X), y: C.double(point.Y)},
		C.MouseActionIndicatorStyle{
			size:              C.int(style.Size),
			borderWidth:       C.int(style.BorderWidth),
			backgroundColor:   backgroundColor,
			borderColor:       borderColor,
			shape:             shape,
			durationMS:        C.int(style.DurationMS),
			startScale:        C.double(style.StartScale),
			endScale:          C.double(style.EndScale),
			startOpacity:      C.double(style.StartOpacity),
			endOpacity:        C.double(style.EndOpacity),
			easing:            easing,
			hideInScreenShare: C.int(boolToInt(style.HideInScreenShare || hideInScreenShare)),
		},
	)
}

// DrawGrid draws the grid.
func (m *Manager) DrawGrid(g *domainGrid.Grid, input string, style grid.Style) error {
	if m.GridOverlay() == nil {
		return nil
	}
	drawGridErr := m.GridOverlay().DrawGrid(g, input, style)
	if drawGridErr != nil {
		return derrors.Wrap(drawGridErr, derrors.CodeOverlayFailed, "failed to draw grid")
	}

	return nil
}

// DrawRecursiveGrid draws the recursive grid.
func (m *Manager) DrawRecursiveGrid(
	bounds image.Rectangle,
	depth int,
	keys string,
	dims domain.GridDimensions,
	nextKeys string,
	nextDims domain.GridDimensions,
	style recursivegrid.Style,
	virtualPointer recursivegrid.VirtualPointerState,
) error {
	if m.RecursiveGridOverlay() == nil {
		return nil
	}
	drawRecursiveGridErr := m.RecursiveGridOverlay().DrawRecursiveGrid(
		bounds,
		depth,
		keys,
		dims,
		nextKeys,
		nextDims,
		style,
		virtualPointer,
	)
	if drawRecursiveGridErr != nil {
		return derrors.Wrap(
			drawRecursiveGridErr,
			derrors.CodeOverlayFailed,
			"failed to draw recursive-grid",
		)
	}

	return nil
}

// DrawBisect draws the bisect region on a dedicated region grid component, so
// its transition starts from its last bounds and uses [bisect.animation].
func (m *Manager) DrawBisect(
	bounds image.Rectangle,
	depth int,
	keys string,
	style recursivegrid.Style,
	virtualPointer recursivegrid.VirtualPointerState,
) error {
	if m.BisectOverlay() == nil {
		return nil
	}

	drawErr := m.BisectOverlay().DrawRecursiveGrid(
		bounds,
		depth,
		keys,
		bisectDimensions(),
		"",
		domain.GridDimensions{},
		style,
		virtualPointer,
	)
	if drawErr != nil {
		return derrors.Wrap(drawErr, derrors.CodeOverlayFailed, "failed to draw bisect")
	}

	return nil
}

// bisectDimensions is a bisect region's shape, four quadrants.
func bisectDimensions() domain.GridDimensions {
	return domain.GridDimensions{Rows: 2, Cols: 2} //nolint:mnd // four quadrants
}

// UpdateGridMatches highlights cells matching prefix.
func (m *Manager) UpdateGridMatches(prefix string) {
	if m.GridOverlay() == nil {
		return
	}
	m.GridOverlay().UpdateMatches(prefix)
}

// ShowSubgrid shows the subgrid for cell and places the virtual pointer. The
// pointer is a window layer here, so placing it costs no redraw (#1492).
func (m *Manager) ShowSubgrid(
	cell *domainGrid.Cell,
	style grid.Style,
	virtualPointer recursivegrid.VirtualPointerState,
) {
	if m.GridOverlay() == nil {
		return
	}
	m.GridOverlay().ShowSubgrid(cell, style)
	m.ApplyGridPointer(manager.ModeGrid, virtualPointer)
}

// SetHideUnmatched sets whether unmatched cells are hidden.
func (m *Manager) SetHideUnmatched(hide bool) {
	if m.GridOverlay() == nil {
		return
	}
	m.GridOverlay().SetHideUnmatched(hide)
}

// Flush is a no-op on macOS. Indicators have separate windows positioned on
// each draw.
func (m *Manager) Flush() {}

// SetSharingType hides every overlay window from screen sharing when hide is
// true (NSWindowSharingNone), else shows it (NSWindowSharingReadOnly). The C
// call is async, so holding shareMu across it is safe.
func (m *Manager) SetSharingType(hide bool) {
	m.shareMu.Lock()
	defer m.shareMu.Unlock()

	m.hideInScreenShare = hide

	sharingType := C.int(NSWindowSharingReadOnly)
	if hide {
		sharingType = C.int(NSWindowSharingNone)
	}

	C.NeruSetOverlaySharingType(m.window, sharingType)

	// Render overlays with separate windows.
	if m.GridOverlay() != nil {
		m.GridOverlay().SetSharingType(hide)
	}
	if m.RecursiveGridOverlay() != nil {
		m.RecursiveGridOverlay().SetSharingType(hide)
	}
	if m.BisectOverlay() != nil {
		m.BisectOverlay().SetSharingType(hide)
	}
	if m.ModeIndicatorOverlay() != nil {
		m.ModeIndicatorOverlay().SetSharingType(hide)
	}

	if m.StickyModifiersOverlay() != nil {
		m.StickyModifiersOverlay().SetSharingType(hide)
	}

	if m.VirtualPointerOverlay() != nil {
		m.VirtualPointerOverlay().SetSharingType(hide)
	}

	if m.logger != nil {
		m.logger.Debug("Overlay screen share visibility toggled",
			zap.Bool("hidden", hide))
	}
}

var _ manager.VimDrawer = (*Manager)(nil)

// DrawVim draws the vim surface on the shared window. The bridge copies the C
// strings and rects before hopping to the main thread, so they're freed on
// return.
func (m *Manager) DrawVim(scene manager.VimScene, style manager.VimStyle) error {
	if m.window == nil {
		return derrors.New(derrors.CodeNotSupported, "vim overlay has no window")
	}

	var strs []*C.char

	cstr := func(s string) *C.char {
		str := C.CString(s)
		strs = append(strs, str)

		return str
	}

	defer func() {
		for _, s := range strs {
			C.free(unsafe.Pointer(s))
		}
	}()

	selection, freeSelection := cRects(scene.Selection)
	defer freeSelection()

	matches, freeMatches := cRects(scene.Matches)
	defer freeMatches()

	labelBounds := make([]image.Rectangle, len(scene.Labels))
	labelTexts := make([]*C.char, len(scene.Labels))

	for index, label := range scene.Labels {
		labelBounds[index] = label.Bounds
		labelTexts[index] = C.CString(label.Text)
	}

	defer func() {
		for _, s := range labelTexts {
			C.free(unsafe.Pointer(s))
		}
	}()

	bounds, freeBounds := cRects(labelBounds)
	defer freeBounds()

	var labels **C.char
	if len(labelTexts) > 0 {
		labels = (**C.char)(
			C.malloc(C.size_t(len(labelTexts)) * C.size_t(unsafe.Sizeof(labelTexts[0]))),
		)
		defer C.free(unsafe.Pointer(labels))
		copy(unsafe.Slice(labels, len(labelTexts)), labelTexts)
	}

	C.NeruDrawVim(m.window, C.VimScene{
		region:         cRect(scene.Region),
		cursor:         cRect(scene.Cursor),
		pending:        C.int(boolToInt(scene.Pending)),
		selection:      selection,
		selectionCount: C.int(len(scene.Selection)),
		matches:        matches,
		matchCount:     C.int(len(scene.Matches)),
		currentMatch:   C.int(scene.Current),
		container:      cRect(scene.Container),
		block:          cRect(scene.Block),
		mode:           cstr(scene.Mode),
		modeKind:       C.int(scene.ModeKind),
		status:         cstr(scene.Status),
		statusRight:    cstr(scene.StatusRight),
		statusTyped:    C.int(boolToInt(scene.StatusTyped)),
		lensBefore:     cstr(scene.Lens[0]),
		lensAt:         cstr(scene.Lens[1]),
		lensAfter:      cstr(scene.Lens[2]),
		labels:         labels,
		labelBounds:    bounds,
		labelCount:     C.int(len(scene.Labels)),
		notice:         cstr(scene.Notice),
	}, C.VimStyle{
		fontSize:              C.int(style.FontSize),
		fontFamily:            cstr(style.FontFamily),
		cursorColor:           cstr(style.CursorColor),
		selectionColor:        cstr(style.SelectionColor),
		matchColor:            cstr(style.MatchColor),
		containerColor:        cstr(style.ContainerColor),
		statusBackgroundColor: cstr(style.StatusBackgroundColor),
		statusTextColor:       cstr(style.StatusTextColor),
		badgeFontSize:         C.int(style.Badge.FontSize),
		badgeFontFamily:       cstr(style.Badge.FontFamily),
		badgeBackground:       cstr(style.Badge.Background),
		badgeText:             cstr(style.Badge.Text),
		badgeBorder:           cstr(style.Badge.Border),
		badgeBorderWidth:      C.int(style.Badge.BorderWidth),
		badgePaddingX:         C.int(style.Badge.PaddingX),
		badgePaddingY:         C.int(style.Badge.PaddingY),
		badgeBorderRadius:     C.int(style.Badge.BorderRadius),
		modeColor:             cstr(style.ModeColor),
		visualModeColor:       cstr(style.VisualModeColor),
		onModeColor:           cstr(style.OnModeColor),
	})

	return nil
}

func cRect(r image.Rectangle) C.CGRect {
	return C.CGRect{
		origin: C.CGPoint{x: C.double(r.Min.X), y: C.double(r.Min.Y)},
		size:   C.CGSize{width: C.double(r.Dx()), height: C.double(r.Dy())},
	}
}

// cRects copies rects into C memory the caller frees with the returned func.
func cRects(rects []image.Rectangle) (*C.CGRect, func()) {
	if len(rects) == 0 {
		return nil, func() {}
	}

	ptr := (*C.CGRect)(C.malloc(C.size_t(len(rects)) * C.size_t(unsafe.Sizeof(C.CGRect{}))))
	out := unsafe.Slice(ptr, len(rects))

	for index, rect := range rects {
		out[index] = cRect(rect)
	}

	return ptr, func() { C.free(unsafe.Pointer(ptr)) }
}
