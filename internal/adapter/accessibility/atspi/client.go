//go:build linux

package atspi

import (
	"context"
	"errors"
	"image"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/native"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
)

var errClientClosed = errors.New("AT-SPI client is closed")

const (
	a11yBusDest   = "org.a11y.Bus"
	a11yBusPath   = "/org/a11y/bus"
	a11yStatusIfc = "org.a11y.Status"

	atspiRegistryDest = "org.a11y.atspi.Registry"
	atspiRootPath     = dbus.ObjectPath("/org/a11y/atspi/accessible/root")

	atspiAccessibleIfc = "org.a11y.atspi.Accessible"
	atspiComponentIfc  = "org.a11y.atspi.Component"
	atspiTextIfc       = "org.a11y.atspi.Text"

	// ATSPI_COORD_TYPE_SCREEN and ATSPI_COORD_TYPE_WINDOW.
	atspiCoordScreen = uint32(0)
	atspiCoordWindow = uint32(1)

	// AT-SPI state bits (atspi-constants.h). All below 32, so all in word 0.
	atspiStateActive    = 1
	atspiStateEditable  = 7
	atspiStateEnabled   = 8
	atspiStateFocused   = 12
	atspiStateSensitive = 24
	atspiStateShowing   = 25

	// Bits per word in AT-SPI state and role sets.
	atspiBitsPerWord = 32

	// Walk bounds for large trees. With hints.max_depth 0 (unlimited),
	// atspiWalkDepthCeiling still stops a walk in a looping tree.
	atspiMaxNodes         = 2000
	atspiWalkDepthCeiling = 256

	// atspiCallTimeout bounds one D-Bus round trip. Healthy apps reply in
	// milliseconds. On a wedged one the scan skips that node and goes on.
	atspiCallTimeout = 500 * time.Millisecond

	// atspiPropertiesGet is called directly because godbus GetProperty takes no
	// context.
	atspiPropertiesGet = "org.freedesktop.DBus.Properties.Get"

	// Initial capacity for the clickable node slice.
	atspiClickableNodesCap = 128

	// org.a11y.Status D-Bus property names.
	a11yPropIsEnabled    = "IsEnabled"
	a11yPropScreenReader = "ScreenReaderEnabled"

	// Collection.GetMatches returns every matching descendant in one call.
	atspiCollectionIfc = "org.a11y.atspi.Collection"

	// AtspiCollectionMatchType (atspi-constants.h). MATCH_ALL with an empty set
	// matches anything.
	atspiMatchAll = int32(1)
	atspiMatchAny = int32(2)

	// AtspiCollectionSortOrder CANONICAL. Any valid order works.
	atspiSortCanonical = uint32(1)

	// Word counts libatspi marshals role and state sets into
	// (_atspi_match_rule_marshal in at-spi2-core/atspi/atspi-matchrule.c).
	atspiRoleWords  = 5
	atspiStateWords = 2

	// collectionMaxWorkers caps goroutines reading GetMatches results so a big
	// page doesn't flood the bus.
	collectionMaxWorkers = 16
)

// atspiRoleFrame is the AT-SPI role of a top level window.
const atspiRoleFrame = "frame"

// Role names used in both the ordered list and the alias map.
const (
	atspiRolePushButton     = "push button"
	atspiRolePushButtonMenu = "push button menu"
)

// accRef is an AT-SPI (bus name, object path) reference.
type accRef struct {
	Name string
	Path dbus.ObjectPath
}

// atspiExtents mirrors the (iiii) struct returned by Component.GetExtents.
type atspiExtents struct {
	X int32
	Y int32
	W int32
	H int32
}

