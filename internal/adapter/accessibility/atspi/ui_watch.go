//go:build linux

package atspi

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/ports"
)

// Hints auto-refresh on Linux. While hints are open, a goroutine of its own
// listens on a second connection to the AT-SPI bus for the structural events
// of the application the last scan read, and reports each change once. The
// connection is its own because godbus hands every signal to every channel on
// a connection, so these events would also reach the window:activate listener.
//
// What counts as a change, from what the toolkits send:
//
//   - A child added or removed at an index (ChildrenChanged). Firefox reports
//     a text rewrite with index -1, so those are ignored. Chromium reports it
//     as a child removed and a child of role static added at the same index.
//     A text child added (static or label) is no change, and cancels a removal
//     at its index, in either order, within uiWatchBalance. A removed child
//     cannot be read, so a removal waits that long for its text add.
//   - An element shown or hidden (StateChanged showing), which is how GTK 3
//     popovers and Qt widgets appear.
//   - A window created, destroyed or activated, which covers menus and a
//     switch to another window of the same app. Deactivation is left out,
//     because Neru's own keyboard grab on X11 deactivates the watched window
//     as hints open.
//   - A document loaded or reloaded.
//
// Text, name, bounds and focus events are never subscribed to. GTK 3 sends
// bounds changes for every text rewrite.
const (
	// uiWatchBalance is how long a removal waits for the text add that would
	// make it a text rewrite. Chromium sends the two about 2 ms apart.
	uiWatchBalance = 50 * time.Millisecond

	// uiWatchQuiet is how long the watcher ignores events after a report. It
	// matches the debounce the scan waits for, which already covers them.
	uiWatchQuiet = 150 * time.Millisecond

	// uiWatchQueue bounds the signals waiting for the watcher goroutine. A full
	// queue counts as a change rather than blocking the connection.
	uiWatchQueue = 256

	// atspiRoleStatic and atspiRoleLabel are ATSPI_ROLE_STATIC, the role
	// Chromium gives a run of text, and ATSPI_ROLE_LABEL, GTK 4's. GTK 4 adds a
	// label as the X11 keyboard grab deactivates its window. The numeric role is
	// read because WebKit answers GetRoleName with an empty string.
	atspiRoleStatic = 116
	atspiRoleLabel  = 29

	// atspiEventAnyData is the index of an event's any_data variant, where
	// ChildrenChanged carries the child.
	atspiEventAnyData = 3

	atspiRegistryDeregisterEvent = "org.a11y.atspi.Registry.DeregisterEvent"
	atspiEventObjectIfc          = "org.a11y.atspi.Event.Object"
	atspiEventDocumentIfc        = "org.a11y.atspi.Event.Document"
	dbusIntrospect               = "org.freedesktop.DBus.Introspectable.Introspect"
	dbusGetNameOwner             = "org.freedesktop.DBus.GetNameOwner"
)

// uiWatchEvents are the event classes registered with the registry, so that
// toolkits gating emission on a listener (Qt, and window and document events
// in the ATK bridge) send them.
var uiWatchEvents = []string{
	"object:children-changed",
	"object:state-changed:showing",
	"window:create",
	"window:destroy",
	"window:activate",
	"document:load-complete",
	"document:reload",
}

var _ ports.UIChangeSource = (*Client)(nil)

// WatchUI starts or moves the watch to the application the last hints scan
// read, and sends each change it sees to onChange. It runs under the mode
// handler's lock, so it reads only what the scan recorded and hands the rest
// to the watcher goroutine. It refuses with CodeNotSupported when that scan
// could not reach the AT-SPI bus. With no application to watch, as when no
// window was focused, the current watch stays, as the port specifies.
func (c *Client) WatchUI(onChange func()) error {
	c.watchMu.Lock()
	reachable := c.watchBus
	senders := watchSenders(c.watchFrame, c.watchNodes)
	c.watchMu.Unlock()

	if !reachable {
		return derrors.New(derrors.CodeNotSupported,
			"the AT-SPI bus is not reachable, so no UI changes can be watched")
	}

	if len(senders) == 0 {
		c.logger.Debug("No AT-SPI application to watch for UI changes")

		return nil
	}

	c.uiWatch.post(uiWatchTarget{senders: senders, notify: onChange})

	return nil
}

