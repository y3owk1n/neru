//go:build windows

package windows

import (
	"context"
	"image"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/overlay/logonce"
	"github.com/y3owk1n/neru/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/grid"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/recursivegrid"
	winplatform "github.com/y3owk1n/neru/internal/adapter/platform/windows"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain"
	domainGrid "github.com/y3owk1n/neru/internal/domain/grid"
	"github.com/y3owk1n/neru/internal/ports"
)

// Manager draws the overlays on Windows, on a click through HWND using
// DirectComposition and Direct2D, or GDI as a fallback. Keyboard capture is
// the low level keyboard hook's job.
type Manager struct {
	manager.Base

	logger *zap.Logger

	renderMu sync.Mutex
	win      *winOverlay

	// vimScene and vimStyle are the last vim frame, and vimSpin spins its
	// notice. renderMu guards all three.
	vimSpin  *manager.VimSpin
	vimScene manager.VimScene
	vimStyle manager.VimStyle

	// indicatorWin is a small layered window for the mode indicator, created
	// on first use. A separate window avoids blinking the main overlay.
	indicatorWin *winplatform.OverlayWindow

	// stickyWin is the same for the sticky modifiers indicator.
	stickyWin *winplatform.OverlayWindow

	// mouseWin is a small layered window for mouse action indicators.
	mouseWin *winplatform.OverlayWindow

	// indicatorFailure, stickyFailure and mouseFailure warn once per run of
	// failures.
	indicatorFailure logonce.Latch
	stickyFailure    logonce.Latch
	mouseFailure     logonce.Latch
	// placementRefusal warns once per refused hint placement.
	placementRefusal logonce.Latch

	// monitorWins are the monitor_select panels, one per display, in target
	// order.
	monitorWins []*winplatform.OverlayWindow
	// mouseActionCancel cancels any running mouse action animation.
	mouseActionCancel context.CancelFunc
}

var (
	windowsManager     *Manager
	windowsManagerOnce sync.Once
)

// NewOverlayManager creates a new overlay Manager.
func NewOverlayManager(logger *zap.Logger) *Manager {
	mgr := &Manager{
		Base:   manager.NewBase(logger),
		logger: logger,
	}
	mgr.win = newWinOverlay(logger, &mgr.renderMu)

	return mgr
}

// Init initializes the global overlay Manager.
func Init(logger *zap.Logger) *Manager {
	windowsManagerOnce.Do(func() {
		windowsManager = NewOverlayManager(logger)
	})

	return windowsManager
}

// Show displays the overlay.
func (m *Manager) Show() {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	m.ensureWinOverlayLocked()

	if m.win == nil {
		if m.logger != nil {
			m.logger.Debug("Show skipped, overlay backend is nil")
		}

		return
	}

	m.win.Show()
}

// Hide hides the overlay.
func (m *Manager) Hide() {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.mouseActionCancel != nil {
		m.mouseActionCancel()
		m.mouseActionCancel = nil
	}

	m.stopVimSpinLocked()

	if m.win != nil {
		m.win.Hide()
	}

	if m.indicatorWin != nil {
		m.indicatorWin.Hide()
	}

	if m.stickyWin != nil {
		m.stickyWin.Hide()
	}

	if m.mouseWin != nil {
		m.mouseWin.Hide()
	}
}

// Clear clears the overlay surface.
func (m *Manager) Clear() {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	m.stopVimSpinLocked()

	if m.win != nil {
		m.win.forgetTransition()
		m.win.Clear()
	}
}

// ClearCache drops cached grid and hint state so Show doesn't redraw a
// previous mode. Called on mode cleanup.
func (m *Manager) ClearCache() {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.win != nil {
		m.win.ClearCache()
	}
}

// ResizeToActiveScreen resizes the overlay to the active monitor.
func (m *Manager) ResizeToActiveScreen() {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	m.ensureWinOverlayLocked()

	if m.win != nil {
		m.win.Resize()
	}
}

// SetActiveScreenOrigin is a no-op on Windows. The window moves to the active
// screen, so content is already window local.
func (m *Manager) SetActiveScreenOrigin(_ image.Point) {}