// Client is the Linux ax.Client. It walks the AT-SPI tree for hints and leaves
// the rest (input, focused app) to the embedded native.Client.
type Client struct {
	*native.Client

	logger         *zap.Logger
	settingsSource ax.SettingsSource
	windowOrigin   windowOriginSource

	// originFailure is the origin source's last failure, so a lasting failure
	// warns once. Any scan goroutine may touch it.
	originFailure atomic.Pointer[string]

	mu        sync.Mutex
	a11y      *dbus.Conn
	a11yReady bool

	a11yMu    sync.Mutex
	activated bool // true once we enabled AT-SPI this session
	closed    bool // true after Close() runs; prevents re-activation
	savedIsOn bool // original IsEnabled before our first enable
	savedSrOn bool // original ScreenReaderEnabled before our first enable

	// titleMatched maps an app_id no AT-SPI app name matches to the bus name
	// last matched by title. titleMissed records title scans that found
	// nothing. Both save findFocusedFrameByTitle a full window read.
	titleMatchedMu sync.Mutex
	titleMatched   map[string]string
	titleMissed    map[string]titleMiss

	// Last window:activate, so frame selection can skip the registry scan. See
	// events.go.
	activeMu     sync.Mutex
	activeWindow *atspiActiveWindow // nil until the first window:activate arrives
	eventsReady  bool               // true once the listener is registered on c.a11y
	eventsStop   chan struct{}      // closed to stop the listener goroutine
	eventsClosed bool               // true after Close; blocks starting a new listener

	// What hints auto-refresh watches, from the last selection and scan.
	// watchMu is a leaf, taken under the mode handler's lock.
	watchMu    sync.Mutex
	watchBus   bool     // the last frame selection reached the AT-SPI bus
	watchFrame accRef   // the frame it selected, zero when none
	watchNodes []string // other bus names the last scan of watchFrame found elements on
	uiWatch    *uiWatcher
}

// New builds the Linux accessibility client. AT-SPI turns on at the first
// hints request, so sessions without hints never touch the a11y status.
func New(logger *zap.Logger, settingsSource ax.SettingsSource) *Client {
	if logger == nil {
		logger = zap.NewNop()
	}

	client := &Client{
		Client:         native.New(logger, settingsSource),
		logger:         logger.Named("accessibility.atspi"),
		settingsSource: settingsSource,
		windowOrigin:   newWindowOriginSource(platform.DetectLinuxBackend(), logger),
	}
	client.uiWatch = newUIWatcher(client.logger, client.dialA11yBus)

	return client
}

// FrontmostWindow returns the active top-level window via AT-SPI.
func (c *Client) FrontmostWindow(ctx context.Context) (ax.Window, error) {
	err := c.ensureA11yEnabled()
	if err != nil {
		c.logger.Warn("Failed to enable AT-SPI accessibility", zap.Error(err))
	}

	conn, err := c.ensureA11yConn()
	if err != nil {
		c.noteWatchFrame(false, accRef{})

		return nil, err
	}

	// Start the window:activate listener once. See events.go.
	c.ensureA11yEvents(conn)

	// Lets a dead registry show as an error, not as "no active frame".
	diag := &atspiScanDiag{}
	ctx = context.WithValue(ctx, atspiScanDiagKey{}, diag)

	// One snapshot for both selection and the window record. A second read
	// could pair a newer identity with the old frame.
	focusedAppID, focusedTitle, _ := linux.FocusedAppIdentity(
		platform.DetectLinuxBackend().String(),
	)

	frame, ok := c.findActiveFrame(ctx, conn, focusedAppID, focusedTitle)
	if !ok {
		// Tell "nothing focused" from a failure. A found frame is returned even
		// if another app errored.
		c.noteWatchFrame(true, accRef{})

		ferr := diag.fatalErr()
		if ferr != nil {
			return nil, scanFailureError(ferr)
		}

		c.logger.Debug("AT-SPI found no active frame")

		// Nothing focused. An empty window gives no hints and no error.
		return &atspiWindow{}, nil
	}

	c.noteWatchFrame(true, frame)

	// The app name costs a round trip, so read it only at debug.
	if ce := c.logger.Check(zap.DebugLevel, "AT-SPI selected active frame"); ce != nil {
		ce.Write(
			zap.String("bus", frame.Name),
			zap.String("app", c.name(ctx, conn, accRef{Name: frame.Name, Path: atspiRootPath})),
		)
	}

	return &atspiWindow{
		ref:          frame,
		valid:        true,
		focusedAppID: focusedAppID,
		focusedTitle: focusedTitle,
	}, nil
}