// StopWatchingUI stops the watch. The watcher goroutine and its connection
// stay for the next one.
func (c *Client) StopWatchingUI() {
	c.uiWatch.post(uiWatchTarget{})
}

// noteWatchFrame records the frame a selection returned, and whether it
// reached the bus. A new frame forgets the bus names the last scan found.
func (c *Client) noteWatchFrame(reachable bool, frame accRef) {
	c.watchMu.Lock()
	defer c.watchMu.Unlock()

	c.watchBus = reachable

	if frame != c.watchFrame {
		c.watchFrame = frame
		c.watchNodes = nil
	}
}

// noteWatchNodes records the bus names a scan of frame found elements on
// besides the frame's own, as a browser page in a process of its own.
func (c *Client) noteWatchNodes(frame accRef, nodes []ax.Node) {
	var names []string

	for _, node := range nodes {
		n, ok := node.(*atspiNode)
		if ok && n.ref.Name != frame.Name && !slices.Contains(names, n.ref.Name) {
			names = append(names, n.ref.Name)
		}
	}

	c.watchMu.Lock()
	defer c.watchMu.Unlock()

	if frame == c.watchFrame {
		c.watchNodes = names
	}
}

// watchSenders is the frame's bus name and the others its scan found.
func watchSenders(frame accRef, nodes []string) []string {
	if frame.Name == "" {
		return nil
	}

	return append([]string{frame.Name}, nodes...)
}

// uiWatchTarget is what the watcher should listen to: the bus names of the
// watched application, and the callback a change goes to. No senders means
// stop listening.
type uiWatchTarget struct {
	senders []string
	notify  func()
}

// uiWatcher owns the goroutine and connection behind the watch. post runs
// under the mode handler's lock, so it only hands the target over. Its mutex
// is a leaf.
type uiWatcher struct {
	logger *zap.Logger
	dial   func(handler dbus.SignalHandler) (*dbus.Conn, error)

	mu      sync.Mutex
	running bool
	closed  bool
	targets chan uiWatchTarget
	stop    chan struct{}
	done    chan struct{}
}

func newUIWatcher(
	logger *zap.Logger,
	dial func(handler dbus.SignalHandler) (*dbus.Conn, error),
) *uiWatcher {
	return &uiWatcher{logger: logger, dial: dial}
}

// post hands the watcher a new target, replacing one it has not taken yet.
// The first target with senders starts the goroutine.
func (w *uiWatcher) post(target uiWatchTarget) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return
	}

	if !w.running {
		if len(target.senders) == 0 {
			return
		}

		w.targets = make(chan uiWatchTarget, 1)
		w.stop = make(chan struct{})
		w.done = make(chan struct{})
		w.running = true

		loop := &uiWatchLoop{logger: w.logger, dial: w.dial, watched: map[string]string{}}

		go loop.run(w.targets, w.stop, w.done)
	}

	select {
	case <-w.targets:
	default:
	}

	w.targets <- target
}

// close stops the goroutine and waits for it to disconnect. It runs at
// shutdown, outside the mode handler's lock.
func (w *uiWatcher) close() {
	w.mu.Lock()

	if w.closed {
		w.mu.Unlock()

		return
	}

	w.closed = true
	running := w.running
	done := w.done

	if running {
		close(w.stop)
	}

	w.mu.Unlock()

	if running {
		<-done
	}
}

// signalQueue is the connection's signal handler. godbus calls it on the
// connection's read loop, so it never blocks. A signal that does not fit sets
// overflow instead.
type signalQueue struct {
	signals  chan *dbus.Signal
	overflow atomic.Bool
}

func (q *signalQueue) DeliverSignal(_, _ string, signal *dbus.Signal) {
	select {
	case q.signals <- signal:
	default:
		q.overflow.Store(true)
	}
}

