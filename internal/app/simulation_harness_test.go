package app_test

// Full-loop simulation harness. It builds the real app through app.New with
// every OS port replaced by an in-process fake, feeds keys through
// HandleKeyPress like the native event tap, and records what a user would see:
// overlay draws, cursor moves on the system port, and clicks, scrolls and
// element actions on the accessibility port. Everything in between is
// production code, so these tests are deterministic and platform neutral.

import (
	"context"
	"errors"
	"image"
	"math/rand/v2"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/app"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/domain/event"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/ports"
	"github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

const simFixtureBundleID = "com.example.simfixture"

// --- wait budgets ----------------------------------------------------------
//
// Journeys wait on in-process async work (hotkey callbacks, app goroutines,
// transitions queued on the handler lock) that takes milliseconds when idle.
// A budget is headroom against the machine, plus any duration the awaited
// thing has itself.
//
// -race slows everything, so simWaitHeadroom scales by simRaceSlowdown. A
// loaded runner can deschedule the process for seconds, so waitForWithin
// checks the condition before the clock and fails only on work that hasn't
// happened (#1324). Budgets stay in seconds so a hung journey reports fast.
//
// New journeys call waitFor. Use waitForWithin only for a wait with its own
// duration (a repeat interval, a sampling window), written as
// `simWaitHeadroom + <it>`. Don't grow simWaitHeadroom for one slow wait.
const (
	// simWaitHeadroomBase is one wait's headroom on an uninstrumented build,
	// about a thousand times the work, sized for a busy shared runner.
	simWaitHeadroomBase = 5 * time.Second

	// simRaceSlowdown stretches wait budgets under -race. The detector costs
	// 2x to 20x, and the base is mostly slack already.
	simRaceSlowdown = 4

	// simPollInterval is how often a wait rechecks its condition. Short enough
	// not to skew timings, long enough not to starve the app on a small CPU.
	simPollInterval = 2 * time.Millisecond

	// simShutdownBudgetBase is what Stop() gets to unwind every startup phase
	// and return from Run(). It is kept separate from the wait headroom.
	simShutdownBudgetBase = 5 * time.Second
)

// simWaitHeadroom is the default budget for a single waitFor, and
// simShutdownBudget the one the harness gives a stopping app. Both are stated
// above in idle machine terms and scaled here, once.
var (
	simWaitHeadroom   = simScaleForRace(simWaitHeadroomBase)
	simShutdownBudget = simScaleForRace(simShutdownBudgetBase)
)

// simScaleForRace stretches a budget stated for an uninstrumented build to
// what the same wait needs under -race.
func simScaleForRace(budget time.Duration) time.Duration {
	if !simRaceDetectorEnabled {
		return budget
	}

	return budget * simRaceSlowdown
}

// defaultDisplayName is the name of the fixture desktop's single display.
const defaultDisplayName = "SimDisplay"

// simScreen is the fixture display: a single 1920x1080 screen at the global
// origin, so screen-local and global coordinates coincide.
var simScreen = image.Rect(0, 0, 1920, 1080)

// simScreenResized is that display after a resolution change. Every fixture
// element still fits inside it, so none drop off screen.
var simScreenResized = image.Rect(0, 0, 1280, 720)

// simDisplayResized is the whole fixture desktop after that change.
func simDisplayResized() simDisplay {
	return simDisplay{name: defaultDisplayName, bounds: simScreenResized}
}

// simElement builds a clickable fixture element or fails the test.
func simElement(
	tb testing.TB,
	elementID string,
	bounds image.Rectangle,
	title string,
) *element.Element {
	tb.Helper()

	elem, err := element.NewElement(
		element.ID(elementID),
		bounds,
		element.Role("button"),
		element.WithClickable(true),
		element.WithTitle(title),
	)
	if err != nil {
		tb.Fatalf("failed to build fixture element %q: %v", elementID, err)
	}

	return elem
}

// --- recording overlay port -----------------------------------------------

// simGridDraw is one grid drawn on the overlay: the grid itself and the input
// it was drawn narrowed to.
type simGridDraw struct {
	grid  *domainGrid.Grid
	input string
}

// simOverlayPort is the screen journeys observe. It implements
// ports.OverlayPort with no embedding, so a missing method fails to compile.
// It records what a user would see (which modes have content, whether the
// overlay is up, what was drawn).
type simOverlayPort struct {
	// refuseMonitorSelect acts like a backend with no monitor picker surface.
	// Showing that frame returns CodeNotSupported.
	refuseMonitorSelect bool
	// refuseVim acts like a backend with no vim surface (all but macOS).
	refuseVim bool
	// refuseHintSearch acts like a backend that draws no hint search badge,
	// as on Linux. The draw returns CodeNotSupported.
	refuseHintSearch bool
	// vimStatusHeight is how tall the vim status bar it reports is. Zero
	// reports none.
	vimStatusHeight int

	mu sync.Mutex
	// visible is whether the overlay is on screen, and shows counts frames put
	// there. Entering a mode shows once, and later keystrokes redraw without
	// showing (ADR 0003).
	visible bool
	shows   int
	// activeScreen is the display the overlay was last told about.
	activeScreen image.Rectangle
	// drawnModes is which modes have content on screen. Showing a frame
	// replaces the content, redrawing repaints it, and clearing empties it.
	drawnModes map[domain.Mode]bool

	hintFrames         []ports.HintsFrame
	gridDraws          []simGridDraw
	recursiveGridDraws []image.Rectangle
	bisectDraws        []ports.BisectFrame
	vimDraws           []ports.VimFrame
	monitorDraws       [][]ports.MonitorSelectTarget

	matchPrefixes []string
	hideUnmatched []bool
	subgridCells  []*domainGrid.Cell
	searchQueries []string
	stickySymbols []string

	// gridPointers holds the pointer each grid surface was last asked to draw,
	// and gridPointerCalls counts standalone pointer calls. The count catches a
	// keystroke paying for a second repaint (#1492).
	gridPointers     map[domain.Mode]ports.GridPointer
	gridPointerCalls int

	// indicatorVisible is the visibility each indicator was last asked for.
	// Indicators draw through their own call, outside frames.
	indicatorVisible map[ports.Indicator]bool

	// screenShareHidden is every screen share state the overlay was handed, in
	// the order it arrived.
	screenShareHidden []bool

	// destroyed is whether the overlay has been released. A shutdown journey
	// reads it to say whether a key still being delivered has a surface left to
	// draw on (#1515).
	destroyed bool

	// appliedConfigs are the configs a reload handed the overlay, and
	// styleRefreshes counts theme changes asking it to re-resolve its styles.
	appliedConfigs []*config.Config
	styleRefreshes int

	// showFrameGate, if set, runs at the top of ShowFrame outside m.mu. It is
	// read under gateMu. A blocking gate parks the activation with h.mu held,
	// as during a mode switch.
	gateMu        sync.Mutex
	showFrameGate func(ports.Frame)
}

var _ ports.OverlayPort = (*simOverlayPort)(nil)

func (m *simOverlayPort) Health(_ context.Context) error { return nil }

// ShowFrame puts a frame on screen. The overlay comes up and the frame's
// content replaces whatever was there.
func (m *simOverlayPort) ShowFrame(_ context.Context, frame ports.Frame) error {
	if gate := m.frameGate(); gate != nil {
		gate(frame)
	}

	if _, isPicker := frame.(ports.MonitorSelectFrame); isPicker && m.refuseMonitorSelect {
		return derrors.New(derrors.CodeNotSupported, "no monitor picker on this backend")
	}

	if _, isVim := frame.(ports.VimFrame); isVim && m.refuseVim {
		return derrors.New(derrors.CodeNotSupported, "no vim surface on this backend")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.visible = true
	m.shows++
	clear(m.drawnModes)
	m.recordLocked(frame)

	return nil
}

// RedrawFrame repaints a frame already on screen, without the window sequence.
func (m *simOverlayPort) RedrawFrame(_ context.Context, frame ports.Frame) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.recordLocked(frame)

	return nil
}

// ClearFrame empties the screen and takes the overlay down.
func (m *simOverlayPort) ClearFrame(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.visible = false
	clear(m.drawnModes)

	return nil
}

// SetActiveScreen records the display the overlay was told to draw on.
func (m *simOverlayPort) SetActiveScreen(screen image.Rectangle) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.activeScreen = screen
}

