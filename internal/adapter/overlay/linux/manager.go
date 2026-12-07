//go:build linux

package linux

import (
	"image"
	"math"
	"strings"
	"sync"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/overlay/logonce"
	"github.com/y3owk1n/neru/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/grid"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/modeindicator"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/stickyindicator"
	"github.com/y3owk1n/neru/internal/adapter/platform"
	platformlinux "github.com/y3owk1n/neru/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain"
	domainGrid "github.com/y3owk1n/neru/internal/domain/grid"
	"github.com/y3owk1n/neru/internal/ports"
)

// subgridCellBackground is the fill behind a subgrid cell.
const subgridCellBackground uint32 = 0x10000000

const (
	subgridFontScale   = 0.7
	keyboardChanBuffer = 64
	halfDivisor        = 2
	paddingMultiplier  = 2
	// hintAutoRadiusMax caps the auto (border_radius = -1) hint badge radius,
	// matching macOS's MIN(height/2, 6).
	hintAutoRadiusMax = 6
	// hintBoundaryAutoRadiusMax caps the auto boundary_highlight radius so big
	// boxes don't turn into ovals. Matches macOS's 4.0 and Windows'
	// winAutoRadiusBoundaryCap.
	hintBoundaryAutoRadiusMax = 4
	// searchInputAutoRadiusMax caps the auto search_input_ui radius, matching
	// macOS's MIN(height/2, 8).
	searchInputAutoRadiusMax = 8
)

// badgeOutcome is the result of drawing an indicator badge.
type badgeOutcome int

const (
	// badgeNotShown means no surface yet, such as a hidden overlay. The next
	// draw retries.
	badgeNotShown badgeOutcome = iota
	badgeShown
	// badgeUnsupported means the backend can't give a badge a surface.
	badgeUnsupported
)

// Badge slots per indicator. Each slot is a Wayland subsurface or X11 window,
// so a badge moves and hides without touching the overlay under it.
const (
	modeIndicatorBadgeSlot = 0
	stickyBadgeSlot        = 1
)

type linuxOverlayBackend string

const (
	linuxOverlayBackendUnknown        linuxOverlayBackend = "unknown"
	linuxOverlayBackendX11            linuxOverlayBackend = "x11"
	linuxOverlayBackendWaylandWlroots linuxOverlayBackend = "wayland-wlroots"
)

// Manager manages overlay rendering on Linux.
type Manager struct {
	manager.Base

	logger *zap.Logger

	// placementRefusal warns once per refused hint placement.
	placementRefusal logonce.Latch

	// renderMu serializes backend rendering. Cairo, X11 and Wayland calls
	// aren't thread safe.
	renderMu sync.Mutex

	// vimScene and vimStyle are the last vim frame. vimSpin runs the notice
	// spinner. renderMu protects all three.
	vimSpin  *manager.VimSpin
	vimScene manager.VimScene
	vimStyle manager.VimStyle

	backend linuxOverlayBackend
	x11     *x11Overlay
	wlroots *wlrootsOverlay

	// The mouse action indicator gets a lazily created window, since it fires
	// after the mode overlay hides. indicatorMu serializes creation and
	// dispatch. indicatorRenderMu is its render lock, separate from renderMu
	// because it has its own X11 or Wayland connection.
	indicatorMu       sync.Mutex
	indicatorRenderMu sync.Mutex
	x11Indicator      *x11Overlay
	wlrootsIndicator  *wlrootsOverlay

	keyboardCaptureEnabled bool

	// Where the indicator badges are, so a capture can leave them out. Each is
	// a separate surface (see modeIndicatorBadgeSlot).
	stickyBadgeRect    image.Rectangle
	stickyBadgeVisible bool

	modeIndicatorBadgeRect    image.Rectangle
	modeIndicatorBadgeVisible bool

	// badgeRefusal warns once when the backend has no badge surface.
	badgeRefusal logonce.Latch

	// searchBadgeRect is where the search badge was last painted, empty when
	// none is up. It's on the shared surface, so hiding it needs the rect.
	searchBadgeRect image.Rectangle
}

var (
	linuxManager      *Manager
	linuxManagerOnce  sync.Once
	wlrootsKeyboardCh chan string
)

// NewOverlayManager creates a new overlay Manager.
func NewOverlayManager(logger *zap.Logger) *Manager {
	instance := &Manager{
		Base:                   manager.NewBase(logger),
		logger:                 logger,
		backend:                detectLinuxOverlayBackend(),
		keyboardCaptureEnabled: true,
	}

	switch instance.backend {
	case linuxOverlayBackendX11:
		instance.x11 = newX11Overlay(logger)
		if instance.x11 != nil {
			instance.x11.setRenderMu(&instance.renderMu)
			warnXwaylandScaleMismatch(logger, instance.x11.Scale())
		}
	case linuxOverlayBackendWaylandWlroots:
		instance.wlroots = newWlrootsOverlay(logger)

		// The keyboard poller shares renderMu for wl_display access. Call
		// setRenderMu before startPoller.
		if instance.wlroots != nil {
			instance.wlroots.setRenderMu(&instance.renderMu)
			instance.wlroots.startPoller()
		}
	case linuxOverlayBackendUnknown:
		return nil
	}

	if instance.x11 != nil || instance.wlroots != nil {
		platformlinux.SetOwnWindowsHider(instance.hideForCapture)
		platformlinux.SetOwnWindowsDrawnOn(instance.drawnOn)
	}

	return instance
}

// Get returns the global overlay Manager.
func Get() *Manager {
	return linuxManager
}

// Init initializes the global overlay Manager.
func Init(logger *zap.Logger) *Manager {
	linuxManagerOnce.Do(func() {
		linuxManager = NewOverlayManager(logger)
	})

	return linuxManager
}