// uiWatchLoop is the state the watcher goroutine owns.
type uiWatchLoop struct {
	logger *zap.Logger
	dial   func(handler dbus.SignalHandler) (*dbus.Conn, error)

	conn   *dbus.Conn
	queue  *signalQueue
	scoped bool // the registry takes app-scoped registrations (at-spi2-core 2.46+)
	global bool // the events are registered for every application

	// watched maps each requested bus name to its unique name, which signals
	// carry as their sender.
	watched map[string]string
	notify  func()

	classifier uiChangeClassifier
	quietUntil time.Time
}

func (l *uiWatchLoop) run(targets <-chan uiWatchTarget, stop, done chan struct{}) {
	defer close(done)

	timer := time.NewTimer(time.Hour)
	timer.Stop()

	var timerC <-chan time.Time

	for {
		var signals <-chan *dbus.Signal
		if l.queue != nil {
			signals = l.queue.signals
		}

		select {
		case <-stop:
			// Closing is enough. The bus drops the connection's match rules and
			// the registry its registrations, so shutdown waits on no call.
			if l.conn != nil {
				_ = l.conn.Close()
			}

			return
		case target := <-targets:
			l.retarget(target)
		case signal := <-signals:
			l.handle(signal, time.Now())
		case now := <-timerC:
			timerC = nil

			if l.classifier.due(now) {
				l.logger.Debug("AT-SPI child removal changed the watched UI")
				l.report(now)
			}
		}

		// Wake for the next removal that may go unbalanced.
		if deadline, ok := l.classifier.next(); ok && timerC == nil {
			timer.Reset(time.Until(deadline))
			timerC = timer.C
		}
	}
}

// handle classifies one signal from a watched sender.
func (l *uiWatchLoop) handle(signal *dbus.Signal, now time.Time) {
	if l.notify == nil {
		return
	}

	if l.queue.overflow.Swap(false) {
		l.report(now)

		return
	}

	if !l.watches(signal.Sender) || now.Before(l.quietUntil) {
		return
	}

	if l.classifier.observe(classifySignal(signal, l.roleOf), now) {
		detail, _ := bodyAt[string](signal, 0)
		l.logger.Debug("AT-SPI event changed the watched UI",
			zap.String("event", signal.Name),
			zap.String("detail", detail))
		l.report(now)
	}
}

// report tells the mode handler the watched UI changed, then ignores events
// for uiWatchQuiet.
func (l *uiWatchLoop) report(now time.Time) {
	l.classifier.reset()
	l.quietUntil = now.Add(uiWatchQuiet)
	l.notify()
}

func (l *uiWatchLoop) watches(sender string) bool {
	for _, unique := range l.watched {
		if unique == sender {
			return true
		}
	}

	return false
}

// roleOf reads a child's numeric AT-SPI role.
func (l *uiWatchLoop) roleOf(ref accRef) (uint32, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), atspiCallTimeout)
	defer cancel()

	var role uint32

	err := l.conn.Object(ref.Name, ref.Path).
		CallWithContext(ctx, atspiAccessibleIfc+".GetRole", 0).Store(&role)

	return role, err == nil
}

// retarget moves the subscriptions to the target's senders, leaving those it
// already has. Every hints refresh retargets, so an unchanged set costs
// nothing and opens no gap in the events.
func (l *uiWatchLoop) retarget(target uiWatchTarget) {
	l.classifier.reset()

	if len(target.senders) == 0 {
		l.notify = nil
		l.unwatchAll()

		return
	}

	if l.conn != nil && !l.conn.Connected() {
		// The bus went away. Its subscriptions went with it.
		l.conn = nil
		l.queue = nil
		l.global = false
		l.watched = map[string]string{}
	}

	if l.conn == nil && !l.connect() {
		l.notify = nil

		return
	}

	l.notify = target.notify

	wanted := make(map[string]bool, len(target.senders))
	for _, name := range target.senders {
		wanted[name] = true
	}

	for name, unique := range l.watched {
		if !wanted[name] {
			l.unwatchSender(unique)
			delete(l.watched, name)
		}
	}

	for _, name := range target.senders {
		if _, ok := l.watched[name]; ok {
			continue
		}

		unique, ok := l.uniqueName(name)
		if !ok {
			continue
		}

		l.watchSender(unique)
		l.watched[name] = unique
	}

	if !l.scoped && len(l.watched) > 0 {
		l.setGlobalEvents(true)
	}
}