// ActiveScreenBounds returns the overlay window bounds in screen coordinates.
func (m *Manager) ActiveScreenBounds() (image.Rectangle, bool) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.win == nil {
		return image.Rectangle{}, false
	}

	return m.win.screenBounds()
}

// Destroy destroys overlay resources.
func (m *Manager) Destroy() {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.mouseActionCancel != nil {
		m.mouseActionCancel()
		m.mouseActionCancel = nil
	}

	m.stopVimSpinLocked()

	if m.win != nil {
		m.win.Destroy()
		m.win = nil
	}

	if m.indicatorWin != nil {
		m.indicatorWin.Destroy()
		m.indicatorWin = nil
	}

	if m.stickyWin != nil {
		m.stickyWin.Destroy()
		m.stickyWin = nil
	}

	if m.mouseWin != nil {
		m.mouseWin.Destroy()
		m.mouseWin = nil
	}

	m.destroyMonitorWindowsLocked()
}

// WindowPtr returns the native overlay window handle.
func (m *Manager) WindowPtr() unsafe.Pointer {
	if m.win == nil {
		return nil
	}

	return m.win.WindowPtr()
}

// BuildComponents builds the render components. It never reports headless,
// since the surface is recreated on demand at draw time.
func (m *Manager) BuildComponents(
	cfg *config.Config,
	theme config.ThemeProvider,
) (manager.Components, error) {
	if m == nil {
		return manager.Components{}, nil
	}

	return m.Base.BuildComponents(manager.ComponentSpec{
		Config:   cfg,
		Theme:    theme,
		Logger:   m.logger,
		Window:   m.WindowPtr(),
		Headless: false,
	})
}

// ConfigureComponents configures the render components like Base, then warms
// the badge text widths (manager.WarmBadgeTextWidths) so draws measure nothing.
func (m *Manager) ConfigureComponents(cfg *config.Config, pointer manager.PointerAppearance) {
	if m == nil {
		return
	}

	m.Base.ConfigureComponents(cfg, pointer)
	manager.WarmBadgeTextWidths(cfg)
}

// WaylandKeyboardChannel returns nil on Windows.
func (m *Manager) WaylandKeyboardChannel() <-chan string {
	return nil
}

// OverlayCapabilities reports Windows overlay support.
func (m *Manager) OverlayCapabilities() ports.FeatureCapability {
	if m.win != nil && m.win.Healthy() {
		detail := "DirectComposition + Direct2D"
		if m.win.backendName() == "gdi" {
			detail = "layered Win32 window + GDI"

			reason := m.win.dcompError()
			if reason != nil {
				detail += " (DirectComposition unavailable: " + reason.Error() + ")"
			}
		}

		return ports.FeatureCapability{
			Status: ports.FeatureStatusSupported,
			Detail: detail,
		}
	}

	return ports.FeatureCapability{
		Status: ports.FeatureStatusStub,
		Detail: "Windows overlay backend failed to initialize (interactive desktop required)",
	}
}

// DrawHintsWithStyle draws the hints overlay. The placement is resolved once
// before drawing, and an unknown one is refused (#1331).
func (m *Manager) DrawHintsWithStyle(hintsSlice []*hints.Hint, style hints.StyleMode) error {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	m.ensureWinOverlayLocked()

	if m.win == nil {
		return derrors.New(
			derrors.CodeNotSupported,
			"overlay hints not implemented on windows backend",
		)
	}

	offset, offsetErr := badge.ResolveHintOffset(style.Placement())
	if offsetErr != nil {
		// Warn here, since the mode handler is quiet on CodeNotSupported.
		// The placement is a config keyword, safe to log.
		m.placementRefusal.Warn(m.logger, style.Placement(),
			"Hint placement not drawn by the windows overlay",
			zap.String("placement", style.Placement()),
		)

		return offsetErr
	}

	m.placementRefusal.Reset()

	// Activation may draw before the resize.
	m.win.Resize()
	m.win.DrawHints(hintsSlice, style, offset)

	return nil
}