// WaylandKeyboardChannel returns the keyboard input channel.
func (m *Manager) WaylandKeyboardChannel() <-chan string {
	return wlrootsKeyboardCh
}

// Show displays the overlay.
func (m *Manager) Show() {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.x11 != nil {
		m.x11.Show()
	} else if m.wlroots != nil {
		m.wlroots.Show()
	}
}

// Hide hides the overlay.
func (m *Manager) Hide() {
	m.cancelBackendAnimation()

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	m.stopVimSpinLocked()

	if m.x11 != nil {
		m.x11.Hide()
	} else if m.wlroots != nil {
		m.wlroots.Hide()
	}

	m.forgetBadgesLocked()
}

// SetKeyboardCaptureEnabled controls whether the Wayland overlay requests
// exclusive keyboard focus or remains keyboard-passive.
func (m *Manager) SetKeyboardCaptureEnabled(enabled bool) {
	if m == nil {
		return
	}

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	m.keyboardCaptureEnabled = enabled

	if m.wlroots != nil {
		m.wlroots.setKeyboardCaptureEnabled(enabled)
	}
}

// Clear clears the overlay content.
func (m *Manager) Clear() {
	m.cancelBackendAnimation()

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	m.stopVimSpinLocked()

	if m.x11 != nil {
		m.x11.Clear()
	} else if m.wlroots != nil {
		m.wlroots.Clear()
	}

	// Indicator badges are separate surfaces and stay.
	m.forgetSurfaceRecordsLocked()
}

// ClearCache is a no-op on Linux. The backend keeps no cache across modes.
func (m *Manager) ClearCache() {}

// scaleBadgeFont scales style's font size by scale, so badgeBounds matches
// the scaled draw.
func scaleBadgeFont(style overlayBadgeStyle, scale float64) overlayBadgeStyle {
	scaled := style
	scaled.fontSize = style.fontSize * scale

	return scaled
}

// ResizeToActiveScreen resizes the overlay to the active screen.
func (m *Manager) ResizeToActiveScreen() {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.x11 != nil {
		m.x11.Resize()
	} else if m.wlroots != nil {
		m.wlroots.Resize()
	}
}

// SetActiveScreenOrigin records the active screen's global origin. The Linux
// overlay spans the desktop, so screen-local content is offset by it to land
// on the right monitor.
func (m *Manager) SetActiveScreenOrigin(origin image.Point) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.x11 != nil {
		m.x11.setOriginOffset(origin)
	}

	if m.wlroots != nil {
		m.wlroots.setOriginOffset(origin)
	}
}

// Destroy cleans up the overlay Manager.
func (m *Manager) Destroy() {
	platformlinux.SetOwnWindowsHider(nil)
	platformlinux.SetOwnWindowsDrawnOn(nil)

	// Take the pointers under renderMu but call Destroy outside it. wlroots
	// Destroy waits for the keyboard poller, which takes renderMu.
	m.renderMu.Lock()
	m.stopVimSpinLocked()
	x11 := m.x11
	wlroots := m.wlroots
	m.x11 = nil
	m.wlroots = nil
	m.renderMu.Unlock()

	if x11 != nil {
		x11.Destroy()
	}

	if wlroots != nil {
		wlroots.Destroy()
	}

	// Same for the indicator overlay, whose poller takes indicatorRenderMu.
	m.indicatorMu.Lock()
	x11Indicator := m.x11Indicator
	wlrootsIndicator := m.wlrootsIndicator
	m.x11Indicator = nil
	m.wlrootsIndicator = nil
	m.indicatorMu.Unlock()

	if x11Indicator != nil {
		x11Indicator.Destroy()
	}

	if wlrootsIndicator != nil {
		wlrootsIndicator.Destroy()
	}
}

// WindowPtr returns the raw window pointer.
func (m *Manager) WindowPtr() unsafe.Pointer {
	if m.x11 != nil {
		return m.x11.WindowPtr()
	} else if m.wlroots != nil {
		return m.wlroots.WindowPtr()
	}

	return nil
}

// BuildComponents builds the render components on this manager's surface.
func (m *Manager) BuildComponents(
	cfg *config.Config,
	theme config.ThemeProvider,
) (manager.Components, error) {
	// With no display server the manager is a typed nil.
	if m == nil {
		return manager.Components{}, nil
	}

	return m.Base.BuildComponents(manager.ComponentSpec{
		Config:   cfg,
		Theme:    theme,
		Logger:   m.logger,
		Window:   m.WindowPtr(),
		Headless: m.Headless(),
	})
}

// ConfigureComponents calls Base, then warms badge text widths
// (manager.WarmBadgeTextWidths) so draws don't measure.
func (m *Manager) ConfigureComponents(cfg *config.Config, pointer manager.PointerAppearance) {
	if m == nil {
		return
	}

	m.Base.ConfigureComponents(cfg, pointer)
	manager.WarmBadgeTextWidths(cfg)
}

var _ manager.HeadlessReporter = (*Manager)(nil)

var _ manager.VimDrawer = (*Manager)(nil)

// Headless reports whether no backend surface exists, from no display server,
// a failed init, or a build without cgo.
func (m *Manager) Headless() bool {
	return m == nil || (m.x11 == nil && m.wlroots == nil)
}

// OverlayCapabilities returns the feature capabilities.
func (m *Manager) OverlayCapabilities() ports.FeatureCapability {
	switch m.backend {
	case linuxOverlayBackendX11:
		if m.x11 != nil && m.x11.Healthy() {
			return ports.FeatureCapability{
				Status: ports.FeatureStatusSupported,
				Detail: "native Linux overlays available via X11 + Cairo",
			}
		}

		return ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: "X11 overlay backend failed to initialize",
		}
	case linuxOverlayBackendWaylandWlroots:
		if m.wlroots != nil && m.wlroots.Healthy() {
			return ports.FeatureCapability{
				Status: ports.FeatureStatusSupported,
				Detail: "native Linux overlays available via wlroots layer-shell + Cairo",
			}
		}

		return ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: "wlroots layer-shell overlay backend failed to initialize",
		}
	case linuxOverlayBackendUnknown:
		return ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: "native Linux overlays are not available (no display detected)",
		}
	default:
		return ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: "native Linux overlays are not implemented for this backend",
		}
	}
}