// DrawHintSearch records the query the search input was asked to show. A
// refusing overlay records the ask too, then reports CodeNotSupported.
func (m *simOverlayPort) DrawHintSearch(search ports.HintSearch) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.searchQueries = append(m.searchQueries, search.Query)

	if m.refuseHintSearch {
		return derrors.New(derrors.CodeNotSupported, "no hint search input on this backend")
	}

	return nil
}

func (m *simOverlayPort) HideHintSearch() {}

// VimStatusBar reports a bar vimStatusHeight tall at the bottom of region,
// or none.
func (m *simOverlayPort) VimStatusBar(region image.Rectangle) image.Rectangle {
	if m.vimStatusHeight <= 0 {
		return image.Rectangle{}
	}

	return image.Rect(region.Min.X, region.Max.Y-m.vimStatusHeight, region.Max.X, region.Max.Y)
}

// UpdateGridMatches records the prefix the grid was narrowed to, grid mode's
// per-keystroke path.
func (m *simOverlayPort) UpdateGridMatches(prefix string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.matchPrefixes = append(m.matchPrefixes, prefix)
}

// SetGridHideUnmatched records whether unmatched cells were asked to disappear.
func (m *simOverlayPort) SetGridHideUnmatched(hide bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.hideUnmatched = append(m.hideUnmatched, hide)
}

// ShowGridSubgrid records the cell a subgrid opened inside and its pointer
// stand-in. The pointer goes where UpdateGridPointer records one, since either
// call may carry it (#1492).
func (m *simOverlayPort) ShowGridSubgrid(cell *domainGrid.Cell, pointer ports.GridPointer) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.subgridCells = append(m.subgridCells, cell)
	m.recordGridPointerLocked(domain.ModeGrid, pointer)
}

// UpdateGridPointer records the pointer stand-in a grid surface draws at the
// selection. With cursor follow off it's the only sign of the selection.
func (m *simOverlayPort) UpdateGridPointer(mode domain.Mode, pointer ports.GridPointer) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.gridPointerCalls++
	m.recordGridPointerLocked(mode, pointer)
}

func (m *simOverlayPort) DrawModeIndicator(_, _ int) {}

func (m *simOverlayPort) DrawStickyModifiersIndicator(_, _ int, symbols string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.stickySymbols = append(m.stickySymbols, symbols)
}

func (m *simOverlayPort) DrawVirtualPointer(_, _ int) {}

func (m *simOverlayPort) DrawMouseActionIndicator(
	_ image.Point,
	_ ports.MouseActionIndicatorStyle,
) {
}

func (m *simOverlayPort) ShowIndicator(indicator ports.Indicator) {
	m.setIndicatorVisible(indicator, true)
}

func (m *simOverlayPort) HideIndicator(indicator ports.Indicator) {
	m.setIndicatorVisible(indicator, false)
}

func (m *simOverlayPort) ResizeIndicatorToActiveScreen(_ ports.Indicator) {}

func (m *simOverlayPort) Flush() {}

func (m *simOverlayPort) IsVisible() bool { return m.isVisible() }

// Refresh sizes the overlay to the active display, which makes it visible, so
// a call while idle is caught. It draws no content and is not counted as a show.
func (m *simOverlayPort) Refresh(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.visible = true

	return nil
}

func (m *simOverlayPort) ApplyConfig(cfg *config.Config) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.appliedConfigs = append(m.appliedConfigs, cfg)
}

func (m *simOverlayPort) RefreshStyles() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.styleRefreshes++
}

// SetHiddenInScreenShare sleeps up to a millisecond before it records, like a
// backend setting a window property. Concurrent changes record in any order.
func (m *simOverlayPort) SetHiddenInScreenShare(hidden bool) {
	time.Sleep(rand.N(time.Millisecond))

	m.mu.Lock()
	defer m.mu.Unlock()

	m.screenShareHidden = append(m.screenShareHidden, hidden)
}

// Destroy releases the overlay. A call to this port after it would draw on a
// freed surface.
func (m *simOverlayPort) Destroy() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.destroyed = true
}

func (m *simOverlayPort) screenShareStates() []bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return slices.Clone(m.screenShareHidden)
}

// setShowFrameGate installs (or clears, with nil) the hook ShowFrame calls
// before it draws.
func (m *simOverlayPort) setShowFrameGate(gate func(ports.Frame)) {
	m.gateMu.Lock()
	defer m.gateMu.Unlock()

	m.showFrameGate = gate
}