// VimScale is the DPI factor of the monitor region is on.
func (m *Manager) VimScale(region image.Rectangle) float64 {
	const halves = 2

	return winplatform.DPIScaleAt(region.Min.Add(region.Size().Div(halves)))
}

// DrawVim paints vim mode. The adapter already showed the window.
func (m *Manager) DrawVim(scene manager.VimScene, style manager.VimStyle) error {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	m.ensureWinOverlayLocked()

	if m.win == nil {
		return derrors.New(
			derrors.CodeNotSupported,
			"vim overlay not drawn: the windows overlay has no window",
		)
	}

	m.vimScene, m.vimStyle = scene, style
	m.win.DrawVim(scene, style)

	switch {
	case scene.Notice == "":
		m.stopVimSpinLocked()
	case m.vimSpin == nil:
		m.vimSpin = manager.StartVimSpin(&m.renderMu, func(step int) {
			spun := m.vimScene
			spun.Spin = step
			m.win.DrawVim(spun, m.vimStyle)
		})
	}

	return nil
}

var _ manager.VimDrawer = (*Manager)(nil)

// DrawHintSearchInput renders the hints search input on the Windows overlay.
func (m *Manager) DrawHintSearchInput(
	query string,
	resultCount int,
	frame hints.SearchInputFrame,
	style hints.SearchInputStyle,
) error {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	m.ensureWinOverlayLocked()

	if m.win == nil {
		return nil
	}

	m.win.Resize()

	if m.win.lastHints != nil {
		m.win.DrawHints(m.win.lastHints, m.win.lastHintStyle, m.win.lastHintOffset)
	} else {
		m.win.Clear()
	}

	pos := frame.Position()
	width := frame.Width()

	scale := m.win.scale()
	fontSize := float64(max(style.FontSize(), 1)) * scale
	paddingX := badge.AutoPadding(fontSize, scaledConfig(style.PaddingX(), scale), true)
	paddingY := badge.AutoPadding(fontSize, scaledConfig(style.PaddingY(), scale), false)

	// "/ query  count /"
	label := "/ " + query
	if resultCount >= 0 {
		label += "  " + strconv.Itoa(resultCount) + " /"
	} else {
		label += " /"
	}

	badgeWidth := badge.TextWidth(label, style.FontFamily(), fontSize, false) +
		paddingX*winPaddingMultiplier
	badgeHeight := badge.EstimateTextHeight(fontSize) + paddingY*winPaddingMultiplier
	bounds := image.Rect(pos.X, pos.Y, pos.X+max(badgeWidth, width), pos.Y+badgeHeight)

	m.win.drawFilledRect(
		bounds,
		badge.ParseHexARGB(style.BackgroundColor()),
		badge.ParseHexARGB(style.BorderColor()),
		float64(max(style.BorderWidth(), 0))*scale,
		badge.BorderRadius(
			scaledConfig(style.BorderRadius(), scale),
			bounds,
			winAutoRadiusBadgeCap*scale,
		),
	)
	m.win.drawTextCentered(
		label,
		bounds,
		style.FontFamily(),
		fontSize,
		badge.ParseHexARGB(style.TextColor()),
		false,
	)

	m.win.flushOverlay("search-input")

	return nil
}

// HideHintSearchInput redraws the hints overlay to clear the search input.
func (m *Manager) HideHintSearchInput() {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.win == nil {
		return
	}

	if m.win.lastHints != nil {
		m.win.Resize()
		// DrawHints clears first, which erases the search input.
		m.win.DrawHints(m.win.lastHints, m.win.lastHintStyle, m.win.lastHintOffset)
	}
}