// DrawHintsWithStyle draws hints. An unsupported placement returns
// CodeNotSupported before anything is drawn.
func (m *Manager) DrawHintsWithStyle(hintsSlice []*hints.Hint, style hints.StyleMode) error {
	// Cancel first so a refusal can't leave an animation running.
	attached := m.cancelBackendAnimation()
	if !attached {
		return derrors.New(
			derrors.CodeNotSupported,
			"overlay hints not implemented on linux backend",
		)
	}

	offset, offsetErr := badge.ResolveHintOffset(style.Placement())
	if offsetErr != nil {
		// The handler degrades quietly, so warn here. The placement is a
		// config keyword, safe to log.
		m.placementRefusal.Warn(m.logger, style.Placement(),
			"Hint placement not drawn by the linux overlay",
			zap.String("placement", style.Placement()),
		)

		return offsetErr
	}

	m.placementRefusal.Reset()

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	// A hints draw clears the surface, search badge included. Forget it so
	// the next hide doesn't erase part of the hints.
	m.searchBadgeRect = image.Rectangle{}

	if m.x11 != nil {
		m.x11.DrawHints(hintsSlice, style, offset)

		return nil
	}

	// Check again, Destroy may have run during the cancel (../AGENTS.md).
	if m.wlroots != nil {
		m.wlroots.DrawHints(hintsSlice, style, offset)
	}

	return nil
}

// DrawHintSearchInput paints the search badge over the hints without clearing.
// Display only. The query comes from the handler.
func (m *Manager) DrawHintSearchInput(
	query string,
	resultCount int,
	frame hints.SearchInputFrame,
	style hints.SearchInputStyle,
) error {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	label := badge.SearchLabel(query, resultCount)

	if m.x11 != nil {
		m.searchBadgeRect = m.x11.DrawHintSearchInput(label, frame, style)
	} else if m.wlroots != nil {
		m.searchBadgeRect = m.wlroots.DrawHintSearchInput(label, frame, style)
	}

	// Empty means nothing was painted (no backend or a closed handle).
	if m.searchBadgeRect.Empty() {
		return derrors.New(
			derrors.CodeNotSupported,
			"no linux overlay surface to draw the hint search input on",
		)
	}

	return nil
}

// HideHintSearchInput removes the search badge. It returns no error on
// purpose (#1328). It runs during teardown, where no caller could act on one.
func (m *Manager) HideHintSearchInput() {
	// Cancel before the lock (see cancelBackendAnimation) so an animation
	// doesn't paint over the hints. Same reason the repaint uses repaintHints.
	if !m.cancelBackendAnimation() {
		return
	}

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	painted := m.searchBadgeRect
	if painted.Empty() {
		return
	}

	m.searchBadgeRect = image.Rectangle{}

	// Check again, Destroy may have run during the cancel.
	if m.x11 != nil {
		m.x11.HideHintSearchInput(painted)
	} else if m.wlroots != nil {
		m.wlroots.HideHintSearchInput(painted)
	}
}

// DrawModeIndicator draws the mode indicator overlay.
func (m *Manager) DrawModeIndicator(posX, posY int) {
	if m.ModeIndicatorOverlay() == nil {
		return
	}

	mode := m.Mode()
	if mode == manager.ModeIdle {
		return
	}

	label, colors, style, ok := resolveModeIndicatorAppearance(
		string(mode),
		m.ModeIndicatorOverlay(),
	)
	if !ok {
		return
	}

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	rect := badgeBounds(posX, posY, label, scaleBadgeFont(style, m.overlayScale()))
	m.modeIndicatorBadgeRect = expandRect(
		rect, badgeStrokePad(badgeStrokeWidth(style, m.overlayScale())),
	)
	m.modeIndicatorBadgeVisible = m.drawBadgeLocked(
		modeIndicatorBadgeSlot, posX, posY, label, colors, style,
	)
}

// DrawStickyModifiersIndicator draws the sticky modifiers indicator overlay.
func (m *Manager) DrawStickyModifiersIndicator(posX, posY int, symbols string) {
	if m.StickyModifiersOverlay() == nil {
		return
	}

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if symbols == "" {
		m.hideStickyBadgeLocked()

		return
	}

	colors, style, ok := resolveStickyIndicatorAppearance(m.StickyModifiersOverlay())
	if !ok {
		return
	}

	m.stickyBadgeRect = expandRect(
		badgeBounds(posX, posY, symbols, scaleBadgeFont(style, m.overlayScale())),
		badgeStrokePad(badgeStrokeWidth(style, m.overlayScale())),
	)
	m.stickyBadgeVisible = m.drawBadgeLocked(stickyBadgeSlot, posX, posY, symbols, colors, style)
}

// DrawGrid draws the grid overlay.
func (m *Manager) DrawGrid(grid *domainGrid.Grid, input string, style grid.Style) error {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.x11 != nil {
		m.syncSublayerKeysLocked(&m.x11.sublayerKeys)

		m.x11.DrawGrid(grid, input, style)

		return nil
	} else if m.wlroots != nil {
		m.syncSublayerKeysLocked(&m.wlroots.sublayerKeys)

		m.wlroots.DrawGrid(grid, input, style)

		return nil
	}

	return derrors.New(derrors.CodeNotSupported, "overlay grid not implemented on linux backend")
}

