package overlay

import (
	"context"
	"image"
	"sync/atomic"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	overlayHints "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	overlayRecursiveGrid "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Adapter implements ports.OverlayPort over a ManagerInterface.
//
// Destroy is final. Every method no-ops after it, like eventtap.Adapter since
// #1514. At shutdown the event tap's drain can still deliver a key that draws
// after the backend is freed.
type Adapter struct {
	manager ManagerInterface
	styles  StyleOwner
	logger  *zap.Logger

	// destroyed is set before Destroy releases the backend. It is atomic because
	// draws run under h.mu and can block on the backend's renderMu. A lock here
	// would sit between the two on each keystroke.
	destroyed atomic.Bool

	// teardownDone is closed once the backend is released. A second Destroy
	// waits on it, so the overlay is released by the time either call returns.
	// Allocated in NewAdapter because the claim is a compare and swap.
	teardownDone chan struct{}

	// subgridDrawn is whether a subgrid is on the grid surface. The next grid
	// draw has to erase it.
	subgridDrawn atomic.Bool

	// monitorSelectDrawn is whether the monitor picker is up. Its panels aren't
	// on the shared surface, so clearing that doesn't remove them.
	monitorSelectDrawn atomic.Bool
}

// NewAdapter creates an overlay adapter that draws with the Style from styles.
func NewAdapter(
	manager ManagerInterface,
	styles StyleOwner,
	logger *zap.Logger,
) *Adapter {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &Adapter{
		manager:      manager,
		styles:       styles,
		logger:       logger.Named("overlay"),
		teardownDone: make(chan struct{}),
	}
}

// ShowFrame puts a Frame on screen. It resizes the overlay to the active
// screen, shows it, switches mode, then draws. The wrong order shows an empty
// overlay or leaves the previous mode up.
func (a *Adapter) ShowFrame(ctx context.Context, frame ports.Frame) error {
	if a.releasedReporting("ShowFrame") {
		return nil
	}

	err := contextAlive(ctx)
	if err != nil {
		return err
	}

	mode, modeErr := frameSurface(frame)
	if modeErr != nil {
		return modeErr
	}

	a.logger.Debug("Showing overlay frame", zap.String("mode", string(mode)))

	a.clearSurfacesTheFrameDoesNotOwn(frame)

	if drawsOnSharedWindow(frame) {
		a.manager.ResizeToActiveScreen()
		a.manager.Show()
	}

	a.manager.SwitchTo(mode)

	return a.draw(frame, transitionDraw)
}

// drawsOnSharedWindow reports whether a frame needs the shared overlay window
// sized and shown.
//
// Monitor select doesn't. Its panels are separate windows on macOS, and its
// Linux draw shows the window itself. Scroll and declared modes draw nothing
// but still need it, since Linux paints the mode and sticky modifier badges
// on that surface.
//
// No default case, so the `exhaustive` linter catches a new mode. The final
// return is unreachable.
func drawsOnSharedWindow(frame ports.Frame) bool {
	switch frame.Mode() {
	case domain.ModeMonitorSelect:
		return false
	case domain.ModeHints, domain.ModeGrid, domain.ModeRecursiveGrid, domain.ModeBisect,
		domain.ModeScroll, domain.ModeCustom, domain.ModeVim, domain.ModeIdle:
		return true
	}

	return true
}

// RedrawFrame draws a frame whose overlay is already up, skipping the window
// sequence so a keystroke costs only a draw (ADR 0003).
func (a *Adapter) RedrawFrame(ctx context.Context, frame ports.Frame) error {
	if a.releasedReporting("RedrawFrame") {
		return nil
	}

	err := contextAlive(ctx)
	if err != nil {
		return err
	}

	return a.draw(frame, updateDraw)
}

// ClearFrame clears the frame and returns the overlay to idle.
//
// It also resets the grid's hide unmatched flag and pointer (#1492) after the
// surface is cleared, so neither causes a repaint. Both resets run in any mode.
// The match prefix needs no reset because the next grid is a full transition.
func (a *Adapter) ClearFrame(ctx context.Context) error {
	if a.releasedReporting("ClearFrame") {
		return nil
	}

	err := contextAlive(ctx)
	if err != nil {
		return err
	}

	a.logger.Debug("Clearing overlay frame")

	a.manager.Clear()
	a.manager.ClearCache()
	a.hideMonitorSelect()
	a.manager.SetHideUnmatched(false)
	a.manager.HideGridPointer(ModeGrid)
	a.manager.Hide()
	a.manager.SwitchTo(ModeIdle)
	a.subgridDrawn.Store(false)

	return nil
}

// SetActiveScreen sets the display that screen-local content is drawn on.
func (a *Adapter) SetActiveScreen(screen image.Rectangle) {
	if a.released() {
		return
	}

	a.manager.SetActiveScreen(screen)
}

// Flush commits everything drawn since the last flush.
func (a *Adapter) Flush() {
	if a.released() {
		return
	}

	a.manager.Flush()
}

// DrawHintSearch draws the hint search input over the hints frame, placed from
// the resolved Style and search.Screen.
//
// An anchor the overlay can't place returns CodeNotSupported and draws
// nothing. The handler degrades quietly and search still works, so the warning
// is logged here.
func (a *Adapter) DrawHintSearch(search ports.HintSearch) error {
	if a.releasedReporting("DrawHintSearch") {
		return nil
	}

	style := ResolvedStyle(a.styles)

	frame, frameErr := searchInputFrame(style.HintSearchLayout, search.Screen)
	if frameErr != nil {
		a.logger.Warn(
			"Hint search input anchor not placed by the overlay",
			zap.String("position", style.HintSearchLayout.Position),
		)

		return frameErr
	}

	drawErr := a.manager.DrawHintSearchInput(
		search.Query,
		search.ResultCount,
		frame,
		style.HintSearchInput,
	)
	if drawErr != nil {
		if derrors.IsNotSupported(drawErr) {
			return drawErr
		}

		return derrors.Wrap(drawErr, derrors.CodeOverlayFailed, "failed to draw hint search input")
	}

	return nil
}

// HideHintSearch takes the search input off the screen.
func (a *Adapter) HideHintSearch() {
	if a.released() {
		return
	}

	a.manager.HideHintSearchInput()
}

// VimStatusBar returns the strip at the bottom of region used by vim's status
// bar. Empty after Destroy.
func (a *Adapter) VimStatusBar(region image.Rectangle) image.Rectangle {
	if a.released() {
		return image.Rectangle{}
	}

	style := ResolvedStyle(a.styles).Vim
	if scaler, ok := a.manager.(manager.VimScaler); ok {
		style = manager.ScaleVimStyle(style, scaler.VimScale(region))
	}

	return manager.VimStatusBar(region, style)
}

// UpdateGridMatches narrows the grid on screen to a prefix.
func (a *Adapter) UpdateGridMatches(prefix string) {
	if a.released() {
		return
	}

	a.manager.UpdateGridMatches(prefix)
}

// SetGridHideUnmatched sets whether cells that stop matching are hidden.
func (a *Adapter) SetGridHideUnmatched(hide bool) {
	if a.released() {
		return
	}

	a.manager.SetHideUnmatched(hide)
}

// ShowGridSubgrid opens the subgrid inside cell and places the virtual pointer
// in the same call, so picking a cell costs one repaint (#1492). The appearance
// comes from the resolved Style.
func (a *Adapter) ShowGridSubgrid(cell *domainGrid.Cell, pointer ports.GridPointer) {
	if a.released() {
		return
	}

	style := ResolvedStyle(a.styles)

	a.manager.ShowSubgrid(cell, style.Grid, gridSurfacePointer(pointer, style.VirtualPointer))
	a.subgridDrawn.Store(true)
}

// UpdateGridPointer shows or hides the virtual pointer on a grid mode's
// surface. Appearance comes from the resolved Style.
func (a *Adapter) UpdateGridPointer(mode domain.Mode, pointer ports.GridPointer) {
	if a.released() {
		return
	}

	surface, surfaceErr := overlayMode(mode)
	if surfaceErr != nil {
		a.logger.Debug("Grid pointer names no mode this adapter draws",
			zap.String("mode", domain.ModeString(mode)))

		return
	}

	if !pointer.Visible {
		a.manager.HideGridPointer(surface)

		return
	}

	a.manager.DrawGridPointer(
		surface,
		pointer.Position,
		pointerAppearance(ResolvedStyle(a.styles).VirtualPointer),
	)
}

// frameSurface returns the overlay mode for a frame. Declared modes all share
// domain.ModeCustom, so their surface is the declared name, which the
// indicator label is looked up by.
func frameSurface(frame ports.Frame) (Mode, error) {
	if custom, isCustom := frame.(ports.CustomFrame); isCustom {
		return Mode(custom.Name), nil
	}

	return overlayMode(frame.Mode())
}

// overlayMode maps a domain mode to the overlay mode of the same spelling.
// An unknown mode returns CodeNotSupported.
func overlayMode(mode domain.Mode) (Mode, error) {
	name := domain.ModeString(mode)
	if name == domain.UnknownMode {
		return ModeIdle, derrors.New(
			derrors.CodeNotSupported,
			"overlay frame names no mode this adapter knows",
		)
	}

	return Mode(name), nil
}

// contextAlive returns CodeContextCanceled if ctx is done.
func contextAlive(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return derrors.Wrap(ctx.Err(), derrors.CodeContextCanceled, "operation canceled")
	default:
		return nil
	}
}