// DrawModeIndicator draws the mode badge in its own layered window, which
// follows the cursor.
func (m *Manager) DrawModeIndicator(cursorX, cursorY int) {
	if m.ModeIndicatorOverlay() == nil {
		return
	}

	mode := m.Mode()
	if mode == manager.ModeIdle {
		return
	}

	cfg := m.ModeIndicatorOverlay().IndicatorConfig()

	label := m.ModeIndicatorOverlay().ResolveLabelText(string(mode))
	if label == "" {
		return
	}

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	// Scale for the cursor's monitor.
	scale := winplatform.DPIScaleAt(image.Pt(cursorX, cursorY))
	offsetX := cfg.UI.IndicatorXOffset
	offsetY := cfg.UI.IndicatorYOffset
	fontSize := float64(max(cfg.UI.FontSize, 1)) * scale

	paddingX := badge.AutoPadding(fontSize, scaledConfig(cfg.UI.PaddingX, scale), true)
	paddingY := badge.AutoPadding(fontSize, scaledConfig(cfg.UI.PaddingY, scale), false)
	badgeWidth := badge.TextWidth(
		label, ports.ResolveFont(cfg.UI.FontFamily), fontSize, true,
	) + paddingX*winPaddingMultiplier
	badgeHeight := badge.EstimateTextHeight(fontSize) + paddingY*winPaddingMultiplier
	borderWidth := scaledInt(max(cfg.UI.BorderWidth, 0), scale)

	posX := cursorX + offsetX - borderWidth
	posY := cursorY + offsetY - borderWidth
	sizeX := badgeWidth + borderWidth*2  //nolint:mnd // simple arithmetic
	sizeY := badgeHeight + borderWidth*2 //nolint:mnd // simple arithmetic

	if m.indicatorWin == nil || !m.indicatorWin.Healthy() {
		if m.indicatorWin != nil {
			m.indicatorWin.Destroy()
		}

		win, err := winplatform.NewOverlayWindowAt(posX, posY, sizeX, sizeY)
		if err != nil {
			m.indicatorFailure.Warn(
				m.logger,
				"",
				"Failed to create indicator overlay window",
				zap.Error(err),
			)

			return
		}

		m.indicatorWin = win
	} else {
		_ = m.indicatorWin.ResizeTo(posX, posY, sizeX, sizeY)
	}

	m.indicatorWin.Clear()

	// ResolveLabelText already returned non-empty, so the mode config exists.
	modeCfg, _ := m.ModeIndicatorOverlay().ResolveModeConfig(string(mode))
	bgColor := modeCfg.BackgroundColor.ForThemeWithOverride(
		cfg.UI.BackgroundColor,
		m.ModeIndicatorOverlay().ThemeProvider(),
		config.ModeIndicatorBackgroundColorLight,
		config.ModeIndicatorBackgroundColorDark,
	)
	textColor := modeCfg.TextColor.ForThemeWithOverride(
		cfg.UI.TextColor,
		m.ModeIndicatorOverlay().ThemeProvider(),
		config.ModeIndicatorTextColorLight,
		config.ModeIndicatorTextColorDark,
	)
	borderColor := modeCfg.BorderColor.ForThemeWithOverride(
		cfg.UI.BorderColor,
		m.ModeIndicatorOverlay().ThemeProvider(),
		config.ModeIndicatorBorderColorLight,
		config.ModeIndicatorBorderColorDark,
	)

	badgeBounds := image.Rect(
		borderWidth,
		borderWidth,
		badgeWidth+borderWidth,
		badgeHeight+borderWidth,
	)

	indicatorRadius := badge.BorderRadius(
		scaledConfig(cfg.UI.BorderRadius, scale), badgeBounds, winAutoRadiusBadgeCap*scale,
	)
	m.indicatorWin.FillRoundedRect(badgeBounds, indicatorRadius, badge.ParseHexARGB(bgColor))

	if borderWidth > 0 {
		m.indicatorWin.StrokeRoundedRect(
			badgeBounds, indicatorRadius, badge.ParseHexARGB(borderColor), float64(borderWidth),
		)
	}

	m.indicatorWin.DrawTextCentered(
		label,
		badgeBounds,
		ports.ResolveFont(cfg.UI.FontFamily),
		fontSize,
		badge.ParseHexARGB(textColor),
		true,
	)

	// Flush before Show, so the window appears with the badge drawn.
	err := m.indicatorWin.Flush()
	if err != nil {
		m.indicatorFailure.Warn(m.logger, "", "Indicator flush failed", zap.Error(err))
	} else {
		m.indicatorFailure.Reset()
	}

	m.indicatorWin.Show()
}