// DrawRecursiveGrid draws the recursive grid overlay.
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
	return m.drawRegionGrid(
		m.RecursiveGridOverlay(),
		"recursive grid",
		bounds, depth, keys, dims, nextKeys, nextDims, style, virtualPointer,
	)
}

// DrawBisect draws the bisect region in four quadrants, animated per
// [bisect.animation].
func (m *Manager) DrawBisect(
	bounds image.Rectangle,
	depth int,
	keys string,
	style recursivegrid.Style,
	virtualPointer recursivegrid.VirtualPointerState,
) error {
	return m.drawRegionGrid(
		m.BisectOverlay(),
		"bisect",
		bounds, depth, keys, bisectDimensions(), "", domain.GridDimensions{}, style, virtualPointer,
	)
}

// bisectDimensions is a bisect region's shape, four quadrants.
func bisectDimensions() domain.GridDimensions {
	return domain.GridDimensions{Rows: 2, Cols: 2} //nolint:mnd // four quadrants
}

// DrawGridPointer draws grid mode's virtual pointer on the shared surface and
// keeps it for the next repaint. Recursive grid's pointer comes with its frame
// (ADR 0003) and is delegated to Base. Overrides Base, whose components have
// no surface off darwin (#1463).
func (m *Manager) DrawGridPointer(
	mode manager.Mode,
	point image.Point,
	appearance manager.PointerAppearance,
) {
	if m == nil {
		return
	}

	if mode != manager.ModeGrid {
		m.Base.DrawGridPointer(mode, point, appearance)

		return
	}

	m.dispatchGridPointer(recursivegrid.VirtualPointerState{
		Visible:   true,
		Position:  point,
		Size:      appearance.FontSize,
		FillColor: appearance.FillColor,
		Char:      appearance.Char,
		FontName:  appearance.FontFamily,
	})
}

// HideGridPointer removes grid mode's virtual pointer and leaves the grid.
func (m *Manager) HideGridPointer(mode manager.Mode) {
	if m == nil {
		return
	}

	if mode != manager.ModeGrid {
		m.Base.HideGridPointer(mode)

		return
	}

	m.dispatchGridPointer(recursivegrid.VirtualPointerState{})
}

// UpdateGridMatches updates the grid overlay matches.
func (m *Manager) UpdateGridMatches(prefix string) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.x11 != nil {
		m.x11.UpdateGridMatches(prefix)
	} else if m.wlroots != nil {
		m.wlroots.UpdateGridMatches(prefix)
	}
}

// ShowSubgrid shows the subgrid with its virtual pointer in one Cairo paint,
// so a keystroke costs one repaint (#1492). It cancels before taking the lock
// (see cancelBackendAnimation), which also reports whether a backend exists.
func (m *Manager) ShowSubgrid(
	cell *domainGrid.Cell,
	style grid.Style,
	virtualPointer recursivegrid.VirtualPointerState,
) {
	if !m.cancelBackendAnimation() {
		return
	}

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	// Check again, Destroy may have run during the cancel.
	if m.x11 != nil {
		m.syncSublayerKeysLocked(&m.x11.sublayerKeys)

		m.x11.ShowSubgrid(cell, style, virtualPointer)
	} else if m.wlroots != nil {
		m.syncSublayerKeysLocked(&m.wlroots.sublayerKeys)

		m.wlroots.ShowSubgrid(cell, style, virtualPointer)
	}
}

// SetHideUnmatched sets the hide unmatched overlay option.
func (m *Manager) SetHideUnmatched(hide bool) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.x11 != nil {
		m.x11.SetHideUnmatched(hide)
	} else if m.wlroots != nil {
		m.wlroots.SetHideUnmatched(hide)
	}
}

// SetSharingType is a no-op on Linux.
func (m *Manager) SetSharingType(_ bool) {}

// Flush commits all pending drawing operations to the display.
func (m *Manager) Flush() {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.x11 != nil {
		m.x11.Flush()
	} else if m.wlroots != nil {
		m.wlroots.Flush()
	}
}

// warnXwaylandScaleMismatch warns when GNOME's X root isn't in logical
// pixels. Mutter's experimental xwayland-native-scaling puts it in physical
// pixels (Xft.dpi gives the factor), which misplaces the overlay and cursor
// on scaled monitors. The daemon still starts.
func warnXwaylandScaleMismatch(logger *zap.Logger, scale float64) {
	if logger == nil || scale == 1 ||
		platform.DetectLinuxBackend() != platform.BackendWaylandGNOME {
		return
	}

	logger.Warn(
		"Xwayland reports a HiDPI scale on GNOME; overlay geometry and cursor sync will be misaligned on scaled monitors (disable Mutter's xwayland-native-scaling)",
		zap.Float64("xft_scale", scale),
	)
}

// detectLinuxOverlayBackend maps platform.DetectLinuxBackend to an overlay
// backend.
func detectLinuxOverlayBackend() linuxOverlayBackend {
	switch platform.DetectLinuxBackend() {
	case platform.BackendX11:
		return linuxOverlayBackendX11
	case platform.BackendWaylandGNOME:
		// Mutter has no layer shell, and a fullscreen xdg_toplevel animates
		// and takes focus. An override-redirect Xwayland window stacks on
		// top, takes an empty input shape, and does neither. The factory
		// rejects GNOME without Xwayland (platform.XwaylandAvailable).
		return linuxOverlayBackendX11
	case platform.BackendWaylandWlroots, platform.BackendWaylandKDE, platform.BackendWaylandCOSMIC:
		return linuxOverlayBackendWaylandWlroots
	case platform.BackendUnknown, platform.BackendWaylandOther:
		return linuxOverlayBackendUnknown
	}

	return linuxOverlayBackendUnknown
}