// DrawModeIndicator draws the mode indicator at x, y.
func (a *Adapter) DrawModeIndicator(x, y int) {
	if a.released() {
		return
	}

	a.manager.DrawModeIndicator(x, y)
}

// DrawStickyModifiersIndicator draws the sticky modifiers indicator at x, y.
func (a *Adapter) DrawStickyModifiersIndicator(x, y int, symbols string) {
	if a.released() {
		return
	}

	a.manager.DrawStickyModifiersIndicator(x, y, symbols)
}

// DrawVirtualPointer draws the virtual pointer with the resolved Style.
func (a *Adapter) DrawVirtualPointer(posX, posY int) {
	if a.released() {
		return
	}

	style := ResolvedStyle(a.styles).VirtualPointer

	a.manager.DrawVirtualPointer(posX, posY, style.FontSize, style.FillColor)
}

// ShowIndicator makes an indicator visible.
func (a *Adapter) ShowIndicator(indicator ports.Indicator) {
	if a.released() {
		return
	}

	a.manager.ShowIndicator(indicator)
}

// HideIndicator hides an indicator and clears its content.
func (a *Adapter) HideIndicator(indicator ports.Indicator) {
	if a.released() {
		return
	}

	a.manager.HideIndicator(indicator)
}

// ResizeIndicatorToActiveScreen sizes an indicator to the active display.
func (a *Adapter) ResizeIndicatorToActiveScreen(indicator ports.Indicator) {
	if a.released() {
		return
	}

	a.manager.ResizeIndicatorToActiveScreen(indicator)
}

