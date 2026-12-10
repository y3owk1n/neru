//go:build linux && cgo

package linux

import (
	"image"
	"math"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/y3owk1n/neru/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/badge"
	gridcomponent "github.com/y3owk1n/neru/internal/adapter/overlay/render/grid"
	hintscomponent "github.com/y3owk1n/neru/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/internal/adapter/overlay/render/motion"
	recursivegridcomponent "github.com/y3owk1n/neru/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/internal/domain"
	domainGrid "github.com/y3owk1n/neru/internal/domain/grid"
	"github.com/y3owk1n/neru/internal/domain/recursivegrid"
	"github.com/y3owk1n/neru/internal/ports"
)

// overlaySurface is what a Linux backend gives the shared drawing code:
// buffers, HiDPI scale and window lifecycle. Primitives take Go types and do
// their own C marshaling, so sharedOverlay never touches cgo.
type overlaySurface interface {
	// alive reports whether the native handle is still open. Drawing through
	// a closed one is a nil dereference inside cgo.
	alive() bool

	// surfaceScale is the HiDPI factor for fonts, strokes and text sized
	// geometry. X11 probes Xft.dpi, Wayland reports 1.
	surfaceScale() float64

	// ensureBuffers prepares the drawing target without selecting it
	// (Wayland's setup_buffers, a no-op on X11). Some paths call it without
	// selecting a frame after.
	ensureBuffers()

	// beginFrame makes a target current. False means skip the frame. Wayland
	// retries once with a sync, X11 always succeeds.
	beginFrame() bool

	// surfaceClear clears the current target without selecting a buffer.
	surfaceClear()

	// clearFrame clears inside an animation frame. Double buffered on X11,
	// plain on Wayland.
	clearFrame()

	surfaceClearRect(rect image.Rectangle)
	surfaceFlush()
	surfaceHide()

	// showIndicator maps the click indicator surface before its animation.
	// Wayland does it under the render lock with keyboard capture off.
	showIndicator()

	// finishIndicator unmaps the indicator after its animation. Caller holds
	// the render lock. X11 also clears. Wayland must not clear an unselected
	// buffer.
	finishIndicator()

	// syncBeforeAnimation flushes display work before a grid animation
	// (Wayland sync, a no-op on X11).
	syncBeforeAnimation()

	rectPrim(bounds image.Rectangle, fill, border uint32, lineWidth float64)
	roundedRectPrim(bounds image.Rectangle, radius float64, fill, border uint32, lineWidth float64)
	hintBadgePrim(
		badgeRect image.Rectangle, radius float64, edge int, arrow badge.HintArrow,
		fill, border uint32, lineWidth float64,
	)
	// textPrim draws text centered on centerX, centerY. Its leading bytes
	// matched, a prefix of text, draw in matchedColor.
	textPrim(
		text, matched, fontFamily string,
		centerX, centerY, fontSize float64, color, matchedColor uint32, bold bool,
	)

	// badgePrim shows an indicator badge in slot on a separate surface with
	// its top left at corner. hideBadgePrim removes it. Neither touches the
	// overlay, so change tracking skips them.
	badgePrim(slot int, corner image.Point, look badgeLook) badgeOutcome
	hideBadgePrim(slot int)
}

// badgeLook is everything an indicator badge's pixels depend on. Units are
// logical pixels on Wayland and device pixels on X11.
type badgeLook struct {
	width, height int
	// pad is the transparent margin that fits the badge's stroke.
	pad         int
	fill        uint32
	stroke      uint32
	strokeWidth float64
	radius      float64
	textColor   uint32
	fontSize    float64
	bold        bool
	text        string
	family      string
}

// changeTrackedSurface commits only on change, since the indicator tick
// flushes 60 times a second. Primitives that change a pixel or switch buffers
// mark it changed. It also tracks whether the surface is empty and where it
// was drawn on since the last clear. Caller holds the render lock.
type changeTrackedSurface struct {
	overlaySurface

	changed bool
	drawn   bool
	// marks includes at least every pixel drawn since the last clear, in global
	// pixels. A partial clear keeps them. Overcovering is harmless.
	marks []image.Rectangle
}

const (
	// maxMarks caps the kept rectangles. Past it they fold into their union.
	maxMarks = 64
	// textHalves splits a text mark's width either side of its center.
	textHalves = 2
)

// mark records that bounds was drawn on.
func (s *changeTrackedSurface) mark(bounds image.Rectangle) {
	s.changed, s.drawn = true, true

	if len(s.marks) < maxMarks {
		s.marks = append(s.marks, bounds)

		return
	}

	union := bounds
	for _, marked := range s.marks {
		union = union.Union(marked)
	}

	s.marks = append(s.marks[:0], union)
}

// markShape records a filled shape as its bounds and an outline as its four
// edges, each as thick as the larger of the stroke and the corner curve.
func (s *changeTrackedSurface) markShape(
	bounds image.Rectangle,
	fill uint32,
	radius, lineWidth float64,
) {
	edge := int(math.Ceil(lineWidth))
	if fill>>alphaShift != 0 {
		s.mark(bounds.Inset(-edge))

		return
	}

	outer := bounds.Inset(-edge)
	thick := edge + int(math.Ceil(radius))

	s.mark(image.Rect(outer.Min.X, outer.Min.Y, outer.Max.X, outer.Min.Y+thick))
	s.mark(image.Rect(outer.Min.X, outer.Max.Y-thick, outer.Max.X, outer.Max.Y))
	s.mark(image.Rect(outer.Min.X, outer.Min.Y, outer.Min.X+thick, outer.Max.Y))
	s.mark(image.Rect(outer.Max.X-thick, outer.Min.Y, outer.Max.X, outer.Max.Y))
}

// drawnOn returns where the surface was drawn on since it was last cleared.
func (s *changeTrackedSurface) drawnOn() []image.Rectangle {
	return slices.Clone(s.marks)
}

func (s *changeTrackedSurface) beginFrame() bool {
	s.changed, s.drawn = true, true

	return s.overlaySurface.beginFrame()
}

func (s *changeTrackedSurface) surfaceClear() {
	s.changed, s.drawn, s.marks = true, false, s.marks[:0]
	s.overlaySurface.surfaceClear()
}