// frameGate returns the gate currently installed, if any.
func (m *simOverlayPort) frameGate() func(ports.Frame) {
	m.gateMu.Lock()
	defer m.gateMu.Unlock()

	return m.showFrameGate
}

// screen reports the display the overlay was last told about.
func (m *simOverlayPort) screen() image.Rectangle {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.activeScreen
}

// isDestroyed reports whether the overlay has been released.
func (m *simOverlayPort) isDestroyed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.destroyed
}

// recordGridPointerLocked stores what a grid surface was last asked to draw
// where the selection is. Caller must hold m.mu.
func (m *simOverlayPort) recordGridPointerLocked(mode domain.Mode, pointer ports.GridPointer) {
	if m.gridPointers == nil {
		m.gridPointers = make(map[domain.Mode]ports.GridPointer)
	}

	m.gridPointers[mode] = pointer
}

// recordLocked stores what a frame put on screen. The caller holds m.mu.
func (m *simOverlayPort) recordLocked(frame ports.Frame) {
	switch drawn := frame.(type) {
	case ports.HintsFrame:
		m.hintFrames = append(m.hintFrames, drawn)
	case ports.GridFrame:
		m.gridDraws = append(m.gridDraws, simGridDraw{grid: drawn.Grid, input: drawn.Input})
	case ports.RecursiveGridFrame:
		m.recursiveGridDraws = append(m.recursiveGridDraws, drawn.Bounds)
	case ports.BisectFrame:
		m.bisectDraws = append(m.bisectDraws, drawn)
	case ports.VimFrame:
		m.vimDraws = append(m.vimDraws, drawn)
	case ports.MonitorSelectFrame:
		m.monitorDraws = append(m.monitorDraws, slices.Clone(drawn.Targets))
	case ports.ScrollFrame:
		// Scroll has no surface content, only indicators, so the screen stays
		// empty.
		return
	}

	if m.drawnModes == nil {
		m.drawnModes = make(map[domain.Mode]bool)
	}

	m.drawnModes[frame.Mode()] = true
}

func (m *simOverlayPort) setIndicatorVisible(indicator ports.Indicator, visible bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.indicatorVisible == nil {
		m.indicatorVisible = make(map[ports.Indicator]bool)
	}

	m.indicatorVisible[indicator] = visible
}

// vimDrawCount reports how many vim frames were drawn.
func (m *simOverlayPort) vimDrawCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.vimDraws)
}

// drawnModeNames reports every mode with content on screen, sorted so failure
// messages are stable.
func (m *simOverlayPort) drawnModeNames() []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	names := make([]string, 0, len(m.drawnModes))
	for mode := range m.drawnModes {
		names = append(names, domain.ModeString(mode))
	}

	sort.Strings(names)

	return names
}

// modeIndicatorVisibility reports the visibility the mode indicator was last asked for,
// and whether it was ever asked at all.
func (m *simOverlayPort) modeIndicatorVisibility() (bool, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	visible, asked := m.indicatorVisible[ports.ModeIndicator]

	return visible, asked
}

// searchInputAskCount reports how many times the overlay was asked to show the
// search input. It counts asks since a refusing overlay records, then declines
// them.
func (m *simOverlayPort) searchInputAskCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.searchQueries)
}

// monitorDrawCount reports how many times the monitor picker was drawn.
func (m *simOverlayPort) monitorDrawCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.monitorDraws)
}

func (m *simOverlayPort) lastMonitorTargets() []ports.MonitorSelectTarget {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.monitorDraws) == 0 {
		return nil
	}

	return m.monitorDraws[len(m.monitorDraws)-1]
}

func (m *simOverlayPort) stickyIndicatorDrawCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.stickySymbols)
}

func (m *simOverlayPort) lastRecursiveGridBounds() (image.Rectangle, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.recursiveGridDraws) == 0 {
		return image.Rectangle{}, false
	}

	return m.recursiveGridDraws[len(m.recursiveGridDraws)-1], true
}

// bisectDrawCount reports how many times the bisect region was drawn, shows
// and redraws together.
func (m *simOverlayPort) bisectDrawCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.bisectDraws)
}

func (m *simOverlayPort) lastBisectFrame() (ports.BisectFrame, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.bisectDraws) == 0 {
		return ports.BisectFrame{}, false
	}

	return m.bisectDraws[len(m.bisectDraws)-1], true
}

// lastVimFrame returns the most recent vim frame, and whether one was drawn.
func (m *simOverlayPort) lastVimFrame() (ports.VimFrame, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.vimDraws) == 0 {
		return ports.VimFrame{}, false
	}

	return m.vimDraws[len(m.vimDraws)-1], true
}

// showCount reports how many times a frame was put on screen with the window
// sequence, which is what a keystroke must not pay for.
func (m *simOverlayPort) showCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.shows
}

func (m *simOverlayPort) isVisible() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.visible
}

func (m *simOverlayPort) hintDrawCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.hintFrames)
}

// lastHintLabels returns the labels of the most recent hints frame.
func (m *simOverlayPort) lastHintLabels() []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.hintFrames) == 0 {
		return nil
	}

	last := m.hintFrames[len(m.hintFrames)-1]

	labels := make([]string, len(last.Hints))
	for i, h := range last.Hints {
		labels[i] = h.Label()
	}

	return labels
}

// lastHintMatchedPrefixes returns the highlighted label prefix of each hint in
// the last hints frame, by label.
func (m *simOverlayPort) lastHintMatchedPrefixes() map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.hintFrames) == 0 {
		return nil
	}

	last := m.hintFrames[len(m.hintFrames)-1]

	prefixes := make(map[string]string, len(last.Hints))
	for _, h := range last.Hints {
		prefixes[h.Label()] = h.MatchedPrefix()
	}

	return prefixes
}

// lastHintScreen returns the display the most recent hints frame was drawn
// against, and whether one was ever drawn.
func (m *simOverlayPort) lastHintScreen() (image.Rectangle, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.hintFrames) == 0 {
		return image.Rectangle{}, false
	}

	return m.hintFrames[len(m.hintFrames)-1].Screen, true
}

func (m *simOverlayPort) lastGrid() *domainGrid.Grid {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.gridDraws) == 0 {
		return nil
	}

	return m.gridDraws[len(m.gridDraws)-1].grid
}

// gridDrawCount reports how many times the whole grid was drawn. Narrowing must
// not redraw the grid.
func (m *simOverlayPort) gridDrawCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.gridDraws)
}

// matchUpdateCount reports how many times the grid's matches were updated.
func (m *simOverlayPort) matchUpdateCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.matchPrefixes)
}