const (
	// Mirror monitor_select_overlay_darwin.m: auto padding for -1, label to
	// subtitle gap, 80% panel cap, default font sizes.
	monitorSelectLabelGap       = 4
	monitorSelectAutoPadXMin    = 24
	monitorSelectAutoPadYMin    = 12
	monitorSelectAutoPadXRatio  = 0.3
	monitorSelectAutoPadYRatio  = 0.15
	monitorSelectMaxFraction    = 0.8
	monitorSelectMaxRadius      = 16
	monitorSelectDefaultFont    = 96
	monitorSelectDefaultSubFont = 18
)

// monitorSelectFontOr returns value, or fallback when value <= 0.
func monitorSelectFontOr(value, fallback int) float64 {
	if value <= 0 {
		return float64(fallback)
	}

	return float64(value)
}

// monitorSelectPanelLayout returns the centered panel, label and subtitle
// rects and corner radius in device pixels, mirroring macOS and its -1 auto
// values. scale is Xft.dpi on X11 and 1 on Wayland, where the compositor
// scales.
func monitorSelectPanelLayout(
	monitor image.Rectangle,
	label, subtitle string,
	style manager.MonitorSelectStyle,
	scale float64,
) (image.Rectangle, image.Rectangle, image.Rectangle, float64) {
	labelFont := monitorSelectFontOr(style.FontSize, monitorSelectDefaultFont) * scale
	subFont := monitorSelectFontOr(style.SubtitleFontSize, monitorSelectDefaultSubFont) * scale

	// -1 means auto padding from the label font, as on darwin.
	padX := float64(style.PaddingX) * scale
	if style.PaddingX < 0 {
		padX = math.Max(
			monitorSelectAutoPadXMin*scale,
			math.Round(labelFont*monitorSelectAutoPadXRatio),
		)
	}

	padY := float64(style.PaddingY) * scale
	if style.PaddingY < 0 {
		padY = math.Max(
			monitorSelectAutoPadYMin*scale,
			math.Round(labelFont*monitorSelectAutoPadYRatio),
		)
	}

	labelW := badge.TextWidth(label, style.FontFamily, labelFont, true)
	labelH := badge.EstimateTextHeight(labelFont)

	subW, subH, gap := 0, 0, 0
	if subtitle != "" {
		subW = badge.TextWidth(subtitle, style.SubtitleFontFamily, subFont, false)
		subH = badge.EstimateTextHeight(subFont)
		gap = int(math.Round(float64(monitorSelectLabelGap) * scale))
	}

	panelW := max(labelW, subW) + int(padX)*paddingMultiplier

	panelH := labelH + int(padY)*paddingMultiplier
	if subtitle != "" {
		panelH += subH + gap
	}

	// Cap the panel to a fraction of the monitor, as on darwin.
	if maxW := int(float64(monitor.Dx()) * monitorSelectMaxFraction); panelW > maxW {
		panelW = maxW
	}

	if maxH := int(float64(monitor.Dy()) * monitorSelectMaxFraction); panelH > maxH {
		panelH = maxH
	}

	center := image.Pt(
		monitor.Min.X+monitor.Dx()/halfDivisor,
		monitor.Min.Y+monitor.Dy()/halfDivisor,
	)
	panel := badge.CenteredOn(center, panelW, panelH)

	// Auto radius is min(panelH/2, 16), as on darwin.
	radius := float64(style.BorderRadius) * scale
	if style.BorderRadius < 0 {
		radius = math.Min(float64(panelH)/halfDivisor, monitorSelectMaxRadius*scale)
	}

	// Center the label and subtitle vertically.
	totalTextH := labelH
	if subtitle != "" {
		totalTextH += gap + subH
	}

	textTop := panel.Min.Y + (panelH-totalTextH)/halfDivisor

	labelRect := image.Rect(panel.Min.X, textTop, panel.Max.X, textTop+labelH)

	subtitleRect := image.Rectangle{}
	if subtitle != "" {
		subTop := labelRect.Max.Y + gap
		subtitleRect = image.Rect(panel.Min.X, subTop, panel.Max.X, subTop+subH)
	}

	return panel, labelRect, subtitleRect, radius
}

// monitorSelectDrawSpec holds the parsed colors both backends'
// DrawMonitorSelect use. Font sizes are fitted per target
// (manager.MonitorSelectStyle.FittedTo). As on darwin, all labels share one
// text color.
type monitorSelectDrawSpec struct {
	backdrop     uint32
	background   uint32
	border       uint32
	text         uint32
	subtitleText uint32
	borderWidth  float64
	hasBackdrop  bool
}

func newMonitorSelectDrawSpec(style manager.MonitorSelectStyle) monitorSelectDrawSpec {
	return monitorSelectDrawSpec{
		backdrop:     badge.ParseHexARGB(style.BackdropColor),
		background:   badge.ParseHexARGB(style.BackgroundColor),
		border:       badge.ParseHexARGB(style.BorderColor),
		text:         badge.ParseHexARGB(style.TextColor),
		subtitleText: badge.ParseHexARGB(style.SubtitleTextColor),
		borderWidth:  float64(max(style.BorderWidth, 1)),
		hasBackdrop:  strings.TrimSpace(style.BackdropColor) != "",
	}
}

// DrawMonitorSelect draws one labeled panel per monitor on the shared
// spanning surface, then shows the overlay.
func (m *Manager) DrawMonitorSelect(
	targets []manager.MonitorSelectTarget,
	style manager.MonitorSelectStyle,
) error {
	m.cancelBackendAnimation()

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.x11 != nil {
		m.x11.DrawMonitorSelect(targets, style)
		m.x11.Show()

		return nil
	}

	if m.wlroots != nil {
		m.wlroots.DrawMonitorSelect(targets, style)
		m.wlroots.Show()

		return nil
	}

	return derrors.New(
		derrors.CodeNotSupported,
		"monitor_select overlay not implemented on linux backend",
	)
}