func (s *changeTrackedSurface) clearFrame() {
	s.changed, s.drawn, s.marks = true, false, s.marks[:0]
	s.overlaySurface.clearFrame()
}

func (s *changeTrackedSurface) surfaceClearRect(rect image.Rectangle) {
	s.changed = true
	s.overlaySurface.surfaceClearRect(rect)
}

func (s *changeTrackedSurface) rectPrim(
	bounds image.Rectangle,
	fill, border uint32,
	lineWidth float64,
) {
	s.markShape(bounds, fill, 0, lineWidth)
	s.overlaySurface.rectPrim(bounds, fill, border, lineWidth)
}

func (s *changeTrackedSurface) roundedRectPrim(
	bounds image.Rectangle, radius float64, fill, border uint32, lineWidth float64,
) {
	s.markShape(bounds, fill, radius, lineWidth)
	s.overlaySurface.roundedRectPrim(bounds, radius, fill, border, lineWidth)
}

func (s *changeTrackedSurface) hintBadgePrim(
	badgeRect image.Rectangle, radius float64, edge int, arrow badge.HintArrow,
	fill, border uint32, lineWidth float64,
) {
	// The arrow extends past the badge, by less than the badge is tall.
	s.mark(badgeRect.Inset(-badgeRect.Dy() - int(math.Ceil(lineWidth))))
	s.overlaySurface.hintBadgePrim(badgeRect, radius, edge, arrow, fill, border, lineWidth)
}

func (s *changeTrackedSurface) textPrim(
	text, matched, fontFamily string,
	centerX, centerY, fontSize float64, color, matchedColor uint32, bold bool,
) {
	// Glyphs overshoot their measured box, so pad by half a font size wide
	// and double the height.
	halfWidth := float64(
		badge.TextWidth(text, fontFamily, fontSize, bold),
	)/textHalves + fontSize/textHalves
	s.mark(image.Rect(
		int(math.Floor(centerX-halfWidth)), int(math.Floor(centerY-fontSize)),
		int(math.Ceil(centerX+halfWidth)), int(math.Ceil(centerY+fontSize)),
	))
	s.overlaySurface.textPrim(
		text, matched, fontFamily, centerX, centerY, fontSize, color, matchedColor, bold,
	)
}

func (s *changeTrackedSurface) surfaceFlush() {
	if !s.changed {
		return
	}

	s.changed = false
	s.overlaySurface.surfaceFlush()
}

// showsNothing reports whether the last committed frame is empty.
func (s *changeTrackedSurface) showsNothing() bool {
	return !s.drawn && !s.changed
}

// sharedOverlay is the backend independent half of a Linux overlay: drawing,
// layout, animation and the methods the manager calls. X11 and Wayland embed
// it, so the manager must nil check before dispatch (../AGENTS.md).
type sharedOverlay struct {
	srf overlaySurface

	currentPrefix  string
	hideUnmatched  bool
	currentSubgrid *domainGrid.Cell
	sublayerKeys   string
	cachedGrid     *domainGrid.Grid
	cachedStyle    gridcomponent.Style

	// gridPointer is grid mode's pointer stand-in, painted with the cells on
	// every repaint. The zero value is off screen.
	gridPointer recursivegridcomponent.VirtualPointerState

	// originOffset is the active screen's top left in global device pixels.
	// Screen local content (grid, recursive grid, hints, the search badge)
	// gets it added. Absolute draws (indicator badges, monitor_select, click
	// indicator) don't.
	originOffset image.Point

	// activeScreen is the active screen in the overlay's global coordinates
	// (device pixels on X11, logical on Wayland). Indicator badges stay inside it.
	activeScreen image.Rectangle

	// lastHints is the last painted hint set. Badge and hints share one Cairo
	// target, so hiding the badge repaints the hints. Clearing a rectangle
	// would cut into them. clear() and hide() drop it (`Adapter.ClearFrame`).
	lastHints      []*hintscomponent.Hint
	lastHintStyle  hintscomponent.StyleMode
	lastHintOffset badge.HintOffset

	// renderMu serializes rendering with the manager, and on Wayland with the
	// keyboard poller. It belongs to the manager, which holds it across
	// synchronous draws. Only animation goroutines lock it here.
	renderMu *sync.Mutex

	cancelMu         sync.Mutex
	animStop         chan struct{}
	animDone         chan struct{}
	hasLast          bool
	lastBounds       image.Rectangle
	lastDepth        int
	lastRects        []image.Rectangle
	currentAnimRects []image.Rectangle
	// animSettled says the transition that painted currentAnimRects reached
	// its last frame. An unsettled one is continued.
	animSettled bool
	// animPointer is where the last transition frame drew the virtual pointer,
	// and lastPointer where the last settled frame did. The zoom moves it from
	// one of them to its new spot.
	animPointer image.Point
	lastPointer recursivegridcomponent.VirtualPointerState
}

// The exported methods below are what the manager calls. Only Flush calls C.
// Show, Resize and Destroy are per backend. Each checks drawable, but the
// manager must catch a nil backend (../AGENTS.md).

func (o *sharedOverlay) Hide() {
	if !o.drawable() {
		return
	}

	o.hide()
}

func (o *sharedOverlay) Clear() {
	if !o.drawable() {
		return
	}

	o.clear()
}

func (o *sharedOverlay) UpdateGridMatches(prefix string) {
	if !o.drawable() {
		return
	}

	o.updateGridMatches(prefix)
}

// ShowSubgrid opens the finer grid inside one cell, with the pointer the same
// keystroke moved (#1492). The pointer is recorded after the nil cell check,
// so a cell-less call can't trip SetGridPointer's equality guard.
func (o *sharedOverlay) ShowSubgrid(
	cell *domainGrid.Cell,
	_ gridcomponent.Style,
	pointer recursivegridcomponent.VirtualPointerState,
) {
	if cell == nil {
		return
	}

	o.gridPointer = pointer

	if !o.drawable() {
		return
	}

	o.showSubgrid(cell)
}

// SetHideUnmatched only sets a field, so it skips drawable.
func (o *sharedOverlay) SetHideUnmatched(hide bool) {
	o.hideUnmatched = hide
}

func (o *sharedOverlay) DrawGrid(g *domainGrid.Grid, input string, style gridcomponent.Style) {
	if !o.drawable() || g == nil {
		return
	}

	o.drawGrid(g, input, style)
}