// connect opens the watcher's own connection and asks the registry whether it
// takes app-scoped registrations.
func (l *uiWatchLoop) connect() bool {
	queue := &signalQueue{signals: make(chan *dbus.Signal, uiWatchQueue)}

	conn, err := l.dial(queue)
	if err != nil {
		l.logger.Warn("Failed to connect to the AT-SPI bus to watch for UI changes",
			zap.Error(err))

		return false
	}

	l.conn = conn
	l.queue = queue
	l.scoped = l.registryScopesEvents()

	l.logger.Debug("Watching for UI changes on the AT-SPI bus",
		zap.Bool("app_scoped", l.scoped))

	return true
}

// registryScopesEvents reports whether RegisterEvent takes an application bus
// name, which at-spi2-core added in 2.46. An older registry refuses the
// three-argument call yet replies with success, so only its introspection
// tells them apart.
func (l *uiWatchLoop) registryScopesEvents() bool {
	ctx, cancel := context.WithTimeout(context.Background(), atspiCallTimeout)
	defer cancel()

	var xml string

	err := l.conn.Object(atspiRegistryDest, atspiRegistryObjPath).
		CallWithContext(ctx, dbusIntrospect, 0).Store(&xml)
	if err != nil {
		return false
	}

	return strings.Contains(xml, `name="app_bus_name"`)
}

// uniqueName resolves a bus name to the unique name its signals carry.
func (l *uiWatchLoop) uniqueName(name string) (string, bool) {
	if strings.HasPrefix(name, ":") {
		return name, true
	}

	ctx, cancel := context.WithTimeout(context.Background(), atspiCallTimeout)
	defer cancel()

	var unique string

	err := l.conn.BusObject().CallWithContext(ctx, dbusGetNameOwner, 0, name).Store(&unique)
	if err != nil {
		l.logger.Debug("AT-SPI application to watch has no owner", zap.Error(err))

		return "", false
	}

	return unique, true
}

// matchRules are the signals taken from one sender. ChildrenChanged details
// vary ("add" against "add/system"), so the handler reads them rather than
// the rule.
func matchRules(sender string) [][]dbus.MatchOption {
	from := dbus.WithMatchSender(sender)

	return [][]dbus.MatchOption{
		{
			from,
			dbus.WithMatchInterface(atspiEventObjectIfc),
			dbus.WithMatchMember("ChildrenChanged"),
		},
		{
			from,
			dbus.WithMatchInterface(atspiEventObjectIfc),
			dbus.WithMatchMember("StateChanged"),
			dbus.WithMatchArg(0, "showing"),
		},
		{from, dbus.WithMatchInterface(atspiEventWindowIfc)},
		{from, dbus.WithMatchInterface(atspiEventDocumentIfc)},
	}
}

func (l *uiWatchLoop) watchSender(unique string) {
	for _, rule := range matchRules(unique) {
		ctx, cancel := context.WithTimeout(context.Background(), atspiCallTimeout)
		err := l.conn.AddMatchSignalContext(ctx, rule...)

		cancel()

		if err != nil {
			l.logger.Debug("AT-SPI UI watch match failed", zap.Error(err))
		}
	}

	if l.scoped {
		for _, event := range uiWatchEvents {
			l.callRegistry(atspiRegistryRegisterEvent, event, []string{}, unique)
		}
	}
}