// HideIndicator hides an indicator. The mode and sticky badge windows belong
// to this manager, so it hides them itself.
func (m *Manager) HideIndicator(indicator ports.Indicator) {
	m.Base.HideIndicator(indicator)

	// No virtual pointer on Windows. Return before renderMu, since this is
	// called with the mode handler's lock held.
	if indicator == ports.VirtualPointerIndicator {
		return
	}

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	// The poller hides on every tick and a hide waits on the UI thread, so
	// skip windows already hidden.
	switch indicator {
	case ports.ModeIndicator:
		if m.indicatorWin.Visible() {
			m.indicatorWin.Hide()
		}
	case ports.StickyModifiersIndicator:
		if m.stickyWin.Visible() {
			m.stickyWin.Hide()
		}
	case ports.VirtualPointerIndicator:
		// Returned above.
	}
}

// DrawStickyModifiersIndicator draws the sticky modifiers badge in its own
// layered window, which follows the cursor.
func (m *Manager) DrawStickyModifiersIndicator(cursorX, cursorY int, symbols string) {
	if m.StickyModifiersOverlay() == nil || symbols == "" {
		return
	}

	indicatorUI := m.StickyModifiersOverlay().UIConfig()
	scale := winplatform.DPIScaleAt(image.Pt(cursorX, cursorY))
	fontSize := float64(max(indicatorUI.FontSize, 1)) * scale

	paddingX := badge.AutoPadding(fontSize, scaledConfig(indicatorUI.PaddingX, scale), true)
	paddingY := badge.AutoPadding(fontSize, scaledConfig(indicatorUI.PaddingY, scale), false)
	badgeWidth := badge.TextWidth(
		symbols, ports.ResolveFont(indicatorUI.FontFamily), fontSize, true,
	) + paddingX*winPaddingMultiplier
	badgeHeight := badge.EstimateTextHeight(fontSize) + paddingY*winPaddingMultiplier
	borderWidth := scaledInt(max(indicatorUI.BorderWidth, 0), scale)

	offsetX := indicatorUI.IndicatorXOffset
	offsetY := indicatorUI.IndicatorYOffset

	posX := cursorX + offsetX - borderWidth
	posY := cursorY + offsetY - borderWidth
	sizeX := badgeWidth + borderWidth*2  //nolint:mnd // simple arithmetic
	sizeY := badgeHeight + borderWidth*2 //nolint:mnd // simple arithmetic

	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.stickyWin == nil || !m.stickyWin.Healthy() {
		if m.stickyWin != nil {
			m.stickyWin.Destroy()
		}

		win, err := winplatform.NewOverlayWindowAt(posX, posY, sizeX, sizeY)
		if err != nil {
			m.stickyFailure.Warn(
				m.logger,
				"",
				"Failed to create sticky overlay window",
				zap.Error(err),
			)

			return
		}

		m.stickyWin = win
	} else {
		_ = m.stickyWin.ResizeTo(posX, posY, sizeX, sizeY)
	}

	m.stickyWin.Clear()

	bgColor := indicatorUI.BackgroundColor.ForTheme(
		m.StickyModifiersOverlay().ThemeProvider(),
		config.StickyModifiersBackgroundColorLight,
		config.StickyModifiersBackgroundColorDark,
	)
	textColor := indicatorUI.TextColor.ForTheme(
		m.StickyModifiersOverlay().ThemeProvider(),
		config.StickyModifiersTextColorLight,
		config.StickyModifiersTextColorDark,
	)
	borderColor := indicatorUI.BorderColor.ForTheme(
		m.StickyModifiersOverlay().ThemeProvider(),
		config.StickyModifiersBorderColorLight,
		config.StickyModifiersBorderColorDark,
	)

	badgeBounds := image.Rect(
		borderWidth,
		borderWidth,
		badgeWidth+borderWidth,
		badgeHeight+borderWidth,
	)

	stickyRadius := badge.BorderRadius(
		scaledConfig(indicatorUI.BorderRadius, scale),
		badgeBounds,
		winAutoRadiusBadgeCap*scale,
	)
	m.stickyWin.FillRoundedRect(badgeBounds, stickyRadius, badge.ParseHexARGB(bgColor))

	if borderWidth > 0 {
		m.stickyWin.StrokeRoundedRect(
			badgeBounds,
			stickyRadius,
			badge.ParseHexARGB(borderColor),
			float64(borderWidth),
		)
	}

	m.stickyWin.DrawTextCentered(
		symbols,
		badgeBounds,
		ports.ResolveFont(indicatorUI.FontFamily),
		fontSize,
		badge.ParseHexARGB(textColor),
		true,
	)

	err := m.stickyWin.Flush()
	if err != nil {
		m.stickyFailure.Warn(m.logger, "", "Sticky flush failed", zap.Error(err))
	} else {
		m.stickyFailure.Reset()
	}

	m.stickyWin.Show()
}