// FrontmostAndPopoverWindows returns the active window. Popovers are in its
// AT-SPI tree.
func (c *Client) FrontmostAndPopoverWindows(ctx context.Context) ([]ax.Window, error) {
	win, err := c.FrontmostWindow(ctx)
	if err != nil {
		return nil, err
	}

	w, ok := win.(*atspiWindow)
	if !ok || !w.valid {
		return nil, nil
	}

	return []ax.Window{win}, nil
}

// ClickableNodes walks the given window for clickable elements.
func (c *Client) ClickableNodes(
	ctx context.Context,
	root ax.Element,
	roles []string,
	maxDepth int,
	readState bool,
) ([]*element.Element, error) {
	win, ok := root.(*atspiWindow)
	if !ok || !win.valid {
		return nil, nil
	}

	conn, err := c.ensureA11yConn()
	if err != nil {
		return nil, err
	}

	// Lets a hung app show as a timeout, not an empty window.
	diag := &atspiScanDiag{}
	ctx = context.WithValue(ctx, atspiScanDiagKey{}, diag)

	start := time.Now()

	// Focus moved, so the frame is stale. Skip the geometry query, which spawns
	// a process. With no app_id (GNOME without the extension) the walk goes on.
	if !c.focusStableSince(win.focusedAppID, win.focusedTitle) {
		return nil, nil
	}

	place, haveOrigin := c.placementFor(ctx, conn, win)

	// Recheck so a focus change can't pair this frame with another window's
	// origin.
	if !c.focusStableSince(win.focusedAppID, win.focusedTitle) {
		return nil, nil
	}

	depth := c.treeDepth(maxDepth)
	out, path, visited := c.scan(ctx, conn, win.ref, rolesSet(roles),
		c.ignoresClickableCheck(win.focusedAppID), depth, place, readState)
	clipToFrame(out, place.frame)

	if c.visibleCheckFor(win.focusedAppID) {
		out = c.visibleNodes(ctx, conn, win.ref, out, place)
	}

	c.noteWatchNodes(win.ref, out)

	c.logger.Debug("AT-SPI clickable scan complete",
		zap.String("path", path),
		zap.Int("count", len(out)),
		zap.Int("visited", visited),
		zap.Int("max_depth", depth),
		zap.Int("offset_x", place.offset.X),
		zap.Int("offset_y", place.offset.Y),
		zap.Bool("have_origin", haveOrigin),
		zap.Duration("elapsed", time.Since(start)))

	if path == scanPathCollection {
		return elementsFrom(out), nil
	}

	// Report an empty result caused by fatal read errors. A partial result is
	// returned as is.
	if len(out) == 0 {
		ferr := diag.fatalErr()
		if ferr != nil {
			return nil, scanFailureError(ferr)
		}
	}

	return elementsFrom(out), nil
}

// atspiMatchRule mirrors the Collection MatchRule struct (aiia{ss}iaiiasib).
// godbus marshals fields in declaration order.
type atspiMatchRule struct {
	States     []int32
	StateMatch int32
	Attributes map[string]string
	AttrMatch  int32
	Roles      []int32
	RoleMatch  int32
	Interfaces []string
	IfaceMatch int32
	Invert     bool
}

// collectionStates returns SHOWING, plus ENABLED unless anyState.
func collectionStates(anyState bool) []int32 {
	if anyState {
		return stateBitset(atspiStateShowing)
	}

	return stateBitset(atspiStateShowing, atspiStateEnabled)
}