// SetGridPointer records grid mode's pointer and repaints the grid surface to
// show or hide it. The record is kept without a surface for the next repaint.
// An unchanged state paints nothing, since grid mode sets it every keystroke.
// It repaints the whole surface (see lastHints).
func (o *sharedOverlay) SetGridPointer(pointer recursivegridcomponent.VirtualPointerState) {
	if pointer == o.gridPointer {
		return
	}

	o.gridPointer = pointer

	if !o.drawable() {
		return
	}

	o.redrawGrid()
}

func (o *sharedOverlay) DrawRecursiveGridWithSubKeyPreview(
	bounds image.Rectangle,
	depth int,
	keys string,
	dims domain.GridDimensions,
	nextKeys string,
	nextDims domain.GridDimensions,
	style recursivegridcomponent.Style,
	virtualPointer recursivegridcomponent.VirtualPointerState,
	animEnabled bool,
	animDurationMS int,
) {
	if !o.drawable() || bounds.Empty() || dims.Cols <= 0 || dims.Rows <= 0 {
		return
	}

	o.drawRecursiveGridWithSubKeyPreview(
		bounds, depth, keys, dims,
		nextKeys, nextDims,
		style, virtualPointer, animEnabled, animDurationMS,
	)
}

// DrawBadge shows an indicator badge in slot and reports what that came to.
func (o *sharedOverlay) DrawBadge(
	slot int,
	posX, posY int,
	text string,
	colors overlayColors,
	style overlayBadgeStyle,
) badgeOutcome {
	if !o.drawable() || text == "" {
		return badgeNotShown
	}

	return o.drawBadge(slot, posX, posY, text, colors, style)
}

// HideBadge takes the indicator badge in slot off the screen.
func (o *sharedOverlay) HideBadge(slot int) {
	if !o.drawable() {
		return
	}

	o.srf.hideBadgePrim(slot)
}

// Flush is the only delegate that calls C.
func (o *sharedOverlay) Flush() {
	if !o.drawable() {
		return
	}

	o.srf.surfaceFlush()
}

func (o *sharedOverlay) DrawMonitorSelect(
	targets []manager.MonitorSelectTarget,
	style manager.MonitorSelectStyle,
) {
	if !o.drawable() {
		return
	}

	o.drawMonitorSelect(targets, style)
}

// DrawVim replaces the surface with vim mode's scene. The scene is screen
// local and gets the origin offset.
func (o *sharedOverlay) DrawVim(scene manager.VimScene, style manager.VimStyle) {
	if !o.drawable() {
		return
	}

	o.srf.ensureBuffers()
	o.cancelAnimation()
	o.hasLast = false

	if !o.srf.beginFrame() {
		return
	}

	o.srf.surfaceClear()

	// Lay out in device pixels, as Windows does. The draw helpers scale line
	// widths and font sizes again, so they take both in points.
	scale := o.srf.surfaceScale()
	style = manager.ScaleVimStyle(style, scale)

	for _, vimOp := range manager.LayoutVim(scene, style, badge.TextWidth) {
		bounds := o.offset(vimOp.Bounds)

		switch vimOp.Kind {
		case manager.VimOpRect:
			o.drawRect(bounds, vimOp.Fill, vimOp.Border, vimOp.LineWidth)
		case manager.VimOpRoundedRect:
			o.drawRoundedRect(bounds, vimOp.Radius*scale, vimOp.Fill, vimOp.Border, vimOp.LineWidth)
		case manager.VimOpText:
			o.drawTextCentered(
				vimOp.Text,
				bounds,
				vimOp.Family,
				vimOp.FontSize/scale,
				vimOp.Fill,
				vimOp.Bold,
			)
		}
	}

	o.srf.surfaceFlush()
}

func (o *sharedOverlay) DrawHints(
	hintsSlice []*hintscomponent.Hint,
	style hintscomponent.StyleMode,
	offset badge.HintOffset,
) {
	if !o.drawable() {
		return
	}

	o.drawHints(hintsSlice, style, offset)
}

func (o *sharedOverlay) DrawMouseActionIndicator(
	point image.Point,
	style ports.MouseActionIndicatorStyle,
) {
	if !o.drawable() {
		return
	}

	o.drawMouseActionIndicator(point, style)
}

// DrawHintSearchInput paints the hint search badge and returns the rectangle
// it covered, for the hide. Empty means nothing was painted.
func (o *sharedOverlay) DrawHintSearchInput(
	label string,
	frame hintscomponent.SearchInputFrame,
	style hintscomponent.SearchInputStyle,
) image.Rectangle {
	if !o.drawable() {
		return image.Rectangle{}
	}

	return o.drawHintSearchInput(label, frame, style)
}

// HideHintSearchInput takes the badge painted over the given rectangle off the
// surface.
func (o *sharedOverlay) HideHintSearchInput(painted image.Rectangle) {
	if !o.drawable() || painted.Empty() {
		return
	}

	o.hideHintSearchInput(painted)
}

// showsNothing reports that nothing of this overlay is on screen, so a
// capture can skip blanking. Untracked surfaces return false.
func (o *sharedOverlay) showsNothing() bool {
	tracked, ok := o.srf.(*changeTrackedSurface)

	return ok && tracked.showsNothing()
}

// drawnOn returns where this overlay drew since its surface was last cleared,
// in global pixels, or nil when the surface does not keep track.
func (o *sharedOverlay) drawnOn() []image.Rectangle {
	tracked, ok := o.srf.(*changeTrackedSurface)
	if !ok {
		return nil
	}

	return tracked.drawnOn()
}

// setRenderMu wires the render mutex. On Wayland it also protects wl_display
// against the keyboard poller, so wire it before the poller starts. The mode
// overlay gets renderMu and the click indicator gets indicatorRenderMu. They
// must never be the same lock (../AGENTS.md).
func (o *sharedOverlay) setRenderMu(mu *sync.Mutex) {
	o.renderMu = mu
}

// forgetGridPointer drops grid mode's pointer without repainting. Call after
// Clear or Hide so the next repaint doesn't bring it back.
func (o *sharedOverlay) forgetGridPointer() {
	o.gridPointer = recursivegridcomponent.VirtualPointerState{}
}