// DrawVim draws the vim surface. The adapter has already shown the window.
func (m *Manager) DrawVim(scene manager.VimScene, style manager.VimStyle) error {
	m.cancelBackendAnimation()

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.x11 == nil && m.wlroots == nil {
		return derrors.New(derrors.CodeNotSupported, "vim overlay not implemented on linux backend")
	}

	m.vimScene, m.vimStyle = scene, style
	m.drawVimLocked(scene)

	switch {
	case scene.Notice == "":
		m.stopVimSpinLocked()
	case m.vimSpin == nil:
		m.vimSpin = manager.StartVimSpin(&m.renderMu, func(step int) {
			spun := m.vimScene
			spun.Spin = step
			m.drawVimLocked(spun)
		})
	}

	return nil
}

// HideMonitorSelect hides the monitor picker.
func (m *Manager) HideMonitorSelect() {
	m.Hide()
}

type overlayColors struct {
	background uint32
	border     uint32
	text       uint32
}

type overlayBadgeStyle struct {
	fontFamily  string
	fontSize    float64
	paddingX    int
	paddingY    int
	borderWidth float64
	offsetX     int
	offsetY     int
}

// DrawVirtualPointer draws the virtual pointer.
func (m *Manager) DrawVirtualPointer(xCoordinate, yCoordinate, size int, fillColor string) {
	if m.VirtualPointerOverlay() == nil {
		return
	}

	m.VirtualPointerOverlay().Draw(xCoordinate, yCoordinate, size, fillColor)
}

// DrawMouseActionIndicator animates the click indicator on a separate, lazily
// created window, so it outlives the mode exit after a click.
func (m *Manager) DrawMouseActionIndicator(
	point image.Point,
	style ports.MouseActionIndicatorStyle,
) {
	if m == nil {
		return
	}

	m.indicatorMu.Lock()
	defer m.indicatorMu.Unlock()

	// The lazy build can fail and return nil, so check before drawing. The
	// only backend created after startup (../AGENTS.md).
	switch m.backend {
	case linuxOverlayBackendX11:
		if m.x11Indicator == nil {
			m.x11Indicator = newX11Overlay(m.logger)
			if m.x11Indicator != nil {
				m.x11Indicator.setRenderMu(&m.indicatorRenderMu)
			}
		}

		if m.x11Indicator != nil {
			m.x11Indicator.DrawMouseActionIndicator(point, style)
		}
	case linuxOverlayBackendWaylandWlroots:
		if m.wlrootsIndicator == nil {
			m.wlrootsIndicator = newWlrootsOverlay(m.logger)
			if m.wlrootsIndicator != nil {
				// Separate render lock and poller, which only pumps configure
				// and frame events.
				m.wlrootsIndicator.setRenderMu(&m.indicatorRenderMu)
				m.wlrootsIndicator.setKeyboardCaptureEnabled(false)
				m.wlrootsIndicator.startPoller()
			}
		}

		if m.wlrootsIndicator != nil {
			m.wlrootsIndicator.DrawMouseActionIndicator(point, style)
		}
	case linuxOverlayBackendUnknown:
	}
}

// HideIndicator hides an indicator. On Linux an indicator is a badge surface
// the render component doesn't know about, so the badge is hidden here.
func (m *Manager) HideIndicator(indicator ports.Indicator) {
	m.Base.HideIndicator(indicator)

	// The virtual pointer has a separate surface. Return before taking
	// renderMu, since the cursor visibility path calls this under h.mu.
	if indicator == ports.VirtualPointerIndicator {
		return
	}

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	switch indicator {
	case ports.ModeIndicator:
		m.hideModeIndicatorBadgeLocked()
	case ports.StickyModifiersIndicator:
		m.hideStickyBadgeLocked()
	case ports.VirtualPointerIndicator:
		// Returned above.
	}
}

// drawVimLocked paints scene with the last vim style. Caller holds renderMu.
func (m *Manager) drawVimLocked(scene manager.VimScene) {
	if m.x11 != nil {
		m.x11.DrawVim(scene, m.vimStyle)
	} else if m.wlroots != nil {
		m.wlroots.DrawVim(scene, m.vimStyle)
	}
}

// stopVimSpinLocked stops the notice spinner. Caller holds renderMu.
func (m *Manager) stopVimSpinLocked() {
	m.vimSpin.Stop()
	m.vimSpin = nil
}

// drawRegionGrid paints a region of cells on the shared surface, with
// animation settings from component. what is the mode name for the error.
func (m *Manager) drawRegionGrid(
	component *recursivegrid.Overlay,
	what string,
	bounds image.Rectangle,
	depth int,
	keys string,
	dims domain.GridDimensions,
	nextKeys string,
	nextDims domain.GridDimensions,
	style recursivegrid.Style,
	virtualPointer recursivegrid.VirtualPointerState,
) error {
	m.cancelBackendAnimation()

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	animEnabled := false

	animDurationMS := 50

	if component != nil {
		animCfg := component.Config().Animation
		animEnabled = animCfg.Enabled
		animDurationMS = animCfg.DurationMS
	}

	if m.x11 != nil {
		m.x11.DrawRecursiveGridWithSubKeyPreview(
			bounds,
			depth,
			keys,
			dims,
			nextKeys,
			nextDims,
			style,
			virtualPointer,
			animEnabled,
			animDurationMS,
		)

		return nil
	} else if m.wlroots != nil {
		m.wlroots.DrawRecursiveGridWithSubKeyPreview(
			bounds,
			depth,
			keys,
			dims,
			nextKeys,
			nextDims,
			style,
			virtualPointer,
			animEnabled,
			animDurationMS,
		)

		return nil
	}

	return derrors.New(
		derrors.CodeNotSupported,
		what+" overlay not implemented on linux backend",
	)
}

