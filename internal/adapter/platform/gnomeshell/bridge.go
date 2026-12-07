//go:build linux

package gnomeshell

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"go.uber.org/zap"
	"golang.org/x/sys/unix"
)

const (
	busName       = "org.neru.Shell"
	objectPath    = "/org/neru/Shell"
	iface         = "org.neru.Shell"
	focusedMethod = iface + ".FocusedWindow"
	changedMember = "FocusedWindowChanged"
	changedSignal = iface + "." + changedMember

	shellName = "org.gnome.Shell"

	dbusIface           = "org.freedesktop.DBus"
	dbusNameHasOwner    = dbusIface + ".NameHasOwner"
	dbusNameOwnerMember = "NameOwnerChanged"
	dbusNameOwnerSignal = dbusIface + "." + dbusNameOwnerMember
	nameOwnerArgs       = 3
	nameOwnerNewIndex   = 2

	// stateArgs is the arity of FocusedWindow's reply and the
	// FocusedWindowChanged signal: found, app id, title, x, y, width, height.
	stateArgs    = 7
	signalBuffer = 32
	// queryTimeout bounds the one synchronous FocusedWindow call.
	queryTimeout = 2 * time.Second
)

// errExtensionAbsent means the extension isn't installed, isn't enabled, or
// hasn't loaded since install. Callers must tell it apart from "no window is
// focused", which is the only case that should fall back to the active screen.
var errExtensionAbsent = errors.New(
	"the Neru GNOME Shell extension is not running (org.neru.Shell is not on the session bus)",
)

// errNotConnected is what Focused reports until the first connection attempt
// finishes.
var errNotConnected = errors.New("the Neru GNOME Shell extension has not answered yet")

// Window is the focused window as the extension last reported it.
//
// AppID is Mutter's WM_CLASS, the app_id for native Wayland clients and the X
// class for Xwayland, same as foreign-toplevel. AppID and Title may be empty.
type Window struct {
	Rect  image.Rectangle
	AppID string
	Title string
}

// Bridge caches the focused window as the extension reports it.
type Bridge struct {
	logger atomic.Pointer[zap.Logger]

	startMu   sync.Mutex
	starting  bool
	connected bool
	warned    bool
	// watched is the connection a serve loop is armed on, so a new connection
	// gets its own loop while the old one winds down.
	watched   *dbus.Conn
	installed bool
	// installHint is the install attempt's next step, attached to every later
	// "absent" error.
	installHint string
	// dataDir is the extension directory, read on the caller's goroutine so it
	// uses the caller's environment.
	dataDir string

	// conn is a private session bus connection. Never dbus.SessionBus(), which
	// the tray closes when its loop ends.
	conn *dbus.Conn

	mu       sync.RWMutex
	window   Window
	valid    bool
	startErr error

	fdOnce sync.Once
	events *os.File
	notify *os.File
}

var (
	sharedBridge *Bridge
	sharedOnce   sync.Once
	nopLogger    = zap.NewNop()
)

// Shared returns the process-wide bridge, so the app watcher polls the same
// pipe the signal handler writes. The first non-nil logger is adopted.
func Shared(logger *zap.Logger) *Bridge {
	sharedOnce.Do(func() { sharedBridge = newBridge(nil) })

	sharedBridge.adoptLogger(logger)

	return sharedBridge
}

func newBridge(logger *zap.Logger) *Bridge {
	bridge := &Bridge{startErr: errNotConnected}
	bridge.adoptLogger(logger)

	return bridge
}

// EnsureStarted connects in the background and never blocks, since the mode
// handler calls it while holding the keyboard grab. Until connected, Focused
// reports errNotConnected.
func (b *Bridge) EnsureStarted() {
	if !b.beginStart() {
		return
	}

	go b.start()
}

// Focused returns the focused window as the extension last reported it.
// ok=false with a nil error means connected with nothing focused. A non-nil
// error means the extension is unreachable, which callers must not treat as
// "no focused window".
func (b *Bridge) Focused() (Window, bool, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if b.valid {
		return b.window, true, nil
	}

	return Window{}, false, b.startErr
}

// Bounds is Focused, returning just the rectangle.
func (b *Bridge) Bounds() (image.Rectangle, bool, error) {
	window, ok, err := b.Focused()

	return window.Rect, ok, err
}

// FocusEventFD returns a descriptor that becomes readable when the cache
// changes, for the app watcher to poll. The bridge owns it for the process
// lifetime. Callers dup it and drain it. It exists before the first answer, so
// early subscribers wake on that too.
func (b *Bridge) FocusEventFD() (int, bool) {
	b.fdOnce.Do(func() {
		reader, writer, err := os.Pipe()
		if err != nil {
			b.log().Debug("GNOME Shell focus pipe unavailable", zap.Error(err))

			return
		}

		for _, file := range []*os.File{reader, writer} {
			err := unix.SetNonblock(int(file.Fd()), true)
			if err != nil {
				b.log().
					Debug("GNOME Shell focus pipe could not be made non-blocking", zap.Error(err))
			}
		}

		b.events, b.notify = reader, writer
	})

	if b.events == nil {
		return -1, false
	}

	return int(b.events.Fd()), true
}