// stateBitset packs state indices into libatspi's 2 word array.
func stateBitset(states ...uint) []int32 {
	words := make([]int32, atspiStateWords)

	for _, s := range states {
		w := s / atspiBitsPerWord
		if int(w) < len(words) {
			words[w] |= 1 << (s % atspiBitsPerWord)
		}
	}

	return words
}

// Close restores org.a11y.Status to its value before our first enable and
// closes the AT-SPI connection.
func (c *Client) Close() error {
	c.watchMu.Lock()
	c.watchBus = false
	c.watchMu.Unlock()

	c.uiWatch.close()

	c.a11yMu.Lock()
	wasActivated := c.activated
	restoreIsOn := c.savedIsOn
	restoreSrOn := c.savedSrOn
	c.closed = true
	c.a11yMu.Unlock()

	if wasActivated {
		err := c.setA11yStatus(restoreSrOn, restoreIsOn)
		if err != nil {
			c.logger.Warn("Failed to restore AT-SPI a11y status", zap.Error(err))
		}
	}

	// Stop the window:activate listener before the connection closes, and stop
	// ensureA11yEvents starting another.
	c.activeMu.Lock()
	if c.eventsStop != nil {
		close(c.eventsStop)
		c.eventsStop = nil
	}

	c.eventsReady = false
	c.eventsClosed = true
	c.activeMu.Unlock()

	c.mu.Lock()
	if c.a11y != nil {
		closeErr := c.a11y.Close()
		if closeErr != nil {
			c.logger.Warn("Failed to close AT-SPI D-Bus connection", zap.Error(closeErr))
		}

		c.a11y = nil
		c.a11yReady = false
	}
	c.mu.Unlock()

	return nil
}

// placement is how a scan maps AT-SPI extents to screen pixels: the coord type
// to read and the offset to add. frame is the window placed the same way, empty
// when unknown.
type placement struct {
	coordType uint32
	offset    image.Point
	frame     image.Rectangle
}

// placementFor returns how to place win's elements, and whether a compositor
// origin was applied. Without an origin, screen coordinates are used as is
// (correct on X11, window relative on native Wayland). With one, elements use
// window coordinates plus the origin, minus the frame's window position (client
// side decorations). GTK 4 needs this because it reports a zero screen origin.
// The source matches the origin to the frame by size and identity.
func (c *Client) placementFor(
	ctx context.Context,
	conn *dbus.Conn,
	win *atspiWindow,
) (placement, bool) {
	screen := placement{coordType: atspiCoordScreen}

	frameRect, frameOK := c.extents(ctx, conn, win.ref, atspiCoordScreen)
	if !frameOK {
		return screen, false
	}

	screen.frame = frameRect

	origin, originKnown, originErr := c.windowOrigin.originFor(windowFrame{
		Width:        frameRect.Dx(),
		Height:       frameRect.Dy(),
		FocusedAppID: win.focusedAppID,
		FocusedTitle: win.focusedTitle,
	})
	if originErr != nil {
		// No origin is routine. A source that fails to respond leaves every hint
		// misplaced, so report it.
		c.reportOriginFailure(originErr)

		return screen, false
	}

	// The source replied, even if with no position, so warn on the next
	// failure.
	c.clearOriginFailure()

	if !originKnown {
		return screen, false
	}

	frameInWindow, ok := c.extents(ctx, conn, win.ref, atspiCoordWindow)
	if !ok {
		// No window coordinates, so fall back to screen coordinates.
		offset := origin.Sub(frameRect.Min)

		return placement{
			coordType: atspiCoordScreen,
			offset:    offset,
			frame:     frameRect.Add(offset),
		}, true
	}

	offset := origin.Sub(frameInWindow.Min)

	return placement{
		coordType: atspiCoordWindow,
		offset:    offset,
		frame:     frameInWindow.Add(offset),
	}, true
}

// Scan paths, as the scan complete log names them.
const (
	scanPathCollection = "collection"
	scanPathWalk       = "walk"
)