// cancelBackendAnimation stops the backend's animation and reports whether a
// backend is attached. It reads the pointers under renderMu (Destroy nils
// them there) and cancels outside it, since the cancel waits for a goroutine
// that takes renderMu. Read each pointer once. cancelAnimation panics on nil.
func (m *Manager) cancelBackendAnimation() bool {
	m.renderMu.Lock()
	x11 := m.x11
	wlroots := m.wlroots
	m.renderMu.Unlock()

	switch {
	case wlroots != nil:
		wlroots.cancelAnimation()
	case x11 != nil:
		x11.cancelAnimation()
	default:
		return false
	}

	return true
}

// overlayScale returns the backend's HiDPI scale, Xft.dpi on X11 and 1 on
// Wayland. Used to size badge clear rects.
func (m *Manager) overlayScale() float64 {
	if m.x11 != nil {
		return m.x11.Scale()
	}

	return 1
}

// dispatchGridPointer hands the pointer to the backend, which keeps it and
// repaints. No cancel needed. The recursive grid transition was canceled by
// its frame, and the click indicator has a separate backend and lock.
func (m *Manager) dispatchGridPointer(pointer recursivegrid.VirtualPointerState) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.x11 != nil {
		m.x11.SetGridPointer(pointer)
	} else if m.wlroots != nil {
		m.wlroots.SetGridPointer(pointer)
	}
}

// forgetBadgesLocked drops every record of what the overlay shows, after a
// Hide.
func (m *Manager) forgetBadgesLocked() {
	m.stickyBadgeVisible = false
	m.stickyBadgeRect = image.Rectangle{}
	m.modeIndicatorBadgeVisible = false
	m.modeIndicatorBadgeRect = image.Rectangle{}
	m.forgetSurfaceRecordsLocked()
}

// forgetSurfaceRecordsLocked drops records of what's painted on the shared
// surface, after a Clear.
func (m *Manager) forgetSurfaceRecordsLocked() {
	m.searchBadgeRect = image.Rectangle{}

	// The grid pointer record lives on the backend.
	if m.x11 != nil {
		m.x11.forgetGridPointer()
	} else if m.wlroots != nil {
		m.wlroots.forgetGridPointer()
	}
}

// drawBadgeLocked shows a badge in slot and reports whether it's on screen.
// Warns once if the backend has no surface for it.
func (m *Manager) drawBadgeLocked(
	slot, posX, posY int,
	text string,
	colors overlayColors,
	style overlayBadgeStyle,
) bool {
	outcome := badgeNotShown
	if m.x11 != nil {
		outcome = m.x11.DrawBadge(slot, posX, posY, text, colors, style)
	} else if m.wlroots != nil {
		outcome = m.wlroots.DrawBadge(slot, posX, posY, text, colors, style)
	}

	if outcome == badgeUnsupported {
		m.badgeRefusal.Warn(m.logger, "subsurface",
			"Indicator badges not shown: the compositor offers no wl_subcompositor")
	}

	return outcome == badgeShown
}

func (m *Manager) hideStickyBadgeLocked() {
	m.hideBadgeLocked(stickyBadgeSlot)
	m.stickyBadgeVisible = false
	m.stickyBadgeRect = image.Rectangle{}
}

func (m *Manager) hideModeIndicatorBadgeLocked() {
	m.hideBadgeLocked(modeIndicatorBadgeSlot)
	m.modeIndicatorBadgeVisible = false
	m.modeIndicatorBadgeRect = image.Rectangle{}
}

func (m *Manager) hideBadgeLocked(slot int) {
	if m.x11 != nil {
		m.x11.HideBadge(slot)
	} else if m.wlroots != nil {
		m.wlroots.HideBadge(slot)
	}
}

// badgeRectsLocked returns the visible indicator badge rects.
func (m *Manager) badgeRectsLocked() []image.Rectangle {
	var rects []image.Rectangle
	if m.modeIndicatorBadgeVisible {
		rects = append(rects, m.modeIndicatorBadgeRect)
	}

	if m.stickyBadgeVisible {
		rects = append(rects, m.stickyBadgeRect)
	}

	return rects
}

func resolveModeIndicatorAppearance(
	mode string,
	overlay *modeindicator.Overlay,
) (string, overlayColors, overlayBadgeStyle, bool) {
	if overlay == nil {
		return "", overlayColors{}, overlayBadgeStyle{}, false
	}

	label := overlay.ResolveLabelText(mode)
	if label == "" {
		return "", overlayColors{}, overlayBadgeStyle{}, false
	}

	modeCfg, ok := overlay.ResolveModeConfig(mode)
	if !ok || !modeCfg.Enabled {
		return "", overlayColors{}, overlayBadgeStyle{}, false
	}

	cfg := overlay.IndicatorConfig()
	theme := overlay.ThemeProvider()

	colors := overlayColors{
		background: badge.ParseHexARGB(
			modeCfg.BackgroundColor.ForThemeWithOverride(
				cfg.UI.BackgroundColor,
				theme,
				config.ModeIndicatorBackgroundColorLight,
				config.ModeIndicatorBackgroundColorDark,
			),
		),
		border: badge.ParseHexARGB(
			modeCfg.BorderColor.ForThemeWithOverride(
				cfg.UI.BorderColor,
				theme,
				config.ModeIndicatorBorderColorLight,
				config.ModeIndicatorBorderColorDark,
			),
		),
		text: badge.ParseHexARGB(
			modeCfg.TextColor.ForThemeWithOverride(
				cfg.UI.TextColor,
				theme,
				config.ModeIndicatorTextColorLight,
				config.ModeIndicatorTextColorDark,
			),
		),
	}

	style := overlayBadgeStyle{
		fontFamily:  ports.ResolveFont(cfg.UI.FontFamily),
		fontSize:    float64(max(cfg.UI.FontSize, 1)),
		paddingX:    cfg.UI.PaddingX,
		paddingY:    cfg.UI.PaddingY,
		borderWidth: float64(max(cfg.UI.BorderWidth, 0)),
		offsetX:     cfg.UI.IndicatorXOffset,
		offsetY:     cfg.UI.IndicatorYOffset,
	}

	return label, colors, style, true
}