// DrawVirtualPointer draws the virtual pointer that follows the cursor.
func (m *Manager) DrawVirtualPointer(xCoordinate, yCoordinate, size int, fillColor string) {
	if m.VirtualPointerOverlay() == nil {
		return
	}

	m.VirtualPointerOverlay().Draw(xCoordinate, yCoordinate, size, fillColor)
}

// DrawMouseActionIndicator draws a short lived mouse action indicator.
func (m *Manager) DrawMouseActionIndicator(
	point image.Point,
	style ports.MouseActionIndicatorStyle,
) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.mouseActionCancel != nil {
		m.mouseActionCancel()
		m.mouseActionCancel = nil
	}

	// Scaled once here. animateMouseAction reads the same copy.
	scale := winplatform.DPIScaleAt(point)
	style.Size = scaledInt(style.Size, scale)
	style.BorderWidth = scaledInt(style.BorderWidth, scale)

	maxScale := max(style.StartScale, style.EndScale)
	if maxScale <= 0 {
		maxScale = 1.0
	}

	baseSize := float64(max(style.Size, 1))
	maxIndicatorSize := baseSize * maxScale
	borderWidth := float64(max(style.BorderWidth, 0))

	// Fit the largest indicator size plus border.
	const paddingFactor = 4

	winSize := int(maxIndicatorSize) + int(borderWidth)*2 + paddingFactor
	halfWinSize := winSize / 2 //nolint:mnd // divide by 2

	// The native window takes an origin and size, so no badge.CenteredOn.
	posX := point.X - halfWinSize
	posY := point.Y - halfWinSize

	if m.mouseWin == nil || !m.mouseWin.Healthy() {
		if m.mouseWin != nil {
			m.mouseWin.Destroy()
		}

		win, err := winplatform.NewOverlayWindowAt(posX, posY, winSize, winSize)
		if err != nil {
			m.mouseFailure.Warn(
				m.logger,
				"",
				"Failed to create mouse action overlay window",
				zap.Error(err),
			)

			return
		}

		m.mouseWin = win
		m.mouseFailure.Reset()
	} else {
		_ = m.mouseWin.ResizeTo(posX, posY, winSize, winSize)
	}

	m.mouseWin.Clear()

	ctx, cancel := context.WithCancel(context.Background())
	m.mouseActionCancel = cancel

	go m.animateMouseAction(ctx, winSize, style)
}

// DrawGrid draws the grid overlay.
func (m *Manager) DrawGrid(gridValue *domainGrid.Grid, input string, style grid.Style) error {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	m.ensureWinOverlayLocked()

	if m.win == nil {
		return derrors.New(
			derrors.CodeNotSupported,
			"overlay grid not implemented on windows backend",
		)
	}

	// Activation may draw before the resize.
	m.win.Resize()

	if m.logger != nil {
		cellCount := 0
		if gridValue != nil {
			cellCount = len(gridValue.AllCells())
		}

		m.logger.Debug("Drawing grid", zap.Int("cell_count", cellCount))
	}

	m.syncSublayerKeysLocked()

	m.win.DrawGrid(gridValue, input, style)

	return nil
}