// drawable reports whether srf is wired and its handle is open. Only the
// constructors wire srf, so test backends without a display have none.
func (o *sharedOverlay) drawable() bool {
	return o.srf != nil && o.srf.alive()
}

func (o *sharedOverlay) hide() {
	o.cancelAnimation()
	o.lastHints = nil
	o.srf.surfaceHide()
}

func (o *sharedOverlay) clear() {
	o.cancelAnimation()
	o.hasLast = false
	o.lastHints = nil
	o.srf.surfaceClear()
}

func (o *sharedOverlay) clearRect(rect image.Rectangle) {
	o.srf.surfaceClearRect(rect)
}

func (o *sharedOverlay) updateGridMatches(prefix string) {
	o.currentPrefix = strings.ToUpper(prefix)
	o.redrawGrid()
}

// showSubgrid replaces the grid surface with the finer grid inside one cell.
// It records currentSubgrid first, since every repaint reads it.
func (o *sharedOverlay) showSubgrid(cell *domainGrid.Cell) {
	o.currentSubgrid = cell

	if !o.paintSubgridSurface(cell) {
		return
	}

	// Dropped only once painted, so a skipped frame leaves both matching the
	// screen. currentSubgrid records what the mode has open, so it's set
	// regardless.
	o.hasLast = false
	o.lastHints = nil
}

// paintSubgridSurface paints the finer grid inside one cell, alone on the
// surface, and reports whether it painted (#1491). No parent cells behind it,
// matching macOS (render/grid/overlay_darwin.go, platform/darwin/overlay_darwin.m).
//
// Call beginFrame before the clear. On Wayland it selects the writable buffer,
// so clearing first wipes the one on screen. Don't use clear(). Its cancel
// deadlocks under renderMu, which callers hold. Manager.ShowSubgrid cancels
// before locking.
func (o *sharedOverlay) paintSubgridSurface(cell *domainGrid.Cell) bool {
	o.srf.ensureBuffers()

	if !o.srf.beginFrame() {
		return false
	}

	o.srf.surfaceClear()
	o.paintSubgridContent(cell)
	o.srf.surfaceFlush()

	return true
}

// paintSubgridContent draws the finer grid inside one cell, with the pointer
// riding the same pass, into a frame the caller has begun and cleared.
func (o *sharedOverlay) paintSubgridContent(cell *domainGrid.Cell) {
	o.drawSubgrid(cell.Bounds(), o.cachedStyle)
	o.paintGridPointer()
}

// paintGridPointer draws grid mode's pointer in the caller's pass, translated
// onto the active monitor.
func (o *sharedOverlay) paintGridPointer() {
	if !o.gridPointer.Visible {
		return
	}

	placed := o.gridPointer
	placed.Position = placed.Position.Add(o.originOffset)

	o.drawVirtualPointer(placed)
}

func (o *sharedOverlay) drawGrid(grid *domainGrid.Grid, input string, style gridcomponent.Style) {
	o.cachedGrid = grid
	o.cachedStyle = style
	o.currentPrefix = strings.ToUpper(input)
	o.currentSubgrid = nil

	o.redrawGrid()
}

func (o *sharedOverlay) drawRecursiveGridWithSubKeyPreview(
	bounds image.Rectangle,
	depth int,
	keys string,
	dims domain.GridDimensions,
	nextKeys string,
	nextDims domain.GridDimensions,
	style recursivegridcomponent.Style,
	virtualPointer recursivegridcomponent.VirtualPointerState,
	animEnabled bool,
	animDurationMS int,
) {
	// Translate bounds and pointer onto the active monitor.
	bounds = o.offset(bounds)
	virtualPointer.Position = virtualPointer.Position.Add(o.originOffset)

	o.srf.ensureBuffers()

	shouldAnimate := animEnabled && animDurationMS > 0 && o.hasLast && depth != o.lastDepth &&
		!o.lastBounds.Empty()

	cellRects := recursivegrid.ComputeGridCells(bounds, dims)

	if shouldAnimate {
		duration := time.Duration(animDurationMS) * time.Millisecond

		continuing := len(o.currentAnimRects) > 0 && !o.animSettled
		fromRects := o.buildFromRects(cellRects, bounds)
		fromPointer := motion.PointerOrigin(
			virtualPointer.Position, o.lastPointer.Position, o.animPointer,
			o.lastPointer.Visible, continuing,
		)
		keyRunes := []rune(strings.ToUpper(keys))
		nextKeyRunes := []rune(strings.ToUpper(nextKeys))

		animStop := make(chan struct{})
		animDone := make(chan struct{})
		o.animStop = animStop
		o.animDone = animDone

		o.startGridAnimation(
			fromRects, cellRects,
			keyRunes, nextKeyRunes,
			nextDims,
			style, virtualPointer, fromPointer, continuing,
			duration, animStop, animDone,
		)
	} else {
		o.clearAndDraw(
			cellRects, keys,
			nextKeys, nextDims,
			style, virtualPointer,
		)
	}

	o.hasLast = true
	o.lastBounds = bounds
	o.lastDepth = depth
	o.lastPointer = virtualPointer
	o.lastRects = make([]image.Rectangle, len(cellRects))
	copy(o.lastRects, cellRects)
}

func (o *sharedOverlay) drawBadge(
	slot int,
	posX, posY int,
	text string,
	colors overlayColors,
	style overlayBadgeStyle,
) badgeOutcome {
	// Don't build the overlay's surfaces here. A badge drawn while hidden
	// would come up stale on the next show.
	scale := o.srf.surfaceScale()

	fontSize := style.fontSize
	if fontSize <= 0 {
		fontSize = 14
	}
	// Size from the scaled font. The manager uses the same factor (Scale()).
	scaledStyle := style
	scaledStyle.fontSize = fontSize * scale
	rect := badgeBounds(posX, posY, text, scaledStyle, scale, o.activeScreen)

	strokeWidth := badgeStrokeWidth(style, scale)
	pad := badgeStrokePad(strokeWidth)

	return o.srf.badgePrim(slot, rect.Min.Sub(image.Pt(pad, pad)), badgeLook{
		width:       rect.Dx(),
		height:      rect.Dy(),
		pad:         pad,
		fill:        colors.background,
		stroke:      colors.border,
		strokeWidth: strokeWidth,
		radius:      badgeRadius(style, rect, scale),
		textColor:   colors.text,
		fontSize:    fontSize * scale,
		bold:        true,
		text:        text,
		family:      style.fontFamily,
	})
}

