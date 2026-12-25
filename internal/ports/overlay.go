package ports

import (
	"context"
	"image"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/domain/hint"
)

// Frame describes everything that should be on screen for one mode. The
// adapter sizes the overlay to the active screen, shows it, switches mode and
// draws the content.
//
// A Frame holds domain values only. No resolved Style, render model or
// platform handle, so overlay types stay out of the app layer.
//
// Sealed to this package, so a new surface can't appear without the adapter
// handling it.
type Frame interface {
	// Mode returns the mode this frame draws, so frame and overlay mode can't
	// disagree.
	Mode() domain.Mode

	// frame seals the interface.
	frame()
}

// HintsFrame is the hints surface: the labels that should be on screen, and
// the display they are drawn on.
type HintsFrame struct {
	// Screen is the active display in global coordinates, like the hint
	// positions. The adapter converts them to screen-local space.
	Screen image.Rectangle

	// Hints are the labels to draw, already narrowed to what the user should
	// see.
	Hints []*hint.Interface
}

// Mode returns the mode a hints frame draws.
func (HintsFrame) Mode() domain.Mode { return domain.ModeHints }

func (HintsFrame) frame() {}

// GridFrame is the grid surface: the cells that should be on screen, and the
// input they are drawn narrowed to.
//
// No screen field, since grid cells are already in the active display's
// local space.
type GridFrame struct {
	// Grid is the cells to draw, in the overlay's screen-local space.
	Grid *grid.Grid

	// Input is what the user has typed so far. It picks which cells draw as
	// matched. Narrowing a drawn grid goes through UpdateGridMatches
	// (ADR 0003).
	Input string
}

// Mode returns the mode a grid frame draws.
func (GridFrame) Mode() domain.Mode { return domain.ModeGrid }

func (GridFrame) frame() {}

// RecursiveGridFrame is the recursive-grid surface: the region the user has
// zoomed into, the keys that divide it, and a preview of what the next
// keystroke will produce.
//
// Every recursive grid keystroke redraws the whole surface with a new frame,
// so keep it a plain value.
type RecursiveGridFrame struct {
	// Bounds is the region currently zoomed into, in the overlay's
	// screen-local space.
	Bounds image.Rectangle

	// Depth is how many divisions deep the user has gone, counted from zero.
	Depth int

	// Layout is how Bounds is divided and what the divisions are labeled.
	Layout RecursiveGridLayout

	// NextLayout is how the next keystroke would divide the cell it picks,
	// shown as a preview in each cell. Zero when the grid can't divide further.
	NextLayout RecursiveGridLayout

	// Pointer is the stand-in for the cursor, drawn on this surface in the
	// same pass as the cells.
	Pointer GridPointer
}

// RecursiveGridLayout is one depth of a recursive grid: the labels dividing a
// region and their shape. A frame has the current depth and the next one for
// the preview.
type RecursiveGridLayout struct {
	// Keys are the labels, one per cell, in reading order.
	Keys string

	// Dimensions is how many cells the region is divided into. One value, so
	// nothing on the way can swap rows and columns (#1313).
	Dimensions domain.GridDimensions
}

// Mode returns the mode a recursive-grid frame draws.
func (RecursiveGridFrame) Mode() domain.Mode { return domain.ModeRecursiveGrid }

func (RecursiveGridFrame) frame() {}

// BisectFrame is the bisect surface: the region the user has cut down to,
// split in four with the quadrant keys in the cells. Drawn on the recursive
// grid surface with that mode's style.
type BisectFrame struct {
	// Bounds is the region as it stands, in the overlay's screen-local space.
	Bounds image.Rectangle

	// Depth is how many cuts deep the user has gone, counted from zero.
	Depth int

	// Keys label the four quadrants, in reading order, with the keys that
	// keep them. Empty cells are drawn unlabelled.
	Keys string

	// Pointer is the stand-in for the cursor at the region's center, drawn
	// while the real cursor is held back from following it.
	Pointer GridPointer
}

// Mode returns the mode a bisect frame draws.
func (BisectFrame) Mode() domain.Mode { return domain.ModeBisect }

func (BisectFrame) frame() {}