// DrawRecursiveGrid draws the recursive grid overlay. A depth change zooms
// when recursive_grid.animation is on (transition.go), as on Linux.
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

// DrawBisect draws the bisect region divided in four, with the transition
// bisect.animation configures on the component built for it.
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

// bisectDimensions is the bisect shape, four quadrants.
func bisectDimensions() domain.GridDimensions {
	return domain.GridDimensions{Rows: 2, Cols: 2} //nolint:mnd // four quadrants
}

// UpdateGridMatches updates prefix highlighting for the grid overlay.
func (m *Manager) UpdateGridMatches(prefix string) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.win != nil {
		m.win.UpdateGridMatches(prefix)
	}
}

// ShowSubgrid shows a subgrid inside the selected cell and paints the virtual
// pointer in the same pass (#1492). Base.ApplyGridPointer would skip the
// DrawGridPointer override and repaint twice.
func (m *Manager) ShowSubgrid(
	cell *domainGrid.Cell,
	style grid.Style,
	virtualPointer recursivegrid.VirtualPointerState,
) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.win != nil {
		m.syncSublayerKeysLocked()
		m.win.ShowSubgrid(cell, style, virtualPointer)
	}
}

// DrawGridPointer draws grid mode's virtual pointer. It overrides Base, whose
// render components own no surface off darwin (#1463). Other modes go to Base.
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

// HideGridPointer removes grid mode's virtual pointer and keeps the grid.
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

// SetHideUnmatched toggles hiding unmatched grid cells.
func (m *Manager) SetHideUnmatched(hide bool) {
	if m.win != nil {
		m.win.SetHideUnmatched(hide)
	}
}

// SetSharingType hides every overlay window from screen shares and
// recordings, or shows them again, through display affinity.
func (m *Manager) SetSharingType(hide bool) {
	err := winplatform.SetOwnWindowsHiddenFromCapture(hide)
	if err != nil {
		m.logger.Warn("Overlay stays in screen shares", zap.Error(err))
	}
}

// Flush pushes any batched overlay draws to the layered window.
func (m *Manager) Flush() {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.win != nil {
		m.win.flushOverlay("manager-flush")
	}
}

// SetKeyboardCaptureEnabled is a no-op on Windows. The low level keyboard hook
// handles capture.
func (m *Manager) SetKeyboardCaptureEnabled(_ bool) {}

// drawRegionGrid draws a region divided into cells, with transition settings
// from component. what is the mode name used in the error.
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
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	m.ensureWinOverlayLocked()

	if m.win == nil {
		return derrors.New(
			derrors.CodeNotSupported,
			what+" overlay not implemented on windows backend",
		)
	}

	var (
		animEnabled  bool
		animDuration time.Duration
	)

	if component != nil {
		animCfg := component.Config().Animation
		animEnabled = animCfg.Enabled
		animDuration = time.Duration(animCfg.DurationMS) * time.Millisecond
	}

	// Activation may draw before the resize.
	m.win.Resize()
	m.win.DrawRecursiveGrid(
		bounds, depth, keys, dims, nextKeys, nextDims, style, virtualPointer,
		animEnabled, animDuration,
	)

	return nil
}