// scan returns nodes under root whose role is in roles, no deeper than depth
// (0 for unlimited), and the path used. visited counts walked nodes (0 for
// Collection). anyState keeps disabled elements (hints.ignore_clickable_check).
func (c *Client) scan(
	ctx context.Context,
	conn *dbus.Conn,
	root accRef,
	roles map[string]struct{},
	anyState bool,
	depth int,
	place placement,
	readState bool,
) ([]*atspiNode, string, int) {
	// Try one Collection.GetMatches call first. It has no depth limit, so a limit
	// below the default goes straight to the walk.
	if depth == 0 || depth >= element.DefaultMaxDepth {
		nodes, ok := c.collectViaCollection(ctx, conn, root, roles, anyState, place, readState)
		if ok {
			return nodes, scanPathCollection, 0
		}
	}

	limit := depth
	if limit == 0 {
		limit = atspiWalkDepthCeiling
	}

	out := make([]*atspiNode, 0, atspiClickableNodesCap)
	visited := 0
	c.walk(ctx, conn, root, roles, anyState, 0, limit, &out, &visited, place, readState)

	return out, scanPathWalk, visited
}

// ignoresClickableCheck reports whether hints.ignore_clickable_check is set
// for appID, which keeps disabled elements.
func (c *Client) ignoresClickableCheck(appID string) bool {
	if c.settingsSource == nil {
		return false
	}

	cfg := c.settingsSource()

	return cfg != nil && cfg.ShouldIgnoreClickableCheckForApp(appID)
}

// treeDepth returns maxDepth if set, else hints.max_depth. 0 is unlimited.
func (c *Client) treeDepth(maxDepth int) int {
	if maxDepth > 0 {
		return maxDepth
	}

	if c.settingsSource == nil {
		return element.DefaultMaxDepth
	}

	cfg := c.settingsSource()
	if cfg == nil {
		return element.DefaultMaxDepth
	}

	return cfg.HintsMaxDepth()
}

// collectViaCollection fetches clickable elements with one
// Collection.GetMatches call. It returns false, sending the caller to the walk,
// when Collection is off, no role maps to an AtspiRole, or the toolkit lacks
// it. Results match the walk's.
func (c *Client) collectViaCollection(
	ctx context.Context,
	conn *dbus.Conn,
	root accRef,
	roleSet map[string]struct{},
	anyState bool,
	place placement,
	readState bool,
) ([]*atspiNode, bool) {
	if os.Getenv("NERU_ATSPI_NO_COLLECTION") != "" {
		return nil, false
	}

	ids := deriveTargetRoleIDs(roleSet)
	if len(ids) == 0 {
		// No role maps to an AtspiRole. Skip the empty query.
		return nil, false
	}

	rule := atspiMatchRule{
		States:     collectionStates(anyState),
		StateMatch: atspiMatchAll,
		Attributes: map[string]string{},
		AttrMatch:  atspiMatchAll,
		Roles:      roleBitfield(ids),
		RoleMatch:  atspiMatchAny,
		Interfaces: []string{},
		IfaceMatch: atspiMatchAll,
		Invert:     false,
	}

	var matches []accRef

	err := conn.Object(root.Name, root.Path).
		CallWithContext(ctx, atspiCollectionIfc+".GetMatches", 0,
			rule, atspiSortCanonical, int32(0), true).
		Store(&matches)
	if err != nil {
		c.logger.Debug("AT-SPI Collection.GetMatches unavailable; falling back to walk",
			zap.Error(err))

		// GetMatches skips the leaf helpers, so record a fatal error here for
		// an empty walk to report.
		c.noteCallErr(ctx, err)

		return nil, false
	}

	// Empty can mean an incomplete Collection. The walk is cheap on an empty
	// window, so do it.
	if len(matches) == 0 {
		return nil, false
	}

	// Read matches in parallel over one connection. Each worker writes its own
	// slot, so no lock.
	results := make([]*atspiNode, len(matches))

	sem := make(chan struct{}, collectionMaxWorkers)

	var (
		waitGroup  sync.WaitGroup
		validCount atomic.Int64
	)

	for index, ref := range matches {
		// Cap valid nodes so invalid matches can't crowd them out. validCount
		// lags, and the output loop trims the excess.
		if ctx.Err() != nil || validCount.Load() >= atspiMaxNodes {
			break
		}

		waitGroup.Add(1)

		sem <- struct{}{}

		go func(slot int, ref accRef) {
			defer waitGroup.Done()
			defer func() { <-sem }()

			if ctx.Err() != nil {
				return
			}

			node := c.materializeMatch(ctx, conn, ref, roleSet, place, readState)
			if node != nil {
				results[slot] = node

				validCount.Add(1)
			}
		}(index, ref)
	}

	waitGroup.Wait()

	out := make([]*atspiNode, 0, len(results))

	for _, node := range results {
		if node == nil {
			continue
		}

		out = append(out, node)
		if len(out) >= atspiMaxNodes {
			break
		}
	}

	// Every match went stale. Fall back to the walk.
	if len(out) == 0 {
		return nil, false
	}

	return out, true
}