// lastMatchPrefix reports the prefix the grid was last narrowed to, and
// whether it was ever narrowed at all.
func (m *simOverlayPort) lastMatchPrefix() (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.matchPrefixes) == 0 {
		return "", false
	}

	return m.matchPrefixes[len(m.matchPrefixes)-1], true
}

// lastHideUnmatched reports whether unmatched cells were last asked to hide.
func (m *simOverlayPort) lastHideUnmatched() (bool, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.hideUnmatched) == 0 {
		return false, false
	}

	return m.hideUnmatched[len(m.hideUnmatched)-1], true
}

// lastGridPointer reports the pointer grid mode's surface was last asked to
// draw, and whether it was ever asked. Recursive grid's pointer is part of its
// frame.
func (m *simOverlayPort) lastGridPointer() (ports.GridPointer, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	pointer, drawn := m.gridPointers[domain.ModeGrid]

	return pointer, drawn
}

// subgridCount reports how many subgrids were opened.
func (m *simOverlayPort) subgridCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.subgridCells)
}

// gridSurfaceUpdates counts incremental changes to the grid surface
// (narrowing, opening a subgrid, moving the pointer). A backend that paints
// the whole surface repaints once per update.
func (m *simOverlayPort) gridSurfaceUpdates() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.matchPrefixes) + len(m.subgridCells) + m.gridPointerCalls
}

// recursiveGridDrawCount reports how many times the recursive grid was drawn.
func (m *simOverlayPort) recursiveGridDrawCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.recursiveGridDraws)
}

// lastAppliedConfig returns the configuration a reload last handed the
// overlay, and whether one ever reached it.
func (m *simOverlayPort) lastAppliedConfig() (*config.Config, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.appliedConfigs) == 0 {
		return nil, false
	}

	return m.appliedConfigs[len(m.appliedConfigs)-1], true
}

// styleRefreshCount reports how many times a theme change asked the overlay to
// re-resolve its Styles.
func (m *simOverlayPort) styleRefreshCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.styleRefreshes
}

// --- scripted accessibility port ------------------------------------------

// simClick is one recorded point action (click, mouse down, ...).
type simClick struct {
	action    action.Type
	point     image.Point
	modifiers action.Modifiers
	// midGlide is set when the cursor's glide was still running.
	midGlide bool
}

// simAXPort plays the role of the OS accessibility tree. It serves a fixed
// set of fixture elements and records every action the app performs.
type simAXPort struct {
	mu         sync.Mutex
	elements   []*element.Element
	clicks     []simClick
	cursor     *simCursor
	scrolls    []image.Point
	scrollMods []action.Modifiers
	releases   int

	// clickErr is returned by each click at a point, as when the desktop
	// refuses a synthetic click.
	clickErr error

	// filters is the element filter each scan was handed, in order.
	filters []ports.ElementFilter

	// focusedApp is where the fixture desktop routes keystrokes, and
	// focusedAppQueries counts lookups. On macOS a lookup is an IPC call that
	// a busy app can stall.
	focusedApp        string
	focusedAppQueries int

	// mcDetection is the Mission Control detection setting the app last
	// handed the port.
	mcDetection bool

	// prime replaces the platform's tree warmup when a journey sets it. Left
	// nil, every application reports ready at once.
	prime func(ctx context.Context, bundleID string) (bool, error)

	// scanGate, if set, runs at the start of each scan outside the port's
	// lock, so a journey can hold a scan open.
	scanGate func()

	// focusGate, if set, runs once at the start of the next focused-app
	// lookup, outside the port's lock.
	focusGate func()
}

var _ ports.AccessibilityPort = (*simAXPort)(nil)

func (a *simAXPort) Health(_ context.Context) error { return nil }

func (a *simAXPort) ClickableElements(
	_ context.Context,
	filter ports.ElementFilter,
) ([]*element.Element, error) {
	a.mu.Lock()
	gate := a.scanGate
	a.mu.Unlock()

	if gate != nil {
		gate()
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.filters = append(a.filters, filter)

	out := make([]*element.Element, len(a.elements))
	copy(out, a.elements)

	return out, nil
}

func (a *simAXPort) UpdateClickableRoles(_ []string) {}

func (a *simAXPort) UpdateMissionControlDetection(enabled bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.mcDetection = enabled
}

func (a *simAXPort) PerformActionAtPoint(
	_ context.Context,
	actionType action.Type,
	point image.Point,
	modifiers action.Modifiers,
) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.clicks = append(a.clicks, simClick{
		action:    actionType,
		point:     point,
		modifiers: modifiers,
		midGlide:  a.cursor.isGliding(),
	})

	return a.clickErr
}

func (a *simAXPort) Scroll(
	_ context.Context,
	deltaX, deltaY int,
	modifiers action.Modifiers,
) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.scrolls = append(a.scrolls, image.Point{X: deltaX, Y: deltaY})
	a.scrollMods = append(a.scrollMods, modifiers)

	return nil
}

func (a *simAXPort) ReleaseHeldButtons(_ context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.releases++

	return nil
}

func (a *simAXPort) FocusedAppBundleID(_ context.Context) (string, error) {
	a.mu.Lock()
	gate := a.focusGate
	a.focusGate = nil
	a.mu.Unlock()

	if gate != nil {
		gate()
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.focusedAppQueries++

	return a.focusedApp, nil
}

func (a *simAXPort) PrimeApplication(ctx context.Context, bundleID string) (bool, error) {
	a.mu.Lock()
	prime := a.prime
	a.mu.Unlock()

	if prime == nil {
		return true, nil
	}

	return prime(ctx, bundleID)
}

func (a *simAXPort) setPrime(prime func(ctx context.Context, bundleID string) (bool, error)) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.prime = prime
}

// setFocusGate makes the next focused app lookup run gate first.
func (a *simAXPort) setFocusGate(gate func()) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.focusGate = gate
}

// setScanGate makes each scan run gate first.
func (a *simAXPort) setScanGate(gate func()) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.scanGate = gate
}

// setElements replaces the accessibility tree, the way a display change that
// relaid out or closed windows leaves it.
func (a *simAXPort) setElements(elements []*element.Element) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.elements = elements
}

// scanFilters reports the element filter each scan was handed, in order.
func (a *simAXPort) scanFilters() []ports.ElementFilter {
	a.mu.Lock()
	defer a.mu.Unlock()

	return slices.Clone(a.filters)
}