// MonitorSelectFrame is the monitor picker surface: one labeled panel per
// display the user can send the cursor to.
//
// The one frame a backend may lack a surface for. Such a backend reports
// CodeNotSupported and the mode refuses to activate.
type MonitorSelectFrame struct {
	// Targets are the displays to draw, already labeled and narrowed to what
	// the user has typed. An empty frame takes the panels off the screen.
	Targets []MonitorSelectTarget
}

// MonitorSelectTarget is one display the monitor picker offers, in global
// coordinates. The panel is centered on its display.
type MonitorSelectTarget struct {
	// Bounds is the display, in global coordinates.
	Bounds image.Rectangle

	// Label is the key sequence that picks this display.
	Label string

	// Name is the display's own name, shown under the label.
	Name string

	// Selected is whether this is the display the current input points at.
	Selected bool

	// MatchedPrefixLen is how many leading runes of Label the user has already
	// typed, so the drawn label can show how far along they are.
	MatchedPrefixLen int
}

// Mode returns the mode a monitor-select frame draws.
func (MonitorSelectFrame) Mode() domain.Mode { return domain.ModeMonitorSelect }

func (MonitorSelectFrame) frame() {}

// VimFrame is the vim surface: the cursor on one character, the visual
// selection, search matches, an outline of the cursor's container, a status
// bar along the region read, and a lens showing the word under the cursor.
// Rectangles are global. The adapter converts them to screen-local space.
type VimFrame struct {
	// Screen is the active display.
	Screen image.Rectangle
	// Region is what was read, the focused window or the screen. The status
	// bar runs along its bottom edge.
	Region image.Rectangle
	// Cursor is the character under the cursor. Pending draws it as an
	// outline while an operator waits for its motion.
	Cursor  image.Rectangle
	Pending bool
	// Selection is the visual selection, a rectangle per line.
	Selection []image.Rectangle
	// Matches are the search matches, or an s jump's while one is typed,
	// and Current indexes the one the cursor is on, or is -1.
	Matches []image.Rectangle
	Current int
	// Container is the block of text the cursor is in, such as a column or
	// a card, outlined so the reach of j, k and the ic object shows.
	Container image.Rectangle
	// Block is the block Container sits in, outlined fainter, so 2ic's reach
	// shows. It is empty when that is the whole screen.
	Block image.Rectangle
	// Status is the status bar along Region's bottom edge. An empty Mode
	// draws no bar.
	Status VimStatus
	// Lens is the word under the cursor as read, split around the character
	// the cursor is on. An empty At shows no lens.
	Lens VimLens
	// Labels name an s jump's matches, each drawn over the character after
	// its match.
	Labels []VimLabel
	// Notice is a wait the user should see, drawn as a card with a spinner
	// near the top of Region: a title, then a detail after a newline. Empty
	// draws none.
	Notice string
}

// VimStatus is vim's status bar: a chip naming the mode, text after it (the
// command being typed, a message), and text at the right end (match position).
// Typed means Text is being typed, so a narrow bar trims its start and keeps
// the end in view.
type VimStatus struct {
	Mode  string
	Kind  VimModeKind
	Text  string
	Right string
	Typed bool
}

// VimModeKind sorts vim's modes by how the status bar's chip shows them.
type VimModeKind int

const (
	// VimModeNormal is normal mode.
	VimModeNormal VimModeKind = iota
	// VimModeVisual is any of the visual modes.
	VimModeVisual
	// VimModeOther is a mode waiting on input: a command line, a jump, an
	// operator waiting for its motion, or typing into the app.
	VimModeOther
)

// VimLabel is one jump target's label and the character it sits on.
type VimLabel struct {
	Text   string
	Bounds image.Rectangle
}

// VimLens is the word under the vim cursor, split around its character.
type VimLens struct {
	Before, At, After string
}

// Mode returns the mode a vim frame draws.
func (VimFrame) Mode() domain.Mode { return domain.ModeVim }

func (VimFrame) frame() {}

// ScrollFrame is the scroll surface. It draws nothing, but entering scroll
// mode still clears the previous mode's drawing and tells the indicators the
// mode.
type ScrollFrame struct{}

// Mode returns the mode a scroll frame draws.
func (ScrollFrame) Mode() domain.Mode { return domain.ModeScroll }

func (ScrollFrame) frame() {}