// materializeMatch turns a GetMatches result into an atspiNode, or nil if the
// walk would drop it. Safe for concurrent use.
func (c *Client) materializeMatch(
	ctx context.Context,
	conn *dbus.Conn,
	ref accRef,
	roleSet map[string]struct{},
	place placement,
	readState bool,
) *atspiNode {
	// A toolkit may return a role we did not ask for.
	roleName := strings.ToLower(c.roleName(ctx, conn, ref))
	if !candidateRole(roleName, roleSet) {
		return nil
	}

	// The match rule can't tell editable text from read only, so read state.
	if roleName == atspiRoleText {
		states, ok := c.states(ctx, conn, ref)
		if !ok {
			return nil
		}

		roleName = effectiveRole(roleName, states)
		if _, ok := roleSet[roleName]; !ok {
			return nil
		}
	}

	return c.readNode(ctx, conn, ref, roleName, place, readState)
}

// D-Bus errors that end a scan: the app left the bus or the connection died.
// UnknownMethod and stale node errors are left out so a healthy window isn't
// reported as failed.
const (
	atspiErrServiceUnknown = "org.freedesktop.DBus.Error.ServiceUnknown"
	atspiErrNoReply        = "org.freedesktop.DBus.Error.NoReply"
	atspiErrDisconnected   = "org.freedesktop.DBus.Error.Disconnected"
)

// children returns ref's children with GetChildren, or ChildCount and
// GetChildAtIndex on older toolkits.
func (c *Client) children(ctx context.Context, conn *dbus.Conn, ref accRef) []accRef {
	obj := conn.Object(ref.Name, ref.Path)

	var kids []accRef

	childrenCtx, cancel := context.WithTimeout(ctx, atspiCallTimeout)
	defer cancel()

	err := obj.CallWithContext(childrenCtx, atspiAccessibleIfc+".GetChildren", 0).Store(&kids)
	if err == nil {
		return kids
	}

	c.noteCallErr(ctx, err)

	var countVar dbus.Variant

	countCtx, cancelCount := context.WithTimeout(ctx, atspiCallTimeout)
	defer cancelCount()

	propErr := obj.CallWithContext(countCtx, atspiPropertiesGet, 0,
		atspiAccessibleIfc, "ChildCount").Store(&countVar)
	if propErr != nil {
		c.noteCallErr(ctx, propErr)

		return nil
	}

	count, _ := countVar.Value().(int32)
	for i := range count {
		var child accRef

		childCtx, cancelChild := context.WithTimeout(ctx, atspiCallTimeout)

		err := obj.CallWithContext(childCtx, atspiAccessibleIfc+".GetChildAtIndex", 0, i).
			Store(&child)

		cancelChild()

		if err != nil {
			c.noteCallErr(ctx, err)

			continue
		}

		kids = append(kids, child)
	}

	return kids
}