func (l *uiWatchLoop) unwatchSender(unique string) {
	for _, rule := range matchRules(unique) {
		ctx, cancel := context.WithTimeout(context.Background(), atspiCallTimeout)
		_ = l.conn.RemoveMatchSignalContext(ctx, rule...)

		cancel()
	}

	if l.scoped {
		for _, event := range uiWatchEvents {
			l.callRegistry(atspiRegistryDeregisterEvent, event, unique)
		}
	}
}

// unwatchAll drops every subscription. The connection stays open for the next
// watch.
func (l *uiWatchLoop) unwatchAll() {
	for name, unique := range l.watched {
		l.unwatchSender(unique)
		delete(l.watched, name)
	}

	l.setGlobalEvents(false)
}

// setGlobalEvents registers or deregisters the events for every application,
// which is all a registry older than 2.46 offers. The match rules still keep
// other applications' signals away from Neru.
func (l *uiWatchLoop) setGlobalEvents(register bool) {
	if l.global == register || l.conn == nil {
		return
	}

	l.global = register

	method := atspiRegistryDeregisterEvent
	if register {
		method = atspiRegistryRegisterEvent
	}

	for _, event := range uiWatchEvents {
		l.callRegistry(method, event)
	}
}

func (l *uiWatchLoop) callRegistry(method string, args ...any) {
	ctx, cancel := context.WithTimeout(context.Background(), atspiCallTimeout)
	defer cancel()

	call := l.conn.Object(atspiRegistryDest, atspiRegistryObjPath).
		CallWithContext(ctx, method, 0, args...)
	if call.Err != nil {
		l.logger.Debug("AT-SPI registry call failed",
			zap.String("method", method),
			zap.Error(call.Err))
	}
}

// uiEventKind is what one AT-SPI event means for the watch.
type uiEventKind int

const (
	uiEventIgnored uiEventKind = iota
	uiEventChanged             // the UI changed, report at once
	uiEventRemoved             // a child removed, a change unless a text add balances it
	uiEventText                // a static or label child added, which balances a removal
)

// childSlot is where a child was added or removed. A text rewrite removes and
// adds at the same slot.
type childSlot struct {
	sender string
	path   dbus.ObjectPath
	index  int32
}

type uiEvent struct {
	kind uiEventKind
	slot childSlot
}

// classifySignal reads one AT-SPI event. roleOf reads an added child's role.
// An added child whose role cannot be read counts as text, because it is gone
// by the time it is read, and so that a page rewriting text in an app whose
// reads fail does not rescan on every rewrite.
func classifySignal(signal *dbus.Signal, roleOf func(accRef) (uint32, bool)) uiEvent {
	dot := strings.LastIndexByte(signal.Name, '.')
	if dot < 0 {
		return uiEvent{}
	}

	iface, member := signal.Name[:dot], signal.Name[dot+1:]

	switch iface {
	case atspiEventObjectIfc:
		switch member {
		case "ChildrenChanged":
			return classifyChildrenChanged(signal, roleOf)
		case "StateChanged":
			if detail, _ := bodyAt[string](signal, 0); detail == "showing" {
				return uiEvent{kind: uiEventChanged}
			}
		}
	case atspiEventWindowIfc:
		switch strings.ToLower(member) {
		case "create", "destroy", "activate":
			return uiEvent{kind: uiEventChanged}
		}
	case atspiEventDocumentIfc:
		switch strings.ToLower(member) {
		case "loadcomplete", "reload":
			return uiEvent{kind: uiEventChanged}
		}
	}

	return uiEvent{}
}

func classifyChildrenChanged(signal *dbus.Signal, roleOf func(accRef) (uint32, bool)) uiEvent {
	detail, _ := bodyAt[string](signal, 0)
	index, _ := bodyAt[int32](signal, 1)

	if index < 0 {
		return uiEvent{}
	}

	slot := childSlot{sender: signal.Sender, path: signal.Path, index: index}

	switch {
	case strings.HasPrefix(detail, "remove"):
		return uiEvent{kind: uiEventRemoved, slot: slot}
	case strings.HasPrefix(detail, "add"):
		child, found := childOf(signal)
		if !found {
			return uiEvent{kind: uiEventText, slot: slot}
		}

		role, readable := roleOf(child)
		if !readable || role == atspiRoleStatic || role == atspiRoleLabel {
			return uiEvent{kind: uiEventText, slot: slot}
		}

		return uiEvent{kind: uiEventChanged}
	}

	return uiEvent{}
}