// setFocusedApp changes which application the fixture desktop reports as
// focused.
func (a *simAXPort) setFocusedApp(bundleID string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.focusedApp = bundleID
}

func (a *simAXPort) missionControlDetection() bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.mcDetection
}

// focusedAppQueryCount reports how many times the app has asked which
// application is focused.
func (a *simAXPort) focusedAppQueryCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.focusedAppQueries
}

// failClicks makes every later click at a point fail with err.
func (a *simAXPort) failClicks(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.clickErr = err
}

func (a *simAXPort) recordedClicks() []simClick {
	a.mu.Lock()
	defer a.mu.Unlock()

	out := make([]simClick, len(a.clicks))
	copy(out, a.clicks)

	return out
}

func (a *simAXPort) recordedScrolls() []image.Point {
	a.mu.Lock()
	defer a.mu.Unlock()

	out := make([]image.Point, len(a.scrolls))
	copy(out, a.scrolls)

	return out
}

// recordedScrollModifiers is the modifier set each recorded scroll carried,
// in the same order as recordedScrolls.
func (a *simAXPort) recordedScrollModifiers() []action.Modifiers {
	a.mu.Lock()
	defer a.mu.Unlock()

	out := make([]action.Modifiers, len(a.scrollMods))
	copy(out, a.scrollMods)

	return out
}

func (a *simAXPort) releaseCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.releases
}

// --- hotkey backend fake ---------------------------------------------------

// simHotkeyPort fakes the OS global hotkey backend. The harness presses a
// chord by calling the callback the app registered for it.
type simHotkeyPort struct {
	mu        sync.Mutex
	nextID    ports.HotkeyID
	callbacks map[ports.HotkeyID]ports.HotkeyCallback
	keys      map[ports.HotkeyID]string
	// refused is a chord another program holds, which Register turns down.
	refused string
	// registrations counts the chords the backend took since the harness came
	// up.
	registrations int
	// listenerDown makes the backend take every chord and listen for none,
	// which is how a Wayland evdev listener fails.
	listenerDown bool
	// permissionDenied refuses every chord, as macOS refuses the hotkey tap
	// without the Accessibility permission.
	permissionDenied *atomic.Bool
}

var _ ports.HotkeyPort = (*simHotkeyPort)(nil)

func (p *simHotkeyPort) HealthCheck() bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	return !p.listenerDown
}

func (p *simHotkeyPort) Register(
	keyString string,
	callback ports.HotkeyCallback,
) (ports.HotkeyID, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if keyString == p.refused {
		return 0, derrors.New(derrors.CodeHotkeyRegisterFailed, "the chord is taken")
	}

	if p.permissionDenied != nil && p.permissionDenied.Load() {
		return 0, derrors.New(derrors.CodeHotkeyRegisterFailed, "no accessibility permission")
	}

	if p.callbacks == nil {
		p.callbacks = make(map[ports.HotkeyID]ports.HotkeyCallback)
		p.keys = make(map[ports.HotkeyID]string)
	}

	p.nextID++
	p.callbacks[p.nextID] = callback
	p.keys[p.nextID] = keyString
	p.registrations++

	return p.nextID, nil
}

func (p *simHotkeyPort) Unregister(hotkeyID ports.HotkeyID) {
	p.mu.Lock()
	defer p.mu.Unlock()

	delete(p.callbacks, hotkeyID)
	delete(p.keys, hotkeyID)
}

func (p *simHotkeyPort) UnregisterAll() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.callbacks = nil
	p.keys = nil
}

// registrationCount reports how many chords the backend took since the
// harness came up.
func (p *simHotkeyPort) registrationCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.registrations
}

// setListenerDown stops or starts the backend's listener.
func (p *simHotkeyPort) setListenerDown(down bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.listenerDown = down
}

// registered counts the chords the backend holds.
func (p *simHotkeyPort) registered() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	return len(p.keys)
}

// callbackFor returns the callback registered for the given canonical chord.
func (p *simHotkeyPort) callbackFor(keyString string) ports.HotkeyCallback {
	p.mu.Lock()
	defer p.mu.Unlock()

	for id, key := range p.keys {
		if key == keyString {
			return p.callbacks[id]
		}
	}

	return nil
}

// --- cursor recorder -------------------------------------------------------

// simCursor tracks the virtual cursor the system port exposes.
type simCursor struct {
	mu    sync.Mutex
	pos   image.Point
	moves []image.Point
	// gliding models a smooth cursor glide, which runs until a settle.
	gliding bool
}

func (c *simCursor) moveTo(p image.Point) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.pos = p
	c.moves = append(c.moves, p)
}

// glideTo moves the cursor as smooth_cursor would, with the glide still
// running until a settle.
func (c *simCursor) glideTo(p image.Point) {
	c.moveTo(p)

	c.mu.Lock()
	defer c.mu.Unlock()

	c.gliding = true
}

func (c *simCursor) settle() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.gliding = false
}

func (c *simCursor) isGliding() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.gliding
}

// simSystemPort adds ports.CursorSettler to the system mock, ending the
// cursor's glide.
type simSystemPort struct {
	*mocks.MockSystemPort

	cursor *simCursor
}

func (s simSystemPort) SettleCursor(context.Context) error {
	s.cursor.settle()

	return nil
}

func (c *simCursor) position() image.Point {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.pos
}

func (c *simCursor) moveCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return len(c.moves)
}

// --- harness ---------------------------------------------------------------

// simEventTap is the shared event tap mock plus a drain hook. drain does what
// a real tap's teardown does when it delivers queued keys
// (`dispatchWg.Wait()` on Linux, `stopDispatcher` on macOS).
type simEventTap struct {
	*mocks.MockEventTapPort

	drain func()
	// permissionReturns counts the times the permission came back after the
	// taps went off, as the macOS tap reports it.
	permissionReturns atomic.Int64
}

var (
	_ ports.EventTapPort            = (*simEventTap)(nil)
	_ ports.EventTapLivenessChecker = (*simEventTap)(nil)
)

func (t *simEventTap) CheckLiveness() ports.TapLiveness {
	return ports.TapLiveness{PermissionReturns: int(t.permissionReturns.Load())}
}

func (t *simEventTap) Destroy() {
	if t.drain != nil {
		t.drain()
	}

	t.MockEventTapPort.Destroy()
}