// DrawMouseActionIndicator draws a mouse action indicator.
func (a *Adapter) DrawMouseActionIndicator(
	point image.Point,
	style ports.MouseActionIndicatorStyle,
) {
	if a.released() {
		return
	}

	a.manager.DrawMouseActionIndicator(point, style)
}

// IsVisible reports whether any overlay is visible. False after Destroy.
func (a *Adapter) IsVisible() bool {
	if a.released() {
		return false
	}

	return a.manager.Mode() != ModeIdle
}

// Refresh resizes the overlay to the active screen.
func (a *Adapter) Refresh(ctx context.Context) error {
	if a.releasedReporting("Refresh") {
		return nil
	}

	err := contextAlive(ctx)
	if err != nil {
		return err
	}

	a.logger.Debug("Refreshing overlay")
	a.manager.ResizeToActiveScreen()
	a.logger.Debug("Overlay refreshed")

	return nil
}

// ApplyConfig re-resolves all Styles from cfg and pushes cfg to the render
// components. A config reload calls only this.
func (a *Adapter) ApplyConfig(cfg *config.Config) {
	if a.released() || a.styles == nil {
		return
	}

	a.styles.Apply(cfg)
}

// RefreshStyles re-resolves the Styles against the held config, for light and
// dark changes.
func (a *Adapter) RefreshStyles() {
	if a.released() || a.styles == nil {
		return
	}

	a.styles.Refresh()
}