func (m *Manager) animateMouseAction(
	ctx context.Context,
	winSize int,
	style ports.MouseActionIndicatorStyle,
) {
	duration := time.Duration(style.DurationMS) * time.Millisecond
	if duration <= 0 {
		duration = 260 * time.Millisecond //nolint:mnd // default duration
	}

	startTime := time.Now()

	ticker := time.NewTicker(16 * time.Millisecond) //nolint:mnd // ~60 FPS
	defer ticker.Stop()

	halfWinSize := float64(winSize) / 2.0 //nolint:mnd // divide by 2
	borderWidth := float64(max(style.BorderWidth, 0))

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			elapsed := time.Since(startTime)

			progressFraction := float64(elapsed) / float64(duration)
			if progressFraction >= 1.0 {
				progressFraction = 1.0
			}

			progress := ease(progressFraction, style.Easing)
			scale := style.StartScale + progress*(style.EndScale-style.StartScale)
			opacity := style.StartOpacity + progress*(style.EndOpacity-style.StartOpacity)

			baseSize := float64(max(style.Size, 1))
			currentSize := baseSize * scale
			halfSize := currentSize / 2.0 //nolint:mnd // divide by 2

			bounds := image.Rect(
				int(halfWinSize-halfSize),
				int(halfWinSize-halfSize),
				int(halfWinSize+halfSize),
				int(halfWinSize+halfSize),
			)

			bgColor := scaleColorAlpha(style.BackgroundColor, opacity)
			borderColor := scaleColorAlpha(style.BorderColor, opacity)

			var radius float64
			if style.Shape == "circle" {
				radius = halfSize
			} else {
				radius = max(
					currentSize*winMouseActionSquareRadiusScale,
					winMouseActionMinSquareRadius,
				)
			}

			m.renderMu.Lock()
			select {
			case <-ctx.Done():
				m.renderMu.Unlock()

				return
			default:
			}

			if m.mouseWin != nil && m.mouseWin.Healthy() {
				m.mouseWin.Clear()
				m.mouseWin.FillRoundedRect(bounds, radius, bgColor)

				if borderWidth > 0 {
					m.mouseWin.StrokeRoundedRect(bounds, radius, borderColor, borderWidth)
				}

				_ = m.mouseWin.Flush()
				m.mouseWin.Show()
			}
			m.renderMu.Unlock()

			if progressFraction >= 1.0 {
				m.renderMu.Lock()
				if m.mouseWin != nil {
					m.mouseWin.Hide()
				}
				m.renderMu.Unlock()

				return
			}
		}
	}
}

func ease(progressFraction float64, easing string) float64 {
	switch easing {
	case "ease_in":
		res := progressFraction * progressFraction * progressFraction

		return res

	case "ease_out":
		invT := 1.0 - progressFraction
		res := 1.0 - invT*invT*invT

		return res

	case "ease_in_out":
		if progressFraction < 0.5 { //nolint:mnd
			res := 4.0 * progressFraction * progressFraction * progressFraction

			return res
		}

		invT := 1.0 - progressFraction
		res := 1.0 - 4.0*invT*invT*invT

		return res

	case "linear":
		fallthrough
	default:
		return progressFraction
	}
}

func scaleColorAlpha(hexColor string, opacity float64) uint32 {
	colorVal := badge.ParseHexARGB(hexColor)
	alphaVal := float64((colorVal >> 24) & 0xFF) //nolint:mnd
	redVal := (colorVal >> 16) & 0xFF            //nolint:mnd
	greenVal := (colorVal >> 8) & 0xFF           //nolint:mnd
	blueVal := colorVal & 0xFF                   //nolint:mnd

	const maxAlpha = 255

	newA := uint32(max(0, min(maxAlpha, alphaVal*opacity)))
	res := (newA << 24) | (redVal << 16) | (greenVal << 8) | blueVal //nolint:mnd

	return res
}

// dispatchGridPointer hands the pointer state to the backend, which repaints.
// Takes renderMu, so the caller must not hold it.
func (m *Manager) dispatchGridPointer(pointer recursivegrid.VirtualPointerState) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.win != nil {
		m.win.SetGridPointer(pointer)
	}
}

func (m *Manager) ensureWinOverlayLocked() {
	if m.win != nil && m.win.Healthy() {
		return
	}

	if m.win != nil {
		m.win.Destroy()
		m.win = nil
	}

	m.win = newWinOverlay(m.logger, &m.renderMu)
}

// syncSublayerKeysLocked hands the surface the subgrid keys. Call it on every
// draw that can show a subgrid, since a rebuilt surface starts with none.
func (m *Manager) syncSublayerKeysLocked() {
	if m.win == nil || m.GridOverlay() == nil {
		return
	}

	m.win.sublayerKeys = m.GridOverlay().Config().SublayerKeys
}

// stopVimSpinLocked stops the notice spinner. The caller holds renderMu.
func (m *Manager) stopVimSpinLocked() {
	m.vimSpin.Stop()
	m.vimSpin = nil
}