type simHarness struct {
	t   testing.TB
	app *app.App
	// appearance is the fixture desktop's light/dark state, read by the
	// system port the app resolves its theme through.
	appearance *atomic.Bool
	overlay    *simOverlayPort
	ax         *simAXPort
	vision     *simVisionPort
	cursor     *simCursor
	hotkeys    *simHotkeyPort
	// tap is the port the app was wired with: the shared mock, whose methods
	// promote through, plus the drain a shutdown journey drives.
	tap *simEventTap
	// watcher is the platform app watcher. Journeys drive focus changes
	// through its activation event.
	watcher *mocks.MockAppWatcherPort
	// clipboard records what copy_text wrote.
	clipboard *mocks.MockClipboardPort
	keyFeed   *mocks.MockKeyFeedPort
	desktop   *simDesktop
	// system is the platform system port, for a journey that changes what
	// the platform returns (a screen capture permission not granted).
	system *mocks.MockSystemPort
	// screenCapture is the fixture desktop's screen-recording permission.
	screenCapture *simScreenCapture
	// accessibility is the fixture desktop's Accessibility permission.
	accessibility *simAccessibility
	// tray is the in-memory tray the systray component builds its menu on.
	tray    *mocks.MockSystrayPort
	runDone chan error
}

// simAccessibility is the Accessibility permission the system port reports,
// and the notifications the app showed.
type simAccessibility struct {
	denied atomic.Bool

	mu            sync.Mutex
	notifications []string
}

func (a *simAccessibility) notify(title string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.notifications = append(a.notifications, title)
}

func (a *simAccessibility) notified() []string {
	a.mu.Lock()
	defer a.mu.Unlock()

	return slices.Clone(a.notifications)
}

// simScreenCapture is the screen-recording permission the system port
// reports. It starts granted. A journey that denies it replies to the consent
// dialog through consents, and a granted reply grants it, as on macOS.
type simScreenCapture struct {
	denied   atomic.Bool
	requests atomic.Int32
	consents chan ports.ScreenCaptureConsent
}

func (s *simScreenCapture) request(ctx context.Context) ports.ScreenCaptureConsent {
	s.requests.Add(1)

	select {
	case consent := <-s.consents:
		if consent == ports.ScreenCaptureGranted {
			s.denied.Store(false)
		}

		return consent
	case <-ctx.Done():
		return ports.ScreenCaptureCanceled
	}
}

// focusApp switches the fixture desktop to another app, then has the watcher
// announce the activation.
func (h *simHarness) focusApp(appName, bundleID string) {
	h.ax.setFocusedApp(bundleID)
	h.watcher.EmitActivate(appName, bundleID)
}

// switchToDarkMode flips the fixture desktop's appearance and notifies the app
// the way a platform theme observer does.
func (h *simHarness) switchToDarkMode() {
	h.appearance.Store(true)
	h.app.HandleThemeChange(true)
}

// changeScreen rearranges the fixture desktop to displays, then notifies the
// app like a platform screen observer does.
func (h *simHarness) changeScreen(displays ...simDisplay) {
	h.t.Helper()

	if len(displays) == 0 {
		h.t.Fatal("changeScreen needs at least one display")
	}

	h.desktop.set(displays)
	h.app.HandleScreenParametersChange()
}

// simConfig returns the default config with the standard mode bindings set
// explicitly. Tests mutate it before newSimHarness. Linux ships an empty
// [hotkeys] table (config_linux.go), so journeys declare their own bindings.
func simConfig() *config.Config {
	// Underived defaults, since buildSimHarness derives them like the daemon's
	// loader.
	cfg := config.DefaultConfigForDecoding()
	cfg.Hotkeys.Bindings = map[string][]string{
		hintsHotkey:         {"hints"},
		gridHotkey:          {"grid"},
		recursiveGridHotkey: {"recursive_grid"},
		bisectHotkey:        {"bisect"},
		scrollHotkey:        {stepScroll},
	}

	return cfg
}

// unpressedOverrideKey binds a per-app override that no journey presses.
// Declaring any override makes a keystroke resolve the focused app.
const unpressedOverrideKey = "F13"

// perAppHotkeyOverride is one mode's per-app hotkey override: the steps the
// given key runs while that application is focused.
func perAppHotkeyOverride(bundleID, key string, steps ...string) config.AppConfig {
	return config.AppConfig{
		BundleID: bundleID,
		Hotkeys:  map[string]config.StringOrStringArray{key: steps},
	}
}

// firstGridLabelKey returns the lowercase first character of a drawn cell's
// label, the key a user would press to start narrowing to it.
func firstGridLabelKey(sim *simHarness) string {
	grid := sim.overlay.lastGrid()

	cells := grid.Cells()
	if len(cells) == 0 {
		sim.t.Fatal("grid drawn with zero cells")
	}

	label := cells[0].Coordinate()
	if label == "" {
		sim.t.Fatal("grid cell drawn without a label")
	}

	return strings.ToLower(string([]rune(label)[0]))
}

// simDisplay is one monitor of the simulated desktop. A zero scale is 1.
type simDisplay struct {
	name   string
	bounds image.Rectangle
	scale  float64
}

// simDesktop is the fixture desktop's display arrangement. A display change
// rearranges it while the app reads it, so it sits behind a mutex.
type simDesktop struct {
	mu       sync.Mutex
	displays []simDisplay
	// window is the focused window the system port reports when hasWindow
	// is set. Otherwise it reports the active screen.
	window    image.Rectangle
	hasWindow bool
}

// focusWindow gives the fixture desktop a focused window at bounds. The system
// port reports it in place of the active screen.
func (d *simDesktop) focusWindow(bounds image.Rectangle) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.window = bounds
	d.hasWindow = true
}

func (d *simDesktop) focusedWindow() (image.Rectangle, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.window, d.hasWindow
}

func (d *simDesktop) set(displays []simDisplay) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.displays = slices.Clone(displays)
}

func (d *simDesktop) all() []simDisplay {
	d.mu.Lock()
	defer d.mu.Unlock()

	return slices.Clone(d.displays)
}

// newSimHarness builds and starts the real app wired to the simulation fakes
// on a single default display.
func newSimHarness(
	tb testing.TB,
	cfg *config.Config,
	elements []*element.Element,
) *simHarness {
	tb.Helper()

	return newSimHarnessWithDisplays(tb, cfg, elements, []simDisplay{
		{name: defaultDisplayName, bounds: simScreen},
	})
}