func bodyAt[T any](signal *dbus.Signal, index int) (T, bool) {
	var zero T
	if index >= len(signal.Body) {
		return zero, false
	}

	value, ok := signal.Body[index].(T)

	return value, ok
}

// childOf reads the (so) reference a ChildrenChanged event carries in its
// variant.
func childOf(signal *dbus.Signal) (accRef, bool) {
	variant, hasData := bodyAt[dbus.Variant](signal, atspiEventAnyData)
	if !hasData {
		return accRef{}, false
	}

	fields, isRef := variant.Value().([]any)
	if !isRef || len(fields) != 2 {
		return accRef{}, false
	}

	name, nameOK := fields[0].(string)
	path, pathOK := fields[1].(dbus.ObjectPath)

	if !nameOK || !pathOK || name == "" {
		return accRef{}, false
	}

	return accRef{Name: name, Path: path}, true
}

// uiChangeClassifier pairs removals with the text adds that make them a text
// rewrite. It is owned by the watcher goroutine.
type uiChangeClassifier struct {
	removes map[childSlot][]time.Time // removals waiting for a text add
	texts   map[childSlot][]time.Time // text adds that came before their removal
}

// observe records one event and reports whether the UI changed now.
func (c *uiChangeClassifier) observe(event uiEvent, now time.Time) bool {
	c.expireTexts(now)

	switch event.kind {
	case uiEventChanged:
		return true
	case uiEventRemoved:
		if !c.take(c.texts, event.slot, now) {
			c.removes = appendAt(c.removes, event.slot, now)
		}
	case uiEventText:
		if !c.take(c.removes, event.slot, now) {
			c.texts = appendAt(c.texts, event.slot, now)
		}
	case uiEventIgnored:
	}

	return false
}

// expireTexts drops text adds too old to balance a removal, so a page that
// keeps adding text in new places does not grow the map.
func (c *uiChangeClassifier) expireTexts(now time.Time) {
	for slot, times := range c.texts {
		if now.Sub(times[len(times)-1]) > uiWatchBalance {
			delete(c.texts, slot)
		}
	}
}

// take spends the oldest entry at slot still within uiWatchBalance of now,
// dropping older ones.
func (c *uiChangeClassifier) take(
	entries map[childSlot][]time.Time,
	slot childSlot,
	now time.Time,
) bool {
	times := entries[slot]
	for len(times) > 0 && now.Sub(times[0]) > uiWatchBalance {
		times = times[1:]
	}

	if len(times) == 0 {
		delete(entries, slot)

		return false
	}

	if len(times) == 1 {
		delete(entries, slot)
	} else {
		entries[slot] = times[1:]
	}

	return true
}

func appendAt(
	entries map[childSlot][]time.Time,
	slot childSlot,
	now time.Time,
) map[childSlot][]time.Time {
	if entries == nil {
		entries = map[childSlot][]time.Time{}
	}

	entries[slot] = append(entries[slot], now)

	return entries
}

// due reports whether a removal went unbalanced for uiWatchBalance.
func (c *uiChangeClassifier) due(now time.Time) bool {
	for _, times := range c.removes {
		if len(times) > 0 && now.Sub(times[0]) >= uiWatchBalance {
			return true
		}
	}

	return false
}

// next returns when the oldest waiting removal falls due.
func (c *uiChangeClassifier) next() (time.Time, bool) {
	var (
		earliest time.Time
		found    bool
	)

	for _, times := range c.removes {
		if len(times) > 0 && (!found || times[0].Before(earliest)) {
			earliest, found = times[0], true
		}
	}

	return earliest.Add(uiWatchBalance), found
}

func (c *uiChangeClassifier) reset() {
	c.removes = nil
	c.texts = nil
}