func (b *Bridge) beginStart() bool {
	b.startMu.Lock()
	defer b.startMu.Unlock()

	if b.starting || b.connected {
		return false
	}

	b.starting = true
	b.dataDir = extensionDir()

	return true
}

func (b *Bridge) start() {
	err := b.connect()

	b.startMu.Lock()
	b.starting = false
	b.connected = err == nil
	b.startMu.Unlock()

	b.record(err)
}

// record stores a connection attempt's error for Focused and warns once per
// process. nil clears it. With no logger yet (the system adapter's warm-up),
// adoptLogger replays the warning later.
func (b *Bridge) record(err error) {
	b.mu.Lock()
	b.startErr = err
	b.mu.Unlock()

	if err == nil {
		b.log().Debug("GNOME Shell extension connected")

		return
	}

	b.warnOnce(err)
}

func (b *Bridge) warnOnce(err error) {
	logger := b.logger.Load()
	if logger == nil {
		return
	}

	b.startMu.Lock()
	first := !b.warned
	b.warned = true
	b.startMu.Unlock()

	if first {
		logger.Warn("GNOME Shell extension unavailable", zap.Error(err))

		return
	}

	logger.Debug("GNOME Shell extension still unavailable", zap.Error(err))
}

// connect arms the bus watch, checks the extension is on the bus, and reads
// the state once. Later updates arrive as signals.
func (b *Bridge) connect() error {
	conn, err := b.connection()
	if err != nil {
		return fmt.Errorf("the Neru GNOME Shell extension needs a session bus: %w", err)
	}

	b.watch(conn)

	present, err := nameHasOwner(conn, busName)
	if err != nil {
		return fmt.Errorf("looking for the Neru GNOME Shell extension: %w", err)
	}

	if !present {
		return b.absent(b.installIfShellIsUp(conn))
	}

	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()

	var (
		found                  bool
		appID, title           string
		posX, posY, width, hgt int32
	)

	err = conn.Object(busName, objectPath).CallWithContext(ctx, focusedMethod, 0).
		Store(&found, &appID, &title, &posX, &posY, &width, &hgt)
	if err != nil {
		return fmt.Errorf("asking the Neru GNOME Shell extension (%s): %w", focusedMethod, err)
	}

	b.update(windowFrom(appID, title, posX, posY, width, hgt), found)

	return nil
}

// absent returns errExtensionAbsent with the install hint attached, if any.
func (b *Bridge) absent(hint string) error {
	b.startMu.Lock()
	if hint != "" {
		b.installHint = hint
	}

	hint = b.installHint
	b.startMu.Unlock()

	if hint == "" {
		return errExtensionAbsent
	}

	return fmt.Errorf("%w; %s", errExtensionAbsent, hint)
}

// connection returns the bridge's bus connection, dialing a new one if it's
// missing or closed.
func (b *Bridge) connection() (*dbus.Conn, error) {
	b.startMu.Lock()
	defer b.startMu.Unlock()

	if b.conn != nil && b.conn.Connected() {
		return b.conn, nil
	}

	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}

	b.conn = conn

	return conn, nil
}

// connectionClosed is called by a serve loop when its channel closes. It
// returns true only if conn is still current, so a stale loop can't reset its
// successor's state.
func (b *Bridge) connectionClosed(conn *dbus.Conn) bool {
	b.startMu.Lock()
	defer b.startMu.Unlock()

	if b.conn != conn {
		return false
	}

	b.conn = nil
	b.connected = false

	return true
}

func nameHasOwner(conn *dbus.Conn, name string) (bool, error) {
	var hasOwner bool

	err := conn.BusObject().Call(dbusNameHasOwner, 0, name).Store(&hasOwner)
	if err != nil {
		return false, fmt.Errorf("NameHasOwner(%s): %w", name, err)
	}

	return hasOwner, nil
}