// drawMonitorSelect draws one labeled panel per monitor, sized from the scaled
// font (see manager.LayoutMonitorSelectPanel).
func (o *sharedOverlay) drawMonitorSelect(
	targets []manager.MonitorSelectTarget,
	style manager.MonitorSelectStyle,
) {
	o.srf.ensureBuffers()
	o.cancelAnimation()
	o.hasLast = false

	if !o.srf.beginFrame() {
		return
	}

	o.srf.surfaceClear()

	paint := style.Paint()
	borderWidth := float64(max(style.BorderWidth, 0))

	for _, target := range targets {
		if target.Bounds.Empty() {
			continue
		}

		if paint.HasBackdrop {
			o.drawRect(target.Bounds, paint.Backdrop, 0, 0)
		}

		// Fit text per monitor, then lay out from the fitted style. The scale
		// is Xft.dpi on X11 and 1 on Wayland, where the compositor scales.
		fitted := style.FittedTo(target, o.srf.surfaceScale())

		panel, labelRect, subtitleRect, radius := manager.LayoutMonitorSelectPanel(
			target.Bounds,
			target.Label,
			target.Subtitle,
			fitted,
			o.srf.surfaceScale(),
		)
		o.drawRoundedRect(panel, radius, paint.Background, paint.Border, borderWidth)

		o.drawTextCentered(
			target.Label,
			labelRect,
			style.FontFamily,
			float64(fitted.FontSize),
			paint.Text,
			true,
		)

		if target.Subtitle != "" {
			// Never empty. Unset falls back to the label's family.
			o.drawTextCentered(
				target.Subtitle, subtitleRect,
				style.SubtitleFontFamily, float64(fitted.SubtitleFontSize), paint.SubtitleText,
				false,
			)
		}
	}

	o.srf.surfaceFlush()
}

// drawHints paints a hint set over the whole surface and stops any animation.
// Must not run with renderMu held (see cancelAnimation). A backstop, since
// callers already cancel via Manager.cancelBackendAnimation.
func (o *sharedOverlay) drawHints(
	hintsSlice []*hintscomponent.Hint,
	style hintscomponent.StyleMode,
	offset badge.HintOffset,
) {
	o.cancelAnimation()
	o.repaintHints(hintsSlice, style, offset)
}

// repaintHints is drawHints without the cancel, for hiding the search badge
// under the render lock.
func (o *sharedOverlay) repaintHints(
	hintsSlice []*hintscomponent.Hint,
	style hintscomponent.StyleMode,
	offset badge.HintOffset,
) {
	o.srf.ensureBuffers()
	o.hasLast = false

	if !o.srf.beginFrame() {
		return
	}

	o.srf.surfaceClear()

	// Set only after commit, so a skipped frame can't leave it stale.
	o.lastHints = hintsSlice
	o.lastHintStyle = style
	o.lastHintOffset = offset

	fontSize := float64(max(style.FontSize(), 1))
	scale := o.srf.surfaceScale()

	for _, hint := range hintsSlice {
		// Translate the screen local element center onto the active monitor.
		pos := hint.Position().Add(o.originOffset)
		if style.BoundaryHighlightEnabled() {
			boundary := badge.CenteredOn(pos, hint.Size().X, hint.Size().Y)
			o.drawRoundedRect(
				boundary,
				badge.ScaledRadius(
					style.BoundaryBorderRadius(), boundary, hintBoundaryAutoRadiusMax, scale,
				),
				badge.ParseHexARGB(style.BoundaryBackgroundColor()),
				badge.ParseHexARGB(style.BoundaryBorderColor()),
				float64(max(style.BoundaryBorderWidth(), 0)),
			)
		}

		label := hint.Label()
		// Size from the scaled font. Position stays in device pixels.
		badgeWidth, badgeHeight := badge.HintSize(
			label,
			badge.TextFont{Family: style.FontFamily(), Size: fontSize * scale, Bold: true},
			style.PaddingX(), style.PaddingY(),
			scale,
		)

		// Cap the radius so an offset badge keeps a flat edge for the tail.
		radius := badge.HintRadius(
			int(badge.ScaledRadius(
				style.BorderRadius(),
				image.Rect(0, 0, badgeWidth, badgeHeight),
				badge.BadgeAutoRadiusCap,
				scale,
			)),
			badgeWidth, offset, scale,
		)

		// Center horizontally on pos and place above, on or below to match
		// macOS. An offset badge gets an arrow back to the target.
		badgeRect, arrow, hasArrow := badge.PlaceHint(
			pos, badgeWidth, badgeHeight, radius, offset, scale,
		)

		fill := badge.ParseHexARGB(style.BackgroundColor())
		border := badge.ParseHexARGB(style.BorderColor())
		borderWidth := float64(max(style.BorderWidth(), 0))

		// Badge and tail draw as one outline so translucent colors don't
		// double up at the joint.
		o.drawHintBadge(
			badgeRect, float64(radius), hintTailEdge(badgeRect, arrow, hasArrow), arrow,
			fill, border, borderWidth,
		)
		o.drawMatchedText(
			label, utf8.RuneCountInString(hint.MatchedPrefix()), badgeRect,
			style.FontFamily(), fontSize,
			badge.ParseHexARGB(style.TextColor()),
			badge.ParseHexARGB(style.MatchedTextColor()),
			true,
		)
	}

	o.srf.surfaceFlush()
}

// drawHintSearchInput paints the search badge over the hints with no buffer
// selection or clear, and flushes immediately to avoid lag. It relies on a
// clearing hints draw before each badge draw (`applyHintSearchFilter`).
func (o *sharedOverlay) drawHintSearchInput(
	label string,
	frame hintscomponent.SearchInputFrame,
	style hintscomponent.SearchInputStyle,
) image.Rectangle {
	o.srf.ensureBuffers()

	fontSize := float64(max(style.FontSize(), 1))

	// Size from the scaled font. The configured width is pixels, unscaled.
	scale := o.srf.surfaceScale()
	box, text := badge.SearchBounds(
		frame.Position(),
		frame.Width(),
		label,
		badge.TextFont{Family: style.FontFamily(), Size: fontSize * scale},
		style.PaddingX(),
		style.PaddingY(),
		scale,
	)
	bounds := o.offset(box)

	o.drawRoundedRect(
		bounds,
		badge.ScaledRadius(style.BorderRadius(), bounds, badge.SearchAutoRadiusCap, scale),
		badge.ParseHexARGB(style.BackgroundColor()),
		badge.ParseHexARGB(style.BorderColor()),
		float64(max(style.BorderWidth(), 0)),
	)
	o.drawTextCentered(
		label, o.offset(text),
		style.FontFamily(),
		fontSize,
		badge.ParseHexARGB(style.TextColor()),
		false,
	)

	o.srf.surfaceFlush()

	return bounds
}

