package manager

import (
	"image"
	"math"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Mode is the overlay mode.
type Mode string

const (
	// ModeIdle is the idle mode.
	ModeIdle Mode = Mode(domain.ModeNameIdle)
	// ModeHints is the hints mode.
	ModeHints Mode = Mode(domain.ModeNameHints)
	// ModeGrid is the grid mode.
	ModeGrid Mode = Mode(domain.ModeNameGrid)
	// ModeScroll is the scroll mode.
	ModeScroll Mode = Mode(domain.ModeNameScroll)
	// ModeRecursiveGrid is the recursive-grid mode.
	ModeRecursiveGrid Mode = Mode(domain.ModeNameRecursiveGrid)
	// ModeBisect is the bisect mode, drawn on the recursive-grid surface.
	ModeBisect Mode = Mode(domain.ModeNameBisect)
	// ModeMonitorSelect is the monitor_select mode.
	ModeMonitorSelect Mode = Mode(domain.ModeNameMonitorSelect)
	// ModeVim is the vim mode.
	ModeVim Mode = Mode(domain.ModeNameVim)
)

// StateChange is a change in overlay mode.
type StateChange struct {
	prev Mode
	next Mode
}

// newStateChange records a transition from prev to next. Fields stay
// unexported so subscribers can't rewrite it.
func newStateChange(prev, next Mode) StateChange {
	return StateChange{prev: prev, next: next}
}

// Prev returns the previous mode.
func (sc StateChange) Prev() Mode {
	return sc.prev
}

// Next returns the next mode.
func (sc StateChange) Next() Mode {
	return sc.next
}

// CapabilityReporter reports a manager's runtime support state. Alias of
// ports.OverlayCapabilityReporter.
type CapabilityReporter = ports.OverlayCapabilityReporter

// HeadlessReporter is an optional extension for a manager with no surface to
// draw on, such as a no-op manager or a backend with no display server. Reach
// it by type assertion. A manager without it can render.
type HeadlessReporter interface {
	// Headless reports whether this manager has no surface to render on.
	Headless() bool
}

// KeyboardCaptureController is an optional extension for an overlay surface
// that can hold or release the keyboard. Linux only. The Linux tap holds it
// while the overlay is the only key source and releases it when an evdev proxy
// has the keys, since a layer surface grab deactivates the focused toplevel.
// Reach it by type assertion.
type KeyboardCaptureController interface {
	SetKeyboardCaptureEnabled(enabled bool)
}

// MonitorSelectTarget is one selectable monitor rendered by the monitor_select
// overlay: a labeled panel centered on the monitor's bounds.
type MonitorSelectTarget struct {
	Bounds           image.Rectangle
	Label            string
	Subtitle         string
	Selected         bool
	MatchedPrefixLen int
}

// PointerAppearance is the resolved part of the virtual pointer's look:
// themed fill, settled font family, and char and size with defaults applied.
// Resolved once per config or theme change, since the pointer redraws on every
// cursor move.
type PointerAppearance struct {
	// FillColor is the themed fill, as a hex string.
	FillColor string
	// FontFamily is the family the platform will find, aliases settled.
	FontFamily string
	// Char is the glyph to draw. Empty means the default.
	Char string
	// FontSize is the glyph's point size. Below 1 means the default.
	FontSize int
}

// MonitorSelectStyle is the themed look of the monitor_select overlay. Colors
// are hex strings the backend parses.
type MonitorSelectStyle struct {
	FontSize           int
	SubtitleFontSize   int
	FontFamily         string
	SubtitleFontFamily string
	BorderRadius       int
	PaddingX           int
	PaddingY           int
	BorderWidth        int
	BackgroundColor    string
	TextColor          string
	MatchedTextColor   string
	BorderColor        string
	BackdropColor      string
	SubtitleTextColor  string
	HideInScreenShare  bool
}

// MonitorSelector is the optional extension a backend implements when it can
// draw the monitor-select overlay. Every shipped backend does. A backend
// without it makes the mode report CodeNotSupported.
type MonitorSelector interface {
	DrawMonitorSelect(targets []MonitorSelectTarget, style MonitorSelectStyle) error
	HideMonitorSelect()
}

// VimStyle is how the vim surface draws, resolved from [vim.ui], the hint
// badge and the theme.
type VimStyle struct {
	// FontSize and FontFamily set the status bar and the notice.
	FontSize              int
	FontFamily            string
	CursorColor           string
	SelectionColor        string
	MatchColor            string
	ContainerColor        string
	StatusBackgroundColor string
	StatusTextColor       string
	// Badge styles the jump labels, the lens and the notice, which draw as
	// hint badges.
	Badge VimBadge
	// ModeColor and VisualModeColor fill the mode chip in normal and visual
	// mode. OnModeColor is the text on both and on the lens cursor. Other
	// modes draw an outlined chip.
	ModeColor       string
	VisualModeColor string
	OnModeColor     string
	// Scale is the display scale ScaleVimStyle applied, 0 for none.
	// LayoutVim draws its fixed gaps and corners at it.
	Scale float64
}

// VimBadge is a box vim draws over the text, styled as a hint badge. Padding
// is resolved, and a negative BorderRadius is the hint badge's automatic one.
type VimBadge struct {
	FontSize     int
	FontFamily   string
	Background   string
	Text         string
	Border       string
	BorderWidth  int
	PaddingX     int
	PaddingY     int
	BorderRadius int
}

// VimModeKind is how the status bar's mode chip draws.
type VimModeKind int

const (
	// VimModeNormal fills the chip with ModeColor.
	VimModeNormal VimModeKind = iota
	// VimModeVisual fills the chip with VisualModeColor.
	VimModeVisual
	// VimModeOther outlines the chip, for a mode waiting on input.
	VimModeOther
)

// VimScene is a vim frame in the overlay's screen-local space.
type VimScene struct {
	Region    image.Rectangle
	Cursor    image.Rectangle
	Pending   bool
	Selection []image.Rectangle
	Matches   []image.Rectangle
	Current   int
	Container image.Rectangle
	Block     image.Rectangle
	// Mode is the status bar's chip and ModeKind how it draws. Status follows
	// it and StatusRight sits at the right end. Empty Mode draws no bar. A
	// too long Status is cut from its start if StatusTyped, else its end.
	Mode        string
	ModeKind    VimModeKind
	Status      string
	StatusRight string
	StatusTyped bool
	Lens        [3]string
	Labels      []VimLabel
	Notice      string
	// Spin is the notice spinner's step. A backend advances it while a notice
	// shows (VimSpin).
	Spin int
}

// VimLabel is a jump label in screen-local space.
type VimLabel struct {
	Text   string
	Bounds image.Rectangle
}

// VimDrawer is the optional extension a backend implements when it can draw
// the vim surface. A backend without it makes the mode report
// CodeNotSupported.
type VimDrawer interface {
	DrawVim(scene VimScene, style VimStyle) error
}

// VimScaler is an optional extension for a backend that scales vim fonts
// (Windows by monitor DPI, X11 by Xft.dpi). It returns the factor for region
// so the status bar strip matches the drawn bar.
type VimScaler interface {
	VimScale(region image.Rectangle) float64
}

// ScaleVimStyle returns style at scale, for a backend that draws in pixels.
// Font sizes and badge padding are scaled, and Scale is set for LayoutVim's
// gaps and corners.
func ScaleVimStyle(style VimStyle, scale float64) VimStyle {
	scaled := func(points int) int { return int(math.Round(float64(points) * scale)) }

	style.FontSize = scaled(style.FontSize)
	style.Badge.FontSize = scaled(style.Badge.FontSize)
	style.Badge.PaddingX = scaled(style.Badge.PaddingX)
	style.Badge.PaddingY = scaled(style.Badge.PaddingY)
	style.Scale = scale

	return style
}

// TypedKey is a key from the Wayland overlay keyboard: its name and the
// character it types, "" for none.
type TypedKey struct {
	Name, Text string
}

// Interface is the overlay window management contract.
type Interface interface {
	WaylandKeyboardChannel() <-chan TypedKey
	Show()
	Hide()
	Clear()
	ClearCache()
	ResizeToActiveScreen()
	// SetActiveScreen sets the active screen in global coordinates. Linux uses
	// it to place screen local content on a desktop spanning surface and to
	// keep indicators on it. A no-op on macOS, where each screen has its own
	// window.
	SetActiveScreen(screen image.Rectangle)
	SwitchTo(next Mode)
	Subscribe(fn func(StateChange)) uint64
	Unsubscribe(id uint64)
	Destroy()
	Mode() Mode

	// BuildComponents constructs the render components on this manager's
	// surface. It also returns them for the few app layer callers that use
	// one directly.
	BuildComponents(cfg *config.Config, theme config.ThemeProvider) (Components, error)
	// ConfigureComponents hands a new config to those components, on reload
	// or theme change, with the already resolved pointer appearance.
	ConfigureComponents(cfg *config.Config, pointer PointerAppearance)

	DrawHintsWithStyle(hs []*hints.Hint, style hints.StyleMode) error
	// DrawHintSearchInput draws the query and result count over the hints
	// surface. A backend without the badge returns CodeNotSupported. Return
	// nil only if it's on screen (#1328).
	DrawHintSearchInput(
		query string,
		resultCount int,
		frame hints.SearchInputFrame,
		style hints.SearchInputStyle,
	) error
	// HideHintSearchInput removes that badge. Returns nothing, since it runs
	// at teardown and nothing could act on a failure (#1328).
	HideHintSearchInput()
	DrawModeIndicator(x, y int)
	DrawStickyModifiersIndicator(x, y int, symbols string)
	DrawVirtualPointer(x, y int, size int, fillColor string)

	ShowIndicator(indicator ports.Indicator)
	HideIndicator(indicator ports.Indicator)
	ResizeIndicatorToActiveScreen(indicator ports.Indicator)

	DrawMouseActionIndicator(point image.Point, style ports.MouseActionIndicatorStyle)
	DrawGrid(g *domainGrid.Grid, input string, style grid.Style) error
	// DrawRecursiveGrid draws one depth of the recursive grid, with the
	// preview of the depth a keystroke would produce.
	//
	// dims and nextDims carry each depth's column and row counts as one
	// value (#1313).
	DrawRecursiveGrid(
		bounds image.Rectangle,
		depth int,
		keys string,
		dims domain.GridDimensions,
		nextKeys string,
		nextDims domain.GridDimensions,
		style recursivegrid.Style,
		virtualPointer recursivegrid.VirtualPointerState,
	) error
	// DrawBisect draws the bisect region divided in four, on a separate region
	// grid component with its own config and transition state.
	DrawBisect(
		bounds image.Rectangle,
		depth int,
		keys string,
		style recursivegrid.Style,
		virtualPointer recursivegrid.VirtualPointerState,
	) error
	UpdateGridMatches(prefix string)
	// ShowSubgrid replaces the cells on the grid surface with the finer grid
	// inside one cell.
	//
	// It takes the pointer stand-in like DrawRecursiveGrid, so a backend that
	// paints both on one surface repaints once per keystroke (#1492).
	ShowSubgrid(
		cell *domainGrid.Cell,
		style grid.Style,
		virtualPointer recursivegrid.VirtualPointerState,
	)
	SetHideUnmatched(hide bool)

	// DrawGridPointer and HideGridPointer drive the pointer stand-in on a grid
	// mode's surface. It isn't one of the cursor following Indicators.
	//
	// Linux paints the glyph itself and needs the whole appearance. Darwin
	// components ignore char and family here and use ConfigureComponents.
	DrawGridPointer(mode Mode, point image.Point, appearance PointerAppearance)
	HideGridPointer(mode Mode)
	Flush()
	SetSharingType(hide bool)
}