// name returns the Name property, used as the element title.
func (c *Client) name(ctx context.Context, conn *dbus.Conn, ref accRef) string {
	callCtx, cancel := context.WithTimeout(ctx, atspiCallTimeout)
	defer cancel()

	return c.propertyString(ctx, conn.Object(ref.Name, ref.Path).
		GoWithContext(callCtx, atspiPropertiesGet, 0, nil, atspiAccessibleIfc, "Name"))
}

// atspiValueRoles are roles whose text becomes the element value, like
// AXValue. effectiveRole maps GTK 3 editable text here. Password text is left
// out so passwords never leave the app.
var atspiValueRoles = map[string]struct{}{atspiRoleEntry: {}, "spin button": {}}

// readNode reads a matched element's bounds, title, description and, for
// atspiValueRoles, value. readState adds identifier and focus, for `neru query
// hints`. Returns nil for a zero size element. The reads share one round trip.
func (c *Client) readNode(
	ctx context.Context,
	conn *dbus.Conn,
	ref accRef,
	roleName string,
	place placement,
	readState bool,
) *atspiNode {
	callCtx, cancel := context.WithTimeout(ctx, atspiCallTimeout)
	defer cancel()

	obj := conn.Object(ref.Name, ref.Path)
	property := func(name string) *dbus.Call {
		return obj.GoWithContext(callCtx, atspiPropertiesGet, 0, nil, atspiAccessibleIfc, name)
	}

	extentsCall := obj.GoWithContext(
		callCtx,
		atspiComponentIfc+".GetExtents",
		0,
		nil,
		place.coordType,
	)
	nameCall := property("Name")
	descriptionCall := property("Description")

	var valueCall, identifierCall, stateCall *dbus.Call
	if _, ok := atspiValueRoles[roleName]; ok {
		valueCall = obj.GoWithContext(callCtx, atspiTextIfc+".GetText", 0, nil, int32(0), int32(-1))
	}

	if readState {
		identifierCall = property("AccessibleId")
		stateCall = obj.GoWithContext(callCtx, atspiAccessibleIfc+".GetState", 0, nil)
	}

	rect, valid := c.extentsFrom(ctx, extentsCall)

	node := &atspiNode{
		ref:         ref,
		id:          string(ref.Path) + "@" + ref.Name,
		role:        roleName,
		rect:        rect.Add(place.offset),
		title:       c.propertyString(ctx, nameCall),
		description: c.propertyString(ctx, descriptionCall),
	}

	if valueCall != nil {
		c.callStore(ctx, valueCall, &node.value)
	}

	if readState {
		node.identifier = c.propertyString(ctx, identifierCall)

		var states []uint32
		if c.callStore(ctx, stateCall, &states) {
			node.focused = atspiStateBit(states, atspiStateFocused)
		}
	}

	if !valid {
		return nil
	}

	return node
}

// callStore waits for call and stores its reply in out.
func (c *Client) callStore(ctx context.Context, call *dbus.Call, out any) bool {
	<-call.Done

	err := call.Store(out)
	if err != nil {
		c.noteCallErr(ctx, err)

		return false
	}

	return true
}

// propertyString waits for a Properties.Get call and returns its string, or
// "" on failure.
func (c *Client) propertyString(ctx context.Context, call *dbus.Call) string {
	var val dbus.Variant
	if !c.callStore(ctx, call, &val) {
		return ""
	}

	s, _ := val.Value().(string)

	return s
}

// states reads ref's state bitfield with one GetState call.
func (c *Client) states(ctx context.Context, conn *dbus.Conn, ref accRef) ([]uint32, bool) {
	callCtx, cancel := context.WithTimeout(ctx, atspiCallTimeout)
	defer cancel()

	var states []uint32

	err := conn.Object(ref.Name, ref.Path).
		CallWithContext(callCtx, atspiAccessibleIfc+".GetState", 0).Store(&states)
	if err != nil || len(states) == 0 {
		c.noteCallErr(ctx, err)

		return nil, false
	}

	return states, true
}