// watch subscribes once per connection to the extension's state signal and
// its name owner changes, so an extension reload is picked up. Match rules
// only subscribe and export nothing.
func (b *Bridge) watch(conn *dbus.Conn) {
	b.startMu.Lock()
	already := b.watched == conn
	b.watched = conn
	b.startMu.Unlock()

	if already {
		return
	}

	for _, options := range [][]dbus.MatchOption{
		{
			dbus.WithMatchInterface(dbusIface),
			dbus.WithMatchMember(dbusNameOwnerMember),
			dbus.WithMatchArg(0, busName),
		},
		{
			dbus.WithMatchInterface(iface),
			dbus.WithMatchMember(changedMember),
		},
	} {
		err := conn.AddMatchSignal(options...)
		if err != nil {
			b.log().Debug("GNOME Shell signal watch unavailable", zap.Error(err))
		}
	}

	signals := make(chan *dbus.Signal, signalBuffer)
	conn.Signal(signals)

	go b.serve(conn, signals)
}

// serve handles signals for the life of the connection, checking each one's
// shape. When the channel closes it clears the cache and reconnects.
func (b *Bridge) serve(conn *dbus.Conn, signals <-chan *dbus.Signal) {
	for signal := range signals {
		switch signal.Name {
		case changedSignal:
			if window, found, ok := windowFromBody(signal.Body); ok {
				b.update(window, found)
			}
		case dbusNameOwnerSignal:
			if owner, ok := ownerFrom(signal); ok {
				b.ownerChanged(owner)
			}
		}
	}

	b.startMu.Lock()
	if b.watched == conn {
		b.watched = nil
	}
	b.startMu.Unlock()

	if !b.connectionClosed(conn) {
		return
	}

	b.log().Debug("GNOME Shell bridge connection closed; reconnecting")

	b.mu.Lock()
	b.window, b.valid = Window{}, false
	b.startErr = errNotConnected
	b.mu.Unlock()

	b.EnsureStarted()
}

func (b *Bridge) ownerChanged(owner string) {
	b.mu.Lock()
	b.window, b.valid = Window{}, false
	b.mu.Unlock()

	b.startMu.Lock()
	b.connected = false
	b.startMu.Unlock()

	if owner == "" {
		b.record(b.absent(""))
		b.wake()

		return
	}

	b.log().Debug("GNOME Shell extension is on the session bus")
	b.EnsureStarted()
}

func (b *Bridge) update(window Window, found bool) {
	b.mu.Lock()
	b.window, b.valid = window, found
	b.startErr = nil
	b.mu.Unlock()

	// Never log the title. The app id is fine, the app watcher logs it too.
	b.log().Debug("GNOME Shell focused window",
		zap.Bool("found", found),
		zap.Int("x", window.Rect.Min.X), zap.Int("y", window.Rect.Min.Y),
		zap.Int("w", window.Rect.Dx()), zap.Int("h", window.Rect.Dy()),
		zap.String("app_id", window.AppID))

	b.wake()
}

// wake makes the focus pipe readable. A full pipe already wakes the reader,
// so a failed write is fine.
func (b *Bridge) wake() {
	if b.notify == nil {
		return
	}

	_, _ = b.notify.Write([]byte{1})
}

// windowFromBody parses a FocusedWindowChanged body, the same tuple
// FocusedWindow returns.
func windowFromBody(body []any) (Window, bool, bool) {
	if len(body) != stateArgs {
		return Window{}, false, false
	}

	found, okFound := body[0].(bool)
	appID, okApp := body[1].(string)
	title, okTitle := body[2].(string)
	posX, okX := body[3].(int32)
	posY, okY := body[4].(int32)
	width, okW := body[5].(int32)
	height, okH := body[6].(int32)

	if !okFound || !okApp || !okTitle || !okX || !okY || !okW || !okH {
		return Window{}, false, false
	}

	return windowFrom(appID, title, posX, posY, width, height), found, true
}

func windowFrom(appID, title string, posX, posY, width, height int32) Window {
	return Window{
		Rect:  image.Rect(int(posX), int(posY), int(posX)+int(width), int(posY)+int(height)),
		AppID: appID,
		Title: title,
	}
}

// ownerFrom returns the new owner from a NameOwnerChanged for org.neru.Shell,
// empty when the name was released.
func ownerFrom(signal *dbus.Signal) (string, bool) {
	if signal == nil || len(signal.Body) < nameOwnerArgs {
		return "", false
	}

	name, nameOK := signal.Body[0].(string)
	if !nameOK || name != busName {
		return "", false
	}

	owner, ownerOK := signal.Body[nameOwnerNewIndex].(string)
	if !ownerOK {
		return "", false
	}

	return owner, true
}

func (b *Bridge) adoptLogger(logger *zap.Logger) {
	if logger == nil || !b.logger.CompareAndSwap(nil, logger.Named("gnomeshell")) {
		return
	}

	b.mu.RLock()
	pending := b.startErr
	b.mu.RUnlock()

	if pending != nil && !errors.Is(pending, errNotConnected) {
		b.warnOnce(pending)
	}
}

func (b *Bridge) log() *zap.Logger {
	if adopted := b.logger.Load(); adopted != nil {
		return adopted
	}

	return nopLogger
}