// CustomFrame is the surface of a user declared mode. Like ScrollFrame it
// draws nothing. It has the declared name for the mode indicator label,
// since every declared mode shares one Mode() value.
type CustomFrame struct {
	// Name is the declared mode, the "window" in [modes.window].
	Name string
}

// Mode returns the mode a custom frame draws.
func (CustomFrame) Mode() domain.Mode { return domain.ModeCustom }

func (CustomFrame) frame() {}

// GridPointer is the pointer stand-in a grid surface draws at the selection
// when the cursor doesn't follow it. Position only. The overlay resolves size
// and color.
type GridPointer struct {
	// Visible is whether the pointer should be on screen at all.
	Visible bool

	// Position is where it sits, in the overlay's screen-local space.
	Position image.Point
}

// HintSearch is the hint search input: the query and how many labels still
// match. The overlay places it from config.
type HintSearch struct {
	// Screen is the active display in global coordinates. The input is
	// placed on it.
	Screen image.Rectangle

	// Query is the text typed so far.
	Query string

	// ResultCount is how many hints still match the query.
	ResultCount int
}

// MouseActionIndicatorStyle configures a transient mouse action indicator.
type MouseActionIndicatorStyle struct {
	Size              int
	BorderWidth       int
	BackgroundColor   string
	BorderColor       string
	Shape             string
	DurationMS        int
	StartScale        float64
	EndScale          float64
	StartOpacity      float64
	EndOpacity        float64
	Easing            string
	HideInScreenShare bool
}

// Indicator is one of the small cursor-following overlays that report state
// apart from the active mode's drawing. One service sets each indicator's
// visibility and position. The adapter holds the overlay behind it.
type Indicator int

const (
	// ModeIndicator is the label naming the active mode. Numbering starts at
	// one so a zero Indicator is no indicator.
	ModeIndicator Indicator = iota + 1
	// StickyModifiersIndicator is the readout of the modifiers held sticky.
	StickyModifiersIndicator
	// VirtualPointerIndicator is the cursor stand-in drawn while the system
	// cursor is hidden.
	VirtualPointerIndicator
)

// String returns the indicator's name for logs.
func (i Indicator) String() string {
	switch i {
	case ModeIndicator:
		return "mode"
	case StickyModifiersIndicator:
		return "sticky_modifiers"
	case VirtualPointerIndicator:
		return "virtual_pointer"
	default:
		return "unknown"
	}
}

