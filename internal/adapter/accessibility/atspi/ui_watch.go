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

// Hints auto-refresh on Linux. While hints are open, a goroutine watches the
// last scanned app on a separate AT-SPI connection (godbus sends every signal
// to every channel) and reports changes: children added or removed (index -1
// ignored for Firefox), shown or hidden, window create, destroy or activate,
// and document load. A text child added at a removal's index within
// uiWatchBalance cancels it (Chromium text rewrites). Deactivation is skipped
// since our X11 grab causes it. Bounds are skipped since GTK 3 sends them on
// every text rewrite.
const (
	// uiWatchBalance is how long a removal waits for a matching text add.
	// Chromium sends them about 2 ms apart.
	uiWatchBalance = 50 * time.Millisecond

	// uiWatchQuiet is how long events are ignored after a report. It matches
	// the scan's debounce.
	uiWatchQuiet = 150 * time.Millisecond

	// uiWatchQueue bounds queued signals. A full queue counts as a change, so
	// the connection never blocks.
	uiWatchQueue = 256

	// atspiRoleStatic (Chromium text) and atspiRoleLabel (GTK 4 text). GTK 4
	// adds a label when the X11 grab deactivates its window. Numeric roles
	// because WebKit returns an empty GetRoleName.
	atspiRoleStatic = 116
	atspiRoleLabel  = 29

	// atspiEventAnyData is the index of any_data, which holds the
	// ChildrenChanged child.
	atspiEventAnyData = 3

	atspiRegistryDeregisterEvent = "org.a11y.atspi.Registry.DeregisterEvent"
	atspiEventObjectIfc          = "org.a11y.atspi.Event.Object"
	atspiEventDocumentIfc        = "org.a11y.atspi.Event.Document"
	dbusIntrospect               = "org.freedesktop.DBus.Introspectable.Introspect"
	dbusGetNameOwner             = "org.freedesktop.DBus.GetNameOwner"
)

// uiWatchEvents are registered with the registry, since Qt and the ATK bridge
// emit some events only to registered listeners.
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

// WatchUI points the watch at the last scanned app and sends changes to
// onChange. It runs under the mode handler's lock, so it only reads what the
// scan recorded. Returns CodeNotSupported if the scan couldn't reach the bus.
// With no app to watch the current watch stays, per the port.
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

// StopWatchingUI stops the watch. The goroutine and connection stay for the
// next one.
func (c *Client) StopWatchingUI() {
	c.uiWatch.post(uiWatchTarget{})
}

// noteWatchFrame records the selected frame and whether the bus replied. A
// new frame clears the last scan's bus names.
func (c *Client) noteWatchFrame(reachable bool, frame accRef) {
	c.watchMu.Lock()
	defer c.watchMu.Unlock()

	c.watchBus = reachable

	if frame != c.watchFrame {
		c.watchFrame = frame
		c.watchNodes = nil
	}
}

// noteWatchNodes records other bus names a scan of frame found elements on,
// such as a browser page in a separate process.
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

// watchSenders returns the frame's bus name and the others its scan found.
func watchSenders(frame accRef, nodes []string) []string {
	if frame.Name == "" {
		return nil
	}

	return append([]string{frame.Name}, nodes...)
}

// uiWatchTarget is the bus names to watch and the change callback. No senders
// means stop.
type uiWatchTarget struct {
	senders []string
	notify  func()
}

// uiWatcher runs the watch goroutine and connection. post runs under the mode
// handler's lock, so it only hands over the target. Its mutex is a leaf.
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

// post hands over a new target, replacing one not yet taken. The first target
// with senders starts the goroutine.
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

// close stops the goroutine and waits for it to disconnect. Runs at shutdown,
// outside the mode handler's lock.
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

// signalQueue is the connection's signal handler. It runs on godbus's read
// loop, so it never blocks. A signal that doesn't fit sets overflow.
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

// uiWatchLoop is the watcher goroutine's state. Only that goroutine uses it.
type uiWatchLoop struct {
	logger *zap.Logger
	dial   func(handler dbus.SignalHandler) (*dbus.Conn, error)

	conn   *dbus.Conn
	queue  *signalQueue
	scoped bool // registry takes per-app registrations (at-spi2-core 2.46+)
	global bool // events are registered for every app

	// watched maps each bus name to its unique name, the signal sender.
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
			// Closing drops the match rules and registrations, so no call is
			// needed.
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

		// Wake when the next removal falls due.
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

// report calls the change callback, then ignores events for uiWatchQuiet.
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

// retarget moves subscriptions to the target's senders and keeps existing
// ones. Every refresh retargets, so an unchanged set costs nothing.
func (l *uiWatchLoop) retarget(target uiWatchTarget) {
	l.classifier.reset()

	if len(target.senders) == 0 {
		l.notify = nil
		l.unwatchAll()

		return
	}

	if l.conn != nil && !l.conn.Connected() {
		// The bus is gone, and its subscriptions with it.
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

// connect opens the watcher's connection and asks whether the registry takes
// per-app registrations.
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

// registryScopesEvents reports whether RegisterEvent takes an app bus name
// (at-spi2-core 2.46). Older registries ignore the extra argument but reply
// success, so check introspection.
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
// vary ("add" or "add/system"), so the handler checks them.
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

// unwatchAll drops every subscription. The connection stays open.
func (l *uiWatchLoop) unwatchAll() {
	for name, unique := range l.watched {
		l.unwatchSender(unique)
		delete(l.watched, name)
	}

	l.setGlobalEvents(false)
}

// setGlobalEvents registers or deregisters events for every app, the only
// option before 2.46. Match rules still filter other apps' signals.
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
	uiEventChanged             // UI changed, report now
	uiEventRemoved             // child removed, a change unless a text add balances it
	uiEventText                // static or label child added, balances a removal
)

// childSlot is where a child was added or removed. A text rewrite uses the
// same slot for both.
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
// An unreadable child counts as text, so apps with failing reads don't rescan
// on every text rewrite.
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

// childOf reads the (so) reference in a ChildrenChanged variant.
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

// uiChangeClassifier pairs removals with text adds. Only the watcher goroutine
// uses it.
type uiChangeClassifier struct {
	removes map[childSlot][]time.Time // removals waiting for a text add
	texts   map[childSlot][]time.Time // text adds seen before their removal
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

// expireTexts drops text adds too old to balance a removal, so the map stays
// small.
func (c *uiChangeClassifier) expireTexts(now time.Time) {
	for slot, times := range c.texts {
		if now.Sub(times[len(times)-1]) > uiWatchBalance {
			delete(c.texts, slot)
		}
	}
}

// take uses the oldest entry at slot within uiWatchBalance of now and drops
// older ones.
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