// SetHiddenInScreenShare sets whether the overlay is hidden from screen
// captures. Backends that can't do it ignore it.
func (a *Adapter) SetHiddenInScreenShare(hidden bool) {
	if a.released() {
		return
	}

	a.manager.SetSharingType(hidden)
}

// Destroy releases the overlay. Safe to call twice.
//
// The flag is set before the release, so later calls no-op. A call already
// past the check isn't waited for, since that would need a lock on every draw.
// App.Cleanup stops the event tap first so no queued key draws during this.
//
// SetHiddenInScreenShare arrives on a separate goroutine (AppState notifies
// each subscriber with `go`). The darwin manager serializes it with shareMu
// (darwin/manager.go). Windows ignores a destroyed window. Linux no-ops.
func (a *Adapter) Destroy() {
	if !a.destroyed.CompareAndSwap(false, true) {
		<-a.teardownDone

		return
	}

	defer close(a.teardownDone)

	a.manager.Destroy()
}

// OverlayCapabilities reports the live backend's support state for neru
// doctor. A manager that can't report counts as supported. After Destroy it
// reports stub.
func (a *Adapter) OverlayCapabilities() ports.FeatureCapability {
	if a.released() {
		return ports.FeatureCapability{
			Status: ports.FeatureStatusStub,
			Detail: "the overlay has been destroyed",
		}
	}

	if reporter, ok := a.manager.(CapabilityReporter); ok {
		return reporter.OverlayCapabilities()
	}

	return ports.FeatureCapability{Status: ports.FeatureStatusSupported}
}

// Health checks if the overlay manager is responsive. After Destroy it
// returns CodeNotSupported.
func (a *Adapter) Health(_ context.Context) error {
	if a.released() {
		return derrors.New(derrors.CodeNotSupported, "the overlay has been destroyed")
	}

	if reporter, ok := a.manager.(CapabilityReporter); ok {
		capability := reporter.OverlayCapabilities()
		if !capability.Supported() {
			return derrors.New(derrors.CodeNotSupported, capability.Detail)
		}
	}

	return nil
}

// released reports whether Destroy has run.
func (a *Adapter) released() bool {
	return a.destroyed.Load()
}

// releasedReporting is released plus a debug log, for methods that return an
// error. They return nil after Destroy, so the log records the skip.
func (a *Adapter) releasedReporting(call string) bool {
	if !a.released() {
		return false
	}

	a.logger.Debug("Overlay call ignored: the overlay has been destroyed",
		zap.String("call", call))

	return true
}

// drawKind says whether a draw brings a frame up or repaints one on screen.
type drawKind int

const (
	// transitionDraw is the first draw of a frame, after the window sequence.
	transitionDraw drawKind = iota
	// updateDraw repaints a frame already on screen.
	updateDraw
)

// draw converts a frame's domain values to render models with the resolved
// Style and draws them.
func (a *Adapter) draw(frame ports.Frame, kind drawKind) error {
	switch drawn := frame.(type) {
	case ports.HintsFrame:
		return a.drawHints(drawn)
	case ports.GridFrame:
		return a.drawGrid(drawn, kind)
	case ports.RecursiveGridFrame:
		return a.drawRecursiveGrid(drawn, kind)
	case ports.BisectFrame:
		return a.drawBisect(drawn, kind)
	case ports.MonitorSelectFrame:
		return a.drawMonitorSelect(drawn)
	case ports.ScrollFrame:
		return a.drawScroll(kind)
	case ports.VimFrame:
		return a.drawVim(drawn)
	default:
		return derrors.New(derrors.CodeNotSupported, "overlay frame cannot be drawn")
	}
}