// hideHintSearchInput restores what the badge covered. With hints showing it
// repaints them (see lastHints). Otherwise it erases the rectangle.
func (o *sharedOverlay) hideHintSearchInput(painted image.Rectangle) {
	if len(o.lastHints) > 0 {
		o.repaintHints(o.lastHints, o.lastHintStyle, o.lastHintOffset)

		return
	}

	o.clearRect(painted)
	o.srf.surfaceFlush()
}

// drawMouseActionIndicator animates a click indicator centered on point. It
// uses the indicator window so it survives the mode exit after a click.
func (o *sharedOverlay) drawMouseActionIndicator(
	point image.Point,
	style ports.MouseActionIndicatorStyle,
) {
	// Must run without the render lock held (see cancelAnimation).
	o.cancelAnimation()

	duration := time.Duration(style.DurationMS) * time.Millisecond
	if duration <= 0 {
		duration = defaultMouseActionDuration
	}

	o.srf.showIndicator()

	animStop := make(chan struct{})
	animDone := make(chan struct{})
	o.animStop = animStop
	o.animDone = animDone

	o.startMouseActionAnimation(point, style, duration, animStop, animDone)
}

func (o *sharedOverlay) startMouseActionAnimation(
	point image.Point,
	style ports.MouseActionIndicatorStyle,
	duration time.Duration,
	stopCh chan struct{},
	doneCh chan struct{},
) {
	startTime := time.Now()

	fillBase := badge.ParseHexARGB(style.BackgroundColor)
	borderBase := badge.ParseHexARGB(style.BorderColor)
	lineWidth := float64(max(style.BorderWidth, 0))
	baseSize := float64(max(style.Size, 1)) * o.srf.surfaceScale()

	renderFrame := func(rawProgress float64) {
		if !o.srf.beginFrame() {
			return
		}

		eased := motion.Ease(style.Easing, rawProgress)
		scale := max(motion.Lerp(style.StartScale, style.EndScale, eased), 0)
		opacity := motion.Lerp(style.StartOpacity, style.EndOpacity, eased)
		diameter := baseSize * scale
		rect := mouseActionIndicatorRect(point, diameter)
		fill := applyOpacity(fillBase, opacity)
		border := applyOpacity(borderBase, opacity)

		o.srf.clearFrame()

		o.drawRoundedRect(
			rect,
			badge.MouseActionRadius(style.Shape, diameter),
			fill,
			border,
			lineWidth,
		)

		o.srf.surfaceFlush()
	}

	go func() {
		defer close(doneCh)
		defer func() {
			o.cancelMu.Lock()
			if o.animStop == stopCh {
				o.animStop = nil
			}

			if o.animDone == doneCh {
				o.animDone = nil
			}
			o.cancelMu.Unlock()
		}()

		for {
			select {
			case <-stopCh:
				return
			default:
			}

			elapsed := time.Since(startTime)
			rawProgress := min(float64(elapsed)/float64(duration), 1.0)

			renderStart := time.Now()

			renderMu := o.renderMu
			if renderMu != nil {
				renderMu.Lock()
				// The parent may have closed stopCh while we waited for the lock.
				// The parent holds the lock and waits for animDone, so check first.
				select {
				case <-stopCh:
					renderMu.Unlock()

					return
				default:
				}
			}

			renderFrame(rawProgress)

			if renderMu != nil {
				renderMu.Unlock()
			}

			if rawProgress >= 1.0 {
				// Done, so unmap the faded indicator.
				if renderMu != nil {
					renderMu.Lock()
				}

				o.srf.finishIndicator()

				if renderMu != nil {
					renderMu.Unlock()
				}

				return
			}

			sleepFor := animationFrameDur - time.Since(renderStart)
			if sleepFor > 0 {
				select {
				case <-stopCh:
					return
				case <-time.After(sleepFor):
				}
			}
		}
	}()
}

// cancelAnimation stops a running animation and waits for its goroutine.
// Caller must not hold renderMu, which the goroutine takes every frame.
//
// The nil guard doesn't protect promoted calls. A nil *x11Overlay or
// *wlrootsOverlay panics first (../AGENTS.md). Manager.cancelBackendAnimation
// keeps nil backends out.
func (o *sharedOverlay) cancelAnimation() {
	if o == nil {
		return
	}

	o.cancelMu.Lock()

	var doneCh chan struct{}

	if o.animStop != nil {
		close(o.animStop)
		o.animStop = nil
	}

	if o.animDone != nil {
		doneCh = o.animDone
		o.animDone = nil
	}
	o.cancelMu.Unlock()

	if doneCh != nil {
		<-doneCh
	}
}

// buildFromRects returns where each cell of the new depth starts its zoom
// (motion.TransitionOrigins), from the cells a running transition was
// interrupted on or the ones the last depth drew.
func (o *sharedOverlay) buildFromRects(
	toRects []image.Rectangle,
	bounds image.Rectangle,
) []image.Rectangle {
	return motion.TransitionOrigins(toRects, bounds, o.currentAnimRects, o.lastRects, o.lastBounds)
}