// newSimHarnessWithDisplays builds and starts the real app on a desktop with
// the given displays. Cleanup fails the test on unclean shutdown. The cursor
// starts on the first display.
func newSimHarnessWithDisplays(
	tb testing.TB,
	cfg *config.Config,
	elements []*element.Element,
	displays []simDisplay,
) *simHarness {
	tb.Helper()

	recorder := &simOverlayPort{}

	return buildSimHarness(tb, cfg, elements, displays, recorder, recorder)
}

// newSimHarnessRefusingHintSearch builds the app on an overlay that refuses
// the hint search badge with CodeNotSupported, as the Linux overlay does.
func newSimHarnessRefusingHintSearch(
	tb testing.TB,
	cfg *config.Config,
	elements []*element.Element,
) *simHarness {
	tb.Helper()

	recorder := &simOverlayPort{refuseHintSearch: true}

	return buildSimHarness(tb, cfg, elements, []simDisplay{
		{name: defaultDisplayName, bounds: simScreen},
	}, recorder, recorder)
}

// newSimHarnessHeadlessOverlay builds the app on an overlay with no monitor
// picker or vim surface. Its overlay recorder is nil, so it suits only
// journeys that expect a refusal.
func newSimHarnessHeadlessOverlay(
	tb testing.TB,
	cfg *config.Config,
	displays []simDisplay,
) *simHarness {
	tb.Helper()

	return buildSimHarness(
		tb,
		cfg,
		nil,
		displays,
		&simOverlayPort{refuseMonitorSelect: true, refuseVim: true},
		nil,
	)
}

// buildSimHarness wires the app with the given overlay port. recorder is that
// same port when the journey reads from it, nil otherwise.
func buildSimHarness(
	tb testing.TB,
	cfg *config.Config,
	elements []*element.Element,
	displays []simDisplay,
	overlayPort ports.OverlayPort,
	recorder *simOverlayPort,
) *simHarness {
	tb.Helper()

	if len(displays) == 0 {
		tb.Fatal("buildSimHarness needs at least one display")
	}

	// The app gets the written and derived configs, as the daemon does from
	// the loader (`neru config set grid.characters` relabels the grid).
	written := cfg

	running, deriveErr := loader.DeepCopyConfig(written)
	if deriveErr != nil {
		tb.Fatalf("deep copy config failed: %v", deriveErr)
	}

	loader.ResolveDerived(running)

	cfg = running

	cursor := &simCursor{pos: displays[0].bounds.Min.Add(
		image.Point{X: displays[0].bounds.Dx() / 2, Y: displays[0].bounds.Dy() / 2},
	)}
	axPort := &simAXPort{elements: elements, focusedApp: simFixtureBundleID, cursor: cursor}
	vision := simVision(recorder)
	appearance := &atomic.Bool{}
	watcher := &mocks.MockAppWatcherPort{}
	accessibility := &simAccessibility{}
	hotkeys := &simHotkeyPort{permissionDenied: &accessibility.denied}
	tap := &simEventTap{MockEventTapPort: &mocks.MockEventTapPort{}}
	desktop := &simDesktop{}
	desktop.set(displays)

	screenCapture := &simScreenCapture{consents: make(chan ports.ScreenCaptureConsent)}

	// The active screen is wherever the cursor currently is, matching how the
	// real system port resolves it.
	activeBounds := func() image.Rectangle {
		current := desktop.all()

		pos := cursor.position()
		for _, display := range current {
			if pos.In(display.bounds) {
				return display.bounds
			}
		}

		return current[0].bounds
	}

	system := &mocks.MockSystemPort{
		IsDarkModeFunc: func() bool {
			return appearance.Load()
		},
		CheckPermissionsFunc: func(_ context.Context) error {
			if accessibility.denied.Load() {
				return derrors.New(derrors.CodeAccessibilityDenied, "not granted")
			}

			return nil
		},
		ShowNotificationFunc: func(_ context.Context, title, _ string) error {
			accessibility.notify(title)

			return nil
		},
		ScreenBoundsFunc: func(_ context.Context) (image.Rectangle, error) {
			return activeBounds(), nil
		},
		ScreenScaleFunc: func(_ context.Context, bounds image.Rectangle) (float64, error) {
			// Empty bounds mean the screen under the cursor (ports.SystemPort).
			if bounds.Empty() {
				bounds = activeBounds()
			}

			for _, display := range desktop.all() {
				if display.bounds == bounds && display.scale > 0 {
					return display.scale, nil
				}
			}

			return 1, nil
		},
		ScreensFunc: func(_ context.Context) ([]ports.Screen, error) {
			current := desktop.all()

			screens := make([]ports.Screen, len(current))
			for idx, display := range current {
				screens[idx] = ports.Screen{Name: display.name, Bounds: display.bounds}
			}

			return screens, nil
		},
		FocusedWindowBoundsFunc: func(_ context.Context) (image.Rectangle, bool, error) {
			if window, ok := desktop.focusedWindow(); ok {
				return window, true, nil
			}

			return activeBounds(), true, nil
		},
		MoveCursorToPointFunc: func(_ context.Context, point image.Point, bypassSmooth bool) error {
			if bypassSmooth {
				cursor.moveTo(point)
			} else {
				cursor.glideTo(point)
			}

			return nil
		},
		CursorPositionFunc: func(_ context.Context) (image.Point, error) {
			return cursor.position(), nil
		},
		CheckScreenCapturePermissionFunc: func(context.Context) bool {
			return !screenCapture.denied.Load()
		},
		RequestScreenCapturePermissionFunc: screenCapture.request,
	}

	clipboard := &mocks.MockClipboardPort{}
	keyFeed := &mocks.MockKeyFeedPort{}
	tray := &mocks.MockSystrayPort{}

	application, err := app.New(
		app.WithConfig(cfg),
		app.WithWrittenConfig(written),
		app.WithConfigPath(""),
		app.WithLogger(zap.NewNop()),
		app.WithEventTap(tap),
		app.WithIPCServer(&mocks.MockIPCPort{}),
		app.WithWatcher(watcher),
		app.WithHotkeyService(hotkeys),
		app.WithOverlayPort(overlayPort),
		app.WithSystemPort(simSystemPort{MockSystemPort: system, cursor: cursor}),
		app.WithAccessibility(axPort),
		app.WithMouse(axPort),
		app.WithVisionPort(vision),
		app.WithClipboard(clipboard),
		app.WithKeyFeed(keyFeed),
		app.WithSystrayPort(tray),
	)
	if err != nil {
		tb.Fatalf("app.New failed: %v", err)
	}

	sim := &simHarness{
		t:             tb,
		app:           application,
		appearance:    appearance,
		overlay:       recorder,
		ax:            axPort,
		vision:        vision,
		system:        system,
		cursor:        cursor,
		hotkeys:       hotkeys,
		tap:           tap,
		clipboard:     clipboard,
		keyFeed:       keyFeed,
		watcher:       watcher,
		desktop:       desktop,
		screenCapture: screenCapture,
		accessibility: accessibility,
		tray:          tray,
		runDone:       make(chan error, 1),
	}

	// Subscribed before Run, so the ready event cannot be missed.
	startup, stopStartup := application.Events().Subscribe(64)

	go func() {
		sim.runDone <- application.Run()
	}()

	tb.Cleanup(func() {
		application.Stop()

		select {
		case runErr := <-sim.runDone:
			if runErr != nil && !errors.Is(runErr, context.Canceled) &&
				!derrors.IsCode(runErr, derrors.CodeContextCanceled) {
				tb.Errorf("Run() returned an unexpected error after Stop(): %v", runErr)
			}
		case <-time.After(simShutdownBudget):
			tb.Errorf("app did not stop within %v", simShutdownBudget)
		}

		application.Cleanup()
	})

	// Run starts the watcher last of its setup steps (lifecycle.go). Once it
	// runs, focus changes get to the app.
	sim.waitFor("the app watcher running", watcher.Started)

	// Then wait for ready, so a journey subscribing to the bus doesn't see it
	// among its own events.
	awaitReady(tb, startup)
	stopStartup()

	return sim
}