// drawHints draws the frame's hint labels, converted from global to screen
// local coordinates.
func (a *Adapter) drawHints(frame ports.HintsFrame) error {
	origin := frame.Screen.Min

	drawn := make([]*overlayHints.Hint, len(frame.Hints))
	for index, label := range frame.Hints {
		drawn[index] = overlayHints.NewHint(
			label.Label(),
			image.Point{
				X: label.Position().X - origin.X,
				Y: label.Position().Y - origin.Y,
			},
			label.Bounds().Size(),
			label.MatchedPrefix(),
		)
	}

	drawErr := a.manager.DrawHintsWithStyle(drawn, ResolvedStyle(a.styles).Hints)
	if drawErr != nil {
		// Pass CodeNotSupported through so the caller can degrade.
		if derrors.IsNotSupported(drawErr) {
			return drawErr
		}

		return derrors.Wrap(drawErr, derrors.CodeOverlayFailed, "failed to draw hints")
	}

	return nil
}

// drawGrid draws the grid's cells. It clears first on a transition or when a
// subgrid is up, since the backend's incremental path can't diff a subgrid
// away. Otherwise it doesn't clear, because on Linux that blinks out the mode
// and sticky modifier badges until the next poll.
func (a *Adapter) drawGrid(frame ports.GridFrame, kind drawKind) error {
	if frame.Grid == nil {
		return derrors.New(derrors.CodeNotSupported, "grid frame carries no grid")
	}

	if a.subgridDrawn.Swap(false) || kind == transitionDraw {
		a.manager.Clear()
	}

	drawErr := a.manager.DrawGrid(frame.Grid, frame.Input, ResolvedStyle(a.styles).Grid)
	if drawErr != nil {
		if derrors.IsNotSupported(drawErr) {
			return drawErr
		}

		return derrors.Wrap(drawErr, derrors.CodeOverlayFailed, "failed to draw grid")
	}

	return nil
}

// drawRecursiveGrid draws the region and the virtual pointer. The backend
// animates from its last bounds, so a transition clears first to avoid zooming
// out of the previous activation's region. Redraws don't clear.
func (a *Adapter) drawRecursiveGrid(frame ports.RecursiveGridFrame, kind drawKind) error {
	if kind == transitionDraw {
		a.manager.Clear()
	}

	style := ResolvedStyle(a.styles)

	drawErr := a.manager.DrawRecursiveGrid(
		frame.Bounds,
		frame.Depth,
		frame.Layout.Keys,
		frame.Layout.Dimensions,
		frame.NextLayout.Keys,
		frame.NextLayout.Dimensions,
		style.RecursiveGrid,
		gridSurfacePointer(frame.Pointer, style.VirtualPointer),
	)
	if drawErr != nil {
		if derrors.IsNotSupported(drawErr) {
			return drawErr
		}

		return derrors.Wrap(drawErr, derrors.CodeOverlayFailed, "failed to draw recursive grid")
	}

	return nil
}

// drawBisect draws the region in four quadrants with the virtual pointer.
// Clears on transition for the same reason as drawRecursiveGrid.
func (a *Adapter) drawBisect(frame ports.BisectFrame, kind drawKind) error {
	if kind == transitionDraw {
		a.manager.Clear()
	}

	style := ResolvedStyle(a.styles)

	drawErr := a.manager.DrawBisect(
		frame.Bounds,
		frame.Depth,
		frame.Keys,
		style.Bisect,
		gridSurfacePointer(frame.Pointer, style.VirtualPointer),
	)
	if drawErr != nil {
		if derrors.IsNotSupported(drawErr) {
			return drawErr
		}

		return derrors.Wrap(drawErr, derrors.CodeOverlayFailed, "failed to draw bisect")
	}

	return nil
}