// OverlayPort draws the mode overlays and indicators.
type OverlayPort interface {
	// Health returns nil if the component is healthy, or an error if it is not.
	Health(ctx context.Context) error

	// ShowFrame puts a Frame on screen, running the whole transition (size,
	// show, switch mode, draw).
	//
	// A draw may block, and the mode handler calls this under its lock
	// (`internal/app/modes/AGENTS.md`).
	//
	// Reports CodeNotSupported for the same reasons as RedrawFrame. Callers
	// treat it as degradation.
	ShowFrame(ctx context.Context, frame Frame) error

	// RedrawFrame draws a Frame over an overlay already up, skipping the
	// window sequence. Used per keystroke (ADR 0003).
	//
	// Reports CodeNotSupported when the backend has no surface for the frame,
	// or can't place its content as configured, such as an unhandled hint
	// placement (#1331, #1333). It never draws somewhere else. Callers branch
	// on IsNotSupported.
	RedrawFrame(ctx context.Context, frame Frame) error

	// ClearFrame takes the current frame off screen and returns the overlay to
	// idle. That includes the grid's hide unmatched flag and pointer stand-in
	// (#1492), so modes don't reset them on exit.
	ClearFrame(ctx context.Context) error

	// SetActiveScreen sets the display that screen-local content belongs to.
	// Backends with one desktop-wide surface use it to pick the monitor.
	// Backends with a window per display ignore it.
	SetActiveScreen(screen image.Rectangle)

	// DrawHintSearch draws the hint search input over the hints frame, on
	// every search keystroke.
	//
	// Reports CodeNotSupported when the overlay draws no search input (#1328)
	// or can't place the configured anchor (#1329). Either way the box isn't
	// on screen. Search still works, since the query comes from the event tap.
	// Callers branch on IsNotSupported.
	DrawHintSearch(search HintSearch) error

	// HideHintSearch takes the search input off screen and leaves the hint
	// labels. Returns nothing (#1328). Hiding can't fail in a way that
	// matters, and it runs from teardown.
	HideHintSearch()

	// VimStatusBar returns the strip vim's status bar takes up at the bottom of
	// region, in region's coordinates, so vim reads only text above it and a
	// capture needn't hide the bar.
	VimStatusBar(region image.Rectangle) image.Rectangle

	// UpdateGridMatches narrows the grid on screen to cells whose label starts
	// with prefix. Called per keystroke, so it skips the frame path (ADR 0003).
	UpdateGridMatches(prefix string)

	// SetGridHideUnmatched hides unmatched cells when true and dims them when
	// false.
	SetGridHideUnmatched(hide bool)

	// ShowGridSubgrid opens the finer grid inside one cell, over the grid on
	// screen. Called on the keystroke that picks the cell.
	//
	// It takes the pointer as it is after the pick, so backends that
	// paint both on one surface (every Linux one) repaint once (#1492). An
	// invisible pointer is removed in the same call.
	ShowGridSubgrid(cell *grid.Cell, pointer GridPointer)

	// UpdateGridPointer moves or removes the pointer stand-in on the grid or
	// recursive grid surface, picked by mode.
	//
	// RecursiveGridFrame and ShowGridSubgrid also include the pointer, since
	// they repaint the cells with it. This call is for pointer-only changes:
	// activation, the hide toggle, a screen change.
	UpdateGridPointer(mode domain.Mode, pointer GridPointer)

	// DrawModeIndicator draws a mode indicator at the specified position.
	DrawModeIndicator(x, y int)

	// DrawStickyModifiersIndicator draws the sticky modifiers indicator at the specified position.
	DrawStickyModifiersIndicator(x, y int, symbols string)

	// DrawVirtualPointer draws the cursor-following virtual pointer at the
	// given global position.
	DrawVirtualPointer(x, y int)

	// DrawMouseActionIndicator draws a transient indicator for a mouse action.
	DrawMouseActionIndicator(point image.Point, style MouseActionIndicatorStyle)

	// ShowIndicator makes an indicator visible. It draws nothing. Position and
	// content arrive through the matching Draw call.
	ShowIndicator(indicator Indicator)

	// HideIndicator takes an indicator off the screen, content and all.
	HideIndicator(indicator Indicator)

	// ResizeIndicatorToActiveScreen sizes an indicator's surface to the
	// display the cursor is on. No-op where meaningless.
	//
	// Also called under the mode handler's lock, since entering a mode sizes
	// indicators before the polling goroutine starts. Must not wait on
	// anything that could be waiting on the app.
	ResizeIndicatorToActiveScreen(indicator Indicator)

	// Flush commits everything drawn since the last flush, so indicators move
	// together. Backends that present each draw at once ignore it.
	Flush()

	// IsVisible returns true if any overlay is currently visible.
	IsVisible() bool

	// Refresh updates the overlay display (e.g., after screen changes).
	Refresh(ctx context.Context) error

	// ApplyConfig passes a changed config to the overlay, which re-resolves
	// every Style from config and theme. A reload makes this one call.
	ApplyConfig(cfg *config.Config)

	// RefreshStyles re-resolves Styles against the config the overlay already
	// holds. Used on a light or dark appearance change.
	RefreshStyles()

	// SetHiddenInScreenShare excludes the overlay from screen captures and
	// sharing. Backends that can't exclude themselves ignore it.
	SetHiddenInScreenShare(hidden bool)

	// Destroy releases native windows, surfaces and connections. Runs at
	// shutdown after modes cleared their drawing. Safe when nothing was shown.
	//
	// Final. Afterwards draws succeed without drawing, IsVisible is false, the
	// hint search bounds are empty and Health reports CodeNotSupported, so a
	// call racing shutdown isn't an error (#1515).
	Destroy()
}

// OverlayCapabilityReporter is an optional OverlayPort extension for managers
// whose support is decided at runtime (Wayland without layer-shell, X11
// without a display). OverlayPort.Health uses it to report CodeNotSupported
// with the manager's detail. Managers without it count as healthy.
type OverlayCapabilityReporter interface {
	// OverlayCapabilities reports whether this manager can currently render.
	OverlayCapabilities() FeatureCapability
}