// awaitReady waits for the ready event on events.
func awaitReady(tb testing.TB, events <-chan event.Event) {
	tb.Helper()

	deadline := time.After(simWaitHeadroom)

	for {
		select {
		case evt := <-events:
			if evt.Name == event.Ready {
				return
			}
		case <-deadline:
			tb.Fatalf("app did not publish ready within %v", simWaitHeadroom)
		}
	}
}

// press feeds key strings to the app exactly as the native event tap would.
func (h *simHarness) press(keys ...string) {
	for _, key := range keys {
		h.app.HandleKeyPress(key)
	}
}

// pressHotkey fires a global hotkey chord the way the OS backend does. It
// waits for the app to register the (platform-canonicalized) chord on the
// hotkey port, then invokes the registered callback.
func (h *simHarness) pressHotkey(binding string) {
	h.t.Helper()

	canonical := keyvocab.CanonicalHotkeyForPlatform(binding)

	var callback ports.HotkeyCallback

	h.waitFor("hotkey "+canonical+" registered", func() bool {
		callback = h.hotkeys.callbackFor(canonical)

		return callback != nil
	})

	callback()
}

// typeLabel presses a hint or grid label one character at a time.
func (h *simHarness) typeLabel(label string) {
	for _, r := range strings.ToLower(label) {
		h.press(string(r))
	}
}

// waitFor polls cond until it holds, giving it the default machine headroom.
func (h *simHarness) waitFor(desc string, cond func() bool) {
	h.t.Helper()

	h.waitForWithin(simWaitHeadroom, desc, cond)
}

// waitForWithin polls cond until it holds or budget elapses. It checks cond
// before the clock, so a poll that wakes late from descheduling still asks
// once more (#1324). A wait can outlast budget by one evaluation of cond.
func (h *simHarness) waitForWithin(budget time.Duration, desc string, cond func() bool) {
	h.t.Helper()

	deadline := time.Now().Add(budget)

	for {
		if cond() {
			return
		}

		if !time.Now().Before(deadline) {
			h.t.Fatalf("timed out after %v waiting for %s", budget, desc)
		}

		time.Sleep(simPollInterval)
	}
}

// hotkeysHealth is the hotkeys row of the health reply.
func (h *simHarness) hotkeysHealth() string {
	resp := h.app.HandleCommand(context.Background(), ipc.Command{Action: domain.CommandHealth})
	data, _ := resp.Data.(map[string]any)
	components, _ := data["components"].(map[string]string)

	return components["hotkeys"]
}

// waitMode waits for the app to reach the given mode.
func (h *simHarness) waitMode(mode domain.Mode) {
	h.t.Helper()

	h.waitFor("mode "+domain.ModeString(mode), func() bool {
		return h.app.CurrentMode() == mode
	})
}

// neverMode asserts the app doesn't enter mode within window. The window is
// not scaled for -race, since a starved process passes at any length.
func (h *simHarness) neverMode(mode domain.Mode, window time.Duration) {
	h.t.Helper()

	deadline := time.Now().Add(window)
	for time.Now().Before(deadline) {
		if h.app.CurrentMode() == mode {
			h.t.Fatalf("app unexpectedly entered mode %s", domain.ModeString(mode))
		}

		time.Sleep(simPollInterval)
	}
}

// never asserts cond stays false for window. Not scaled for -race, see
// neverMode.
func (h *simHarness) never(window time.Duration, desc string, cond func() bool) {
	h.t.Helper()

	deadline := time.Now().Add(window)
	for time.Now().Before(deadline) {
		if cond() {
			h.t.Fatalf("unexpectedly saw %s", desc)
		}

		time.Sleep(simPollInterval)
	}
}

// simVisionPort fakes screen reading. It finds one target at the center of
// each scanned region and records the modes on screen at each capture.
type simVisionPort struct {
	*mocks.MockVisionPort

	mu        sync.Mutex
	onScreens [][]string
}

func simVision(overlay *simOverlayPort) *simVisionPort {
	vision := &simVisionPort{MockVisionPort: &mocks.MockVisionPort{}}

	vision.DetectContoursFunc = func(
		_ context.Context,
		bounds image.Rectangle,
		_ config.HintsContourConfig,
	) ([]*element.Element, error) {
		vision.mu.Lock()
		vision.onScreens = append(vision.onScreens, overlay.drawnModeNames())
		vision.mu.Unlock()

		center := bounds.Min.Add(image.Pt(bounds.Dx()/2, bounds.Dy()/2))

		target, err := element.NewElement(
			"contour-target",
			image.Rectangle{Min: center, Max: center.Add(image.Pt(60, 30))},
			element.RoleButton,
		)
		if err != nil {
			return nil, err
		}

		return []*element.Element{target}, nil
	}

	return vision
}

// onScreenAtCaptures reports, per capture so far, which modes had content on
// screen when it was taken.
func (v *simVisionPort) onScreenAtCaptures() [][]string {
	v.mu.Lock()
	defer v.mu.Unlock()

	return slices.Clone(v.onScreens)
}