func (o *sharedOverlay) startGridAnimation(
	fromRects, toRects []image.Rectangle,
	keyRunes, nextKeyRunes []rune,
	nextDims domain.GridDimensions,
	style recursivegridcomponent.Style,
	virtualPointer recursivegridcomponent.VirtualPointerState,
	fromPointer image.Point,
	continuing bool,
	duration time.Duration,
	stopCh chan struct{},
	doneCh chan struct{},
) {
	o.srf.syncBeforeAnimation()

	startTime := time.Now()
	o.animSettled = false

	// Fitted once up front. held is for the transition, settled for its last
	// frame.
	scale := o.srf.surfaceScale()
	held := style.FitTransition(scale, fromRects, toRects, nextDims)
	settled := style.FitDraw(scale, toRects, nextDims)

	// Called under renderMu. Progress is read after the lock so a frame that
	// waited paints the current position.
	renderFrame := func() float64 {
		rawProgress := min(float64(time.Since(startTime))/float64(duration), 1)
		progress := motion.Eased(rawProgress, continuing)

		interpCells := motion.LerpRects(fromRects, toRects, progress)
		pointer := virtualPointer
		pointer.Position = motion.LerpPoint(fromPointer, virtualPointer.Position, progress)

		if !o.srf.beginFrame() {
			return rawProgress
		}

		o.currentAnimRects = interpCells
		o.animPointer = pointer.Position
		o.animSettled = rawProgress >= 1

		sizes := held
		if o.animSettled {
			sizes = settled
		}

		o.srf.clearFrame()
		o.drawFrame(
			interpCells,
			keyRunes,
			nextKeyRunes,
			nextDims,
			style,
			sizes,
			pointer,
		)

		return rawProgress
	}

	go func() {
		defer close(doneCh)
		defer func() {
			o.cancelMu.Lock()
			if o.animStop == stopCh {
				o.animStop = nil
			}

			if o.animDone == doneCh {
				o.animDone = nil
			}
			o.cancelMu.Unlock()
		}()

		for {
			select {
			case <-stopCh:
				return
			default:
			}

			renderStart := time.Now()

			renderMu := o.renderMu
			if renderMu != nil {
				renderMu.Lock()
				// The parent may have closed stopCh while we waited for the lock.
				// The parent holds the lock and waits for animDone, so check first.
				select {
				case <-stopCh:
					renderMu.Unlock()

					return
				default:
				}
			}

			rawProgress := renderFrame()

			if renderMu != nil {
				renderMu.Unlock()
			}

			if rawProgress >= 1 {
				return
			}

			renderDur := time.Since(renderStart)

			sleepFor := animationFrameDur - renderDur
			if sleepFor > 0 {
				select {
				case <-stopCh:
					return
				case <-time.After(sleepFor):
				}
			}
		}
	}()
}

func (o *sharedOverlay) clearAndDraw(
	cellRects []image.Rectangle,
	keys string,
	nextKeys string, nextDims domain.GridDimensions,
	style recursivegridcomponent.Style,
	virtualPointer recursivegridcomponent.VirtualPointerState,
) {
	o.currentAnimRects = nil

	keyRunes := []rune(strings.ToUpper(keys))
	nextKeyRunes := []rune(strings.ToUpper(nextKeys))

	if !o.srf.beginFrame() {
		return
	}

	o.srf.surfaceClear()
	o.drawFrame(
		cellRects,
		keyRunes,
		nextKeyRunes,
		nextDims,
		style,
		style.FitDraw(o.srf.surfaceScale(), cellRects, nextDims),
		virtualPointer,
	)
}

func (o *sharedOverlay) drawFrame(
	cellRects []image.Rectangle,
	keyRunes, nextKeyRunes []rune,
	nextDims domain.GridDimensions,
	style recursivegridcomponent.Style,
	sizes recursivegridcomponent.FittedSizes,
	virtualPointer recursivegridcomponent.VirtualPointerState,
) {
	// One size for the whole frame (Style.FitDraw).
	drawSubPreview := sizes.ShowPreview &&
		style.PreviewsNextDepth(len(nextKeyRunes), nextDims)

	for idx, cell := range cellRects {
		if cell.Empty() {
			continue
		}

		o.drawRect(cell, style.HighlightColorARGB(), style.LineColorARGB(), style.LineWidthF())

		if idx < len(keyRunes) {
			label := style.LabelChar()
			if label == "" {
				label = string(keyRunes[idx])
			}

			if sizes.ShowLabel {
				if style.LabelBackground() {
					o.drawLabelBackground(label, cell, style, sizes.LabelSize)
				}

				o.drawTextCentered(
					label, cell, style.FontFamily(),
					sizes.LabelSize, style.TextColorARGB(),
					false,
				)
			}

			if drawSubPreview {
				o.drawSubKeyMiniGrid(cell, nextKeyRunes, nextDims, style, sizes.PreviewSize)
			}
		}
	}

	if virtualPointer.Visible {
		o.drawVirtualPointer(virtualPointer)
	}

	o.srf.surfaceFlush()
}

//nolint:mnd,varnamelen
func (o *sharedOverlay) drawVirtualPointer(vp recursivegridcomponent.VirtualPointerState) {
	vpChar := vp.Char
	if vpChar == "" {
		vpChar = "\u25CF"
	}

	// Already resolved from the Style. Don't resolve per frame.
	fontName := vp.FontName
	fontSize := float64(vp.Size)
	// Not badge.CenteredOn. The half is floored at 1 so a size 0 or 1 pointer
	// still gets a box.
	halfSize := max(vp.Size/2, 1)
	vpBounds := image.Rect(
		vp.Position.X-halfSize,
		vp.Position.Y-halfSize,
		vp.Position.X+halfSize,
		vp.Position.Y+halfSize,
	)
	o.drawTextCentered(vpChar, vpBounds, fontName, fontSize,
		badge.ParseHexARGB(vp.FillColor), false)
}

// redrawGrid repaints the grid surface as it stands, the open subgrid or the
// cells. An open subgrid fills the whole surface (#1491), so a keystroke via
// updateGridMatches must not bring the parent cells back.
func (o *sharedOverlay) redrawGrid() {
	if o.currentSubgrid != nil {
		o.paintSubgridSurface(o.currentSubgrid)

		return
	}

	if o.cachedGrid == nil {
		return
	}

	o.srf.ensureBuffers()

	if !o.srf.beginFrame() {
		return
	}

	o.srf.surfaceClear()
	style := o.cachedStyle
	prefix := o.currentPrefix

	// One size for the whole grid, fitted once per draw. Cells are device
	// pixels and drawTextCentered applies the surface scale.
	labelSize := style.LabelFontSizeFor(o.srf.surfaceScale(), o.cachedGrid)

	for _, cell := range o.cachedGrid.AllCells() {
		label := strings.ToUpper(cell.Coordinate())

		matched := strings.HasPrefix(label, prefix)
		if o.hideUnmatched && prefix != "" && !matched {
			continue
		}

		fill := style.BackgroundColorARGB()
		border := style.LineColorARGB()
		matchedRunes := 0

		if matched && prefix != "" {
			fill = style.MatchedBackgroundColorARGB()
			border = style.MatchedBorderColorARGB()
			matchedRunes = utf8.RuneCountInString(prefix)
		}

		cellBounds := o.offset(cell.Bounds())
		o.drawRect(cellBounds, fill, border, style.LineWidth())
		o.drawMatchedText(label, matchedRunes, cellBounds,
			style.FontFamily(), labelSize,
			style.TextColorARGB(), style.MatchedTextColorARGB(), false)
	}

	o.paintGridPointer()

	o.srf.surfaceFlush()
}