func resolveStickyIndicatorAppearance(
	overlay *stickyindicator.Overlay,
) (overlayColors, overlayBadgeStyle, bool) {
	if overlay == nil {
		return overlayColors{}, overlayBadgeStyle{}, false
	}

	cfg := overlay.UIConfig()
	theme := overlay.ThemeProvider()

	colors := overlayColors{
		background: badge.ParseHexARGB(
			cfg.BackgroundColor.ForTheme(
				theme,
				config.StickyModifiersBackgroundColorLight,
				config.StickyModifiersBackgroundColorDark,
			),
		),
		border: badge.ParseHexARGB(
			cfg.BorderColor.ForTheme(
				theme,
				config.StickyModifiersBorderColorLight,
				config.StickyModifiersBorderColorDark,
			),
		),
		text: badge.ParseHexARGB(
			cfg.TextColor.ForTheme(
				theme,
				config.StickyModifiersTextColorLight,
				config.StickyModifiersTextColorDark,
			),
		),
	}

	style := overlayBadgeStyle{
		fontFamily:  ports.ResolveFont(cfg.FontFamily),
		fontSize:    float64(max(cfg.FontSize, 1)),
		paddingX:    cfg.PaddingX,
		paddingY:    cfg.PaddingY,
		borderWidth: float64(max(cfg.BorderWidth, 0)),
		offsetX:     cfg.IndicatorXOffset,
		offsetY:     cfg.IndicatorYOffset,
	}

	return colors, style, true
}

func badgeBounds(posX, posY int, text string, style overlayBadgeStyle) image.Rectangle {
	return badge.Bounds(
		posX, posY,
		style.offsetX, style.offsetY,
		text,
		// Badges are bold (drawBadge).
		badge.TextFont{Family: style.fontFamily, Size: style.fontSize, Bold: true},
		style.paddingX, style.paddingY,
	)
}

// badgeStrokeHalves splits a badge's stroke either side of its outline.
const badgeStrokeHalves = 2

// badgeStrokeWidth is a badge's outline width.
func badgeStrokeWidth(style overlayBadgeStyle, scale float64) float64 {
	return max(style.borderWidth, 1) * scale
}

// badgeStrokePad is the margin a badge surface keeps for the outer half of
// the stroke.
func badgeStrokePad(strokeWidth float64) int {
	return int(math.Ceil(strokeWidth/badgeStrokeHalves)) + 1
}

// Badge edge the hint tail merges into, matching the C renderer.
const (
	hintTailNone   = 0
	hintTailTop    = 1 // apex above, placement "bottom"
	hintTailBottom = 2 // apex below, placement "top"
)

// hintTailEdge returns the badge edge the tail merges into, so badge and
// tail draw as one outline. hintTailNone without an arrow.
func hintTailEdge(badgeRect image.Rectangle, arrow badge.HintArrow, hasArrow bool) int {
	if !hasArrow {
		return hintTailNone
	}

	if arrow.Tip.Y < badgeRect.Min.Y {
		return hintTailTop
	}

	return hintTailBottom
}

func expandRect(rect image.Rectangle, amount int) image.Rectangle {
	return image.Rect(
		rect.Min.X-amount,
		rect.Min.Y-amount,
		rect.Max.X+amount,
		rect.Max.Y+amount,
	)
}

// syncSublayerKeysLocked copies the subgrid keys to the surface. Call it in
// every draw that can show a subgrid, or the subgrid draws without labels
// (config.ResolveSublayerKeys).
func (m *Manager) syncSublayerKeysLocked(target *string) {
	if m.GridOverlay() == nil {
		return
	}

	*target = m.GridOverlay().Config().SublayerKeys
}

// drawnOn returns where the overlay drew since the last clear, in global
// pixels, for captures that leave it up.
func (m *Manager) drawnOn() []image.Rectangle {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	var drawn []image.Rectangle
	if m.x11 != nil {
		drawn = m.x11.drawnOn()
	} else if m.wlroots != nil {
		drawn = m.wlroots.drawnOn()
	}

	return append(drawn, m.badgeRectsLocked()...)
}

// hideForCapture runs capture with the overlay cleared inside region, then
// restores it. Skips the clear if nothing drawn is in region. Holds renderMu
// throughout, so no draw happens mid capture and Wayland keys are read after.
// The click indicator has a separate surface and stays in the capture.
func (m *Manager) hideForCapture(region image.Rectangle, capture func() error) error {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	// The blank hides the badge surfaces too.
	badges := m.badgeRectsLocked()

	if m.x11 != nil && (drawnInside(m.x11.showsNothing(), m.x11.drawnOn(), region) ||
		drawnInside(len(badges) == 0, badges, region)) {
		return m.x11.withBlanked(region, capture)
	}

	if m.wlroots != nil && (drawnInside(m.wlroots.showsNothing(), m.wlroots.drawnOn(), region) ||
		drawnInside(len(badges) == 0, badges, region)) {
		return m.wlroots.withBlanked(region, capture)
	}

	return capture()
}

// drawnInside reports whether a capture of region would see the overlay. With
// no record of where it drew, any visible overlay counts.
func drawnInside(showsNothing bool, drawnOn []image.Rectangle, region image.Rectangle) bool {
	if showsNothing {
		return false
	}

	if len(drawnOn) == 0 || region.Empty() {
		return true
	}

	for _, drawn := range drawnOn {
		if drawn.Overlaps(region) {
			return true
		}
	}

	return false
}