// showingRole returns the element's effective role, and whether it is
// showing, enabled and in roles. Disabled elements get no hint, as on macOS.
// anyState skips the enabled test (hints.ignore_clickable_check).
func (c *Client) showingRole(
	ctx context.Context,
	conn *dbus.Conn,
	ref accRef,
	roles map[string]struct{},
	anyState bool,
	roleName string,
) (string, bool) {
	if !candidateRole(roleName, roles) {
		return roleName, false
	}

	states, read := c.states(ctx, conn, ref)
	if !read || !atspiStateBit(states, atspiStateShowing) ||
		(!anyState && !atspiEnabled(states)) {
		return roleName, false
	}

	roleName = effectiveRole(roleName, states)
	_, wanted := roles[roleName]

	return roleName, wanted
}

// atspiEnabled reports whether an element takes input. GTK 4 sets only
// SENSITIVE, so either bit counts. Collection checks only ENABLED, which is
// fine since GTK 4 has no Collection.
func atspiEnabled(states []uint32) bool {
	return atspiStateBit(states, atspiStateEnabled) || atspiStateBit(states, atspiStateSensitive)
}

// atspiStateBit reports whether bit is set in a GetState bitfield.
func atspiStateBit(states []uint32, bit uint) bool {
	word := bit / atspiBitsPerWord
	if int(word) >= len(states) {
		return false
	}

	return states[word]&(1<<(bit%atspiBitsPerWord)) != 0
}

// frameStates returns a frame's ACTIVE and SHOWING bits.
func (c *Client) frameStates(ctx context.Context, conn *dbus.Conn, ref accRef) (bool, bool) {
	states, ok := c.states(ctx, conn, ref)
	if !ok {
		return false, false
	}

	return atspiStateBit(states, atspiStateActive), atspiStateBit(states, atspiStateShowing)
}

// extents returns the rectangle of an accessible in coordType.
func (c *Client) extents(
	ctx context.Context,
	conn *dbus.Conn,
	ref accRef,
	coordType uint32,
) (image.Rectangle, bool) {
	callCtx, cancel := context.WithTimeout(ctx, atspiCallTimeout)
	defer cancel()

	return c.extentsFrom(ctx, conn.Object(ref.Name, ref.Path).
		GoWithContext(callCtx, atspiComponentIfc+".GetExtents", 0, nil, coordType))
}

// extentsFrom waits for a GetExtents call and returns the rectangle, or false
// on failure or zero size.
func (c *Client) extentsFrom(ctx context.Context, call *dbus.Call) (image.Rectangle, bool) {
	var ext atspiExtents
	if !c.callStore(ctx, call, &ext) || ext.W <= 0 || ext.H <= 0 {
		return image.Rectangle{}, false
	}

	return image.Rect(int(ext.X), int(ext.Y), int(ext.X+ext.W), int(ext.Y+ext.H)), true
}

// walk recursively collects clickable, showing nodes under ref.
func (c *Client) walk(
	ctx context.Context,
	conn *dbus.Conn,
	ref accRef,
	roles map[string]struct{},
	anyState bool,
	depth int,
	maxDepth int,
	out *[]*atspiNode,
	visited *int,
	place placement,
	readState bool,
) {
	if depth > maxDepth || len(*out) >= atspiMaxNodes {
		return
	}

	if ctx.Err() != nil {
		return
	}

	*visited++

	// Roles are already native AT-SPI names. One state read gives both showing
	// and editable.
	roleName, matched := c.showingRole(ctx, conn, ref, roles, anyState,
		strings.ToLower(c.roleName(ctx, conn, ref)))

	if matched {
		node := c.readNode(ctx, conn, ref, roleName, place, readState)
		if node != nil {
			*out = append(*out, node)
		}
	}

	for _, child := range c.children(ctx, conn, ref) {
		c.walk(ctx, conn, child, roles, anyState, depth+1, maxDepth, out, visited, place, readState)
	}
}