func (o *sharedOverlay) drawSubgrid(bounds image.Rectangle, style gridcomponent.Style) {
	// bounds is screen-local, so place the subgrid on the active monitor.
	bounds = o.offset(bounds)

	// The keys the mode layer selects on (internal/domain/grid/subgrid_keys.go).
	keyRunes := domainGrid.SubgridKeys(o.sublayerKeys, domainGrid.MaxKeyIndex)

	// The rectangles the mode layer moves the cursor into
	// (internal/domain/grid/subgrid_cells.go).
	cells := domainGrid.SubgridCells(bounds, domain.SubgridDimensions())
	labelSize := style.SubgridLabelFontSizeIn(o.srf.surfaceScale(), cells)

	// One cell per key. Extra cells stay unlabelled. MaxKeyIndex caps keys at
	// the cell count.
	for index, key := range keyRunes {
		cell := cells[index]

		o.drawRect(cell, style.BackgroundColorARGB(),
			style.LineColorARGB(), style.LineWidth())
		o.drawTextCentered(
			string(key), cell,
			style.FontFamily(),
			labelSize,
			style.TextColorARGB(),
			false,
		)
	}
}

// setActiveScreen stores the active screen. Screen local content is offset by
// its origin and indicators stay inside it. It touches no surface, so it works
// with a closed handle.
func (o *sharedOverlay) setActiveScreen(screen image.Rectangle) {
	o.activeScreen = screen
	o.originOffset = screen.Min
}

// offset translates a screen-local rectangle into global desktop coordinates.
func (o *sharedOverlay) offset(rect image.Rectangle) image.Rectangle {
	return rect.Add(o.originOffset)
}

// drawRect scales stroke widths by the HiDPI factor. Callers size geometry
// that must fit scaled text.
func (o *sharedOverlay) drawRect(
	bounds image.Rectangle,
	fill uint32, border uint32, lineWidth float64,
) {
	o.srf.rectPrim(bounds, fill, border, lineWidth*o.srf.surfaceScale())
}

func (o *sharedOverlay) drawRoundedRect(
	bounds image.Rectangle,
	radius float64,
	fill uint32, border uint32, lineWidth float64,
) {
	o.srf.roundedRectPrim(bounds, radius, fill, border, lineWidth*o.srf.surfaceScale())
}

func (o *sharedOverlay) drawHintBadge(
	badgeRect image.Rectangle, radius float64, edge int, arrow badge.HintArrow,
	fill uint32, border uint32, lineWidth float64,
) {
	o.srf.hintBadgePrim(
		badgeRect,
		radius,
		edge,
		arrow,
		fill,
		border,
		lineWidth*o.srf.surfaceScale(),
	)
}

// drawMatchedText draws label centered in bounds with its first matched runes
// in matchedColor. fontSize is unscaled.
func (o *sharedOverlay) drawMatchedText(
	label string, matched int, bounds image.Rectangle,
	fontFamily string, fontSize float64, color, matchedColor uint32,
	bold bool,
) {
	prefix := ""
	if matched > 0 {
		runes := []rune(label)
		prefix = string(runes[:min(matched, len(runes))])
	}

	o.srf.textPrim(
		label, prefix, fontFamily,
		float64(bounds.Min.X+bounds.Dx()/2),
		float64(bounds.Min.Y+bounds.Dy()/2),
		fontSize*o.srf.surfaceScale(), color, matchedColor, bold,
	)
}

// drawTextCentered scales the font size, so pass the logical size. Geometry
// around the text must use fontSize * surfaceScale().
func (o *sharedOverlay) drawTextCentered(
	text string, bounds image.Rectangle,
	fontFamily string, fontSize float64, color uint32,
	bold bool,
) {
	o.drawMatchedText(text, 0, bounds, fontFamily, fontSize, color, color, bold)
}

func (o *sharedOverlay) drawLabelBackground(
	label string, cell image.Rectangle,
	style recursivegridcomponent.Style,
	labelSize float64,
) {
	// Match the scaled font that drawTextCentered renders for the label.
	scale := o.srf.surfaceScale()
	width, height := badge.HintSize(
		label,
		badge.TextFont{Family: style.FontFamily(), Size: labelSize * scale},
		style.LabelBackgroundPaddingX(), style.LabelBackgroundPaddingY(),
		scale,
	)

	rect := badge.PlateRect(cell, width, height, scale)
	if rect.Empty() {
		return
	}

	o.drawRoundedRect(
		rect,
		badge.ScaledRadius(
			style.LabelBackgroundBorderRadius(),
			rect,
			badge.BadgeAutoRadiusCap,
			scale,
		),
		style.LabelBackgroundColorARGB(),
		style.LineColorARGB(),
		max(style.LabelBackgroundBorderWidthF(), 0),
	)
}

// drawSubKeyMiniGrid paints the next depth's keys inside one cell, each on the
// sub cell it selects. Placement comes from Style.SubKeyPreviewCells (ADR 0007).
func (o *sharedOverlay) drawSubKeyMiniGrid(
	cell image.Rectangle,
	nextKeyRunes []rune,
	nextDims domain.GridDimensions,
	style recursivegridcomponent.Style,
	previewSize float64,
) {
	for _, subCell := range style.SubKeyPreviewCells(cell, nextKeyRunes, nextDims) {
		o.drawTextCentered(
			subCell.Label, subCell.Bounds,
			style.FontFamily(), previewSize,
			style.SubKeyPreviewTextColorARGB(),
			false,
		)
	}
}