// drawMonitorSelect draws the monitor picker through the optional
// MonitorSelector capability. Without it, CodeNotSupported stops the mode from
// activating.
func (a *Adapter) drawMonitorSelect(frame ports.MonitorSelectFrame) error {
	selector, capable := a.manager.(MonitorSelector)
	if !capable {
		return derrors.New(
			derrors.CodeNotSupported,
			"monitor_select overlay is unavailable on this backend",
		)
	}

	if len(frame.Targets) == 0 {
		a.hideMonitorSelect()

		return nil
	}

	targets := make([]MonitorSelectTarget, len(frame.Targets))
	for index, target := range frame.Targets {
		targets[index] = MonitorSelectTarget{
			Bounds:           target.Bounds,
			Label:            target.Label,
			Subtitle:         target.Name,
			Selected:         target.Selected,
			MatchedPrefixLen: target.MatchedPrefixLen,
		}
	}

	drawErr := selector.DrawMonitorSelect(targets, ResolvedStyle(a.styles).MonitorSelect)
	if drawErr != nil {
		if derrors.IsNotSupported(drawErr) {
			return drawErr
		}

		return derrors.Wrap(drawErr, derrors.CodeOverlayFailed, "failed to draw monitor_select")
	}

	a.monitorSelectDrawn.Store(true)

	return nil
}

// drawVim draws the vim surface through the optional VimDrawer capability.
// Without it, CodeNotSupported stops the mode from activating. Converts global
// coordinates to screen local.
func (a *Adapter) drawVim(frame ports.VimFrame) error {
	drawer, capable := a.manager.(VimDrawer)
	if !capable {
		return derrors.New(derrors.CodeNotSupported, "vim overlay is unavailable on this backend")
	}

	origin := frame.Screen.Min
	local := func(rects []image.Rectangle) []image.Rectangle {
		out := make([]image.Rectangle, len(rects))
		for index, rect := range rects {
			out[index] = rect.Sub(origin)
		}

		return out
	}

	drawErr := drawer.DrawVim(VimScene{
		Region:      frame.Region.Sub(origin),
		Cursor:      frame.Cursor.Sub(origin),
		Pending:     frame.Pending,
		Selection:   local(frame.Selection),
		Matches:     local(frame.Matches),
		Current:     frame.Current,
		Container:   frame.Container.Sub(origin),
		Block:       frame.Block.Sub(origin),
		Mode:        frame.Status.Mode,
		ModeKind:    vimModeKind(frame.Status.Kind),
		Status:      frame.Status.Text,
		StatusRight: frame.Status.Right,
		StatusTyped: frame.Status.Typed,
		Lens:        [3]string{frame.Lens.Before, frame.Lens.At, frame.Lens.After},
		Labels:      vimLabels(frame.Labels, origin),
		Notice:      frame.Notice,
	}, ResolvedStyle(a.styles).Vim)
	if drawErr != nil {
		if derrors.IsNotSupported(drawErr) {
			return drawErr
		}

		return derrors.Wrap(drawErr, derrors.CodeOverlayFailed, "failed to draw vim")
	}

	return nil
}

// vimModeKind maps a port mode kind to the status bar chip's kind.
func vimModeKind(kind ports.VimModeKind) VimModeKind {
	switch kind {
	case ports.VimModeNormal:
		return manager.VimModeNormal
	case ports.VimModeVisual:
		return manager.VimModeVisual
	case ports.VimModeOther:
		return manager.VimModeOther
	default:
		return manager.VimModeOther
	}
}

// vimLabels moves jump labels into screen-local space.
func vimLabels(labels []ports.VimLabel, origin image.Point) []VimLabel {
	out := make([]VimLabel, len(labels))
	for index, label := range labels {
		out[index] = VimLabel{Text: label.Text, Bounds: label.Bounds.Sub(origin)}
	}

	return out
}

// clearSurfacesTheFrameDoesNotOwn hides the monitor picker unless the frame is
// monitor select. Its panels are separate windows that a transition draw
// doesn't clear, and scroll is entered without ClearFrame.
func (a *Adapter) clearSurfacesTheFrameDoesNotOwn(frame ports.Frame) {
	if frame.Mode() == domain.ModeMonitorSelect {
		return
	}

	a.hideMonitorSelect()
}

// hideMonitorSelect hides the monitor picker if this adapter drew it.
func (a *Adapter) hideMonitorSelect() {
	if !a.monitorSelectDrawn.Swap(false) {
		return
	}

	if selector, capable := a.manager.(MonitorSelector); capable {
		selector.HideMonitorSelect()
	}
}

// drawScroll has no content to draw. On transition it clears the shared
// surface so the previous mode's content doesn't linger.
func (a *Adapter) drawScroll(kind drawKind) error {
	if kind == transitionDraw {
		a.manager.Clear()
		a.manager.ClearCache()
	}

	return nil
}

// gridSurfacePointer combines the caller's pointer position with the resolved
// pointer appearance.
func gridSurfacePointer(
	pointer ports.GridPointer,
	style VirtualPointerStyle,
) overlayRecursiveGrid.VirtualPointerState {
	if !pointer.Visible {
		return overlayRecursiveGrid.VirtualPointerState{}
	}

	return overlayRecursiveGrid.VirtualPointerState{
		Visible:   true,
		Position:  pointer.Position,
		Size:      style.FontSize,
		FillColor: style.FillColor,
		Char:      style.Char,
		FontName:  style.FontFamily,
	}
}

// searchInputFrame places the search input on screen from the layout, clamped
// to the display.
//
// Every anchor in config.SearchInputPositions() needs a branch. Any other
// value, including "", returns CodeNotSupported. The validator rejects an
// unset anchor (config/search_input_position.go), so "" only comes from an
// unresolved Style.
func searchInputFrame(
	layout SearchInputLayout,
	screen image.Rectangle,
) (overlayHints.SearchInputFrame, error) {
	screenWidth := screen.Dx()
	screenHeight := screen.Dy()

	width := layout.Width
	if screenWidth > 0 && width > screenWidth {
		width = screenWidth
	}

	height := layout.Height
	xOffset := layout.XOffset
	yOffset := layout.YOffset

	centered := (screenWidth-width)/config.DefaultSearchInputCenterDivisor + layout.XOffset

	switch layout.Position {
	case config.SearchInputPositionTopLeft:
		// The insets are the position.
	case config.SearchInputPositionTopCenter:
		xOffset = centered
	case config.SearchInputPositionTopRight:
		xOffset = screenWidth - width - layout.XOffset
	case config.SearchInputPositionCenter:
		xOffset = centered
		yOffset = (screenHeight-height)/config.DefaultSearchInputCenterDivisor + layout.YOffset
	case config.SearchInputPositionBottomLeft:
		yOffset = screenHeight - height - layout.YOffset
	case config.SearchInputPositionBottomCenter:
		xOffset = centered
		yOffset = screenHeight - height - layout.YOffset
	case config.SearchInputPositionBottomRight:
		xOffset = screenWidth - width - layout.XOffset
		yOffset = screenHeight - height - layout.YOffset
	default:
		return overlayHints.SearchInputFrame{}, derrors.New(
			derrors.CodeNotSupported,
			"hint search input anchor is not placed by the overlay",
		)
	}

	xOffset = max(xOffset, 0)
	yOffset = max(yOffset, 0)

	if screenWidth > 0 && xOffset+width > screenWidth {
		xOffset = screenWidth - width
	}

	if screenHeight > 0 && yOffset+height > screenHeight {
		yOffset = screenHeight - height
	}

	return overlayHints.NewSearchInputFrame(image.Point{X: xOffset, Y: yOffset}, width), nil
}

var _ ports.OverlayPort = (*Adapter)(nil)
