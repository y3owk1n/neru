//go:build linux

package kwin

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"go.uber.org/zap"
)

const (
	bridgeName  = "org.neru.KWinBridge"
	bridgePath  = "/org/neru/KWinBridge"
	bridgeIface = "org.neru.KWinBridge"

	scriptingDest  = "org.kde.KWin"
	scriptingPath  = "/Scripting"
	scriptingIface = "org.kde.kwin.Scripting"

	dbusIface        = "org.freedesktop.DBus"
	dbusNameHasOwner = dbusIface + ".NameHasOwner"

	scriptFileMode = 0o600

	// scriptDirShared are the group and other bits. KWin executes the script,
	// so its directory must be private.
	scriptDirShared = 0o077

	// installRetries is how many retries follow a failed install, doubling
	// from installRetryBackoff (1s, 2s, 4s). Covers a daemon that started
	// before the session bus or KWin.
	installRetries      = 3
	installRetryBackoff = time.Second
)

// scriptFileName is the KWin script's name under $XDG_RUNTIME_DIR. Fixed, so a
// restarted daemon unloads the previous copy.
const scriptFileName = "neru-kwin-geometry.js"

// errKWinAbsent is returned to callers so they can tell it apart from "no
// window is focused", the only case that should fall back to the active screen.
var errKWinAbsent = errors.New("org.kde.KWin is not on the session bus")

// errBusClosed is recorded when the bridge's connection closes, until the
// reinstall finishes.
var errBusClosed = errors.New("the session bus connection carrying the KWin bridge was closed")

// errNoRuntimeDir and errRuntimeDirNotPrivate need different fixes. The first
// means a session outside logind, the second a shared runtime directory.
var (
	errNoRuntimeDir = errors.New(
		"XDG_RUNTIME_DIR is not set, so there is no private directory to load " +
			"the KWin geometry script from",
	)
	errRuntimeDirNotPrivate = errors.New(
		"XDG_RUNTIME_DIR is not a directory private to this user, so it is not " +
			"somewhere the KWin geometry script may be loaded from",
	)
)

// Window is the focused window as KWin last reported it. Callers use the
// identity to match the rect against their own data, such as an AT-SPI frame.
//
// Class, Name and Title are KWin's resourceClass, resourceName and caption,
// any of which may be empty. Class and Name can differ (XWayland Firefox is
// class "firefox", name "navigator").
type Window struct {
	Rect  image.Rectangle
	Class string
	Name  string
	Title string
}

// Geometry caches the focused window, fed by the KWin script over D-Bus. It
// gives the window origin for AT-SPI (element coordinates are window relative
// on Wayland) and the rect for SystemPort.FocusedWindowBounds.
type Geometry struct {
	// logger is set once by the first caller that has one.
	logger atomic.Pointer[zap.Logger]

	// watching is the restart watch's per-connection claim (restart_watch.go).
	watching claim

	// conn is a private session bus connection. Never dbus.SessionBus(), which
	// the tray closes when its loop ends. Guarded by startMu.
	conn *dbus.Conn

	startMu   sync.Mutex
	starting  bool
	installed bool
	warned    bool

	// installer runs one attempt. A field so tests can skip the session bus.
	installer func() error

	// generation bumps when KWin changes owner. An attempt publishes only if
	// its generation is still current. Guarded by startMu.
	generation uint64

	mu       sync.RWMutex
	window   Window
	valid    bool
	startErr error
}

var (
	sharedOnce     sync.Once
	sharedGeometry *Geometry

	// nopLogger is used until a logger is adopted.
	nopLogger = zap.NewNop()
)

// Shared returns the process-wide KWin geometry cache, so there's one bus name
// owner and one script. The first non-nil logger is adopted.
func Shared(logger *zap.Logger) *Geometry {
	sharedOnce.Do(func() { sharedGeometry = newGeometry(nil) })

	sharedGeometry.adoptLogger(logger)

	return sharedGeometry
}

func newGeometry(logger *zap.Logger) *Geometry {
	geometry := &Geometry{}
	geometry.installer = geometry.install
	geometry.adoptLogger(logger)

	return geometry
}

// EnsureStarted installs the script in the background and never blocks, since
// the mode handler calls it while holding the keyboard grab. During an
// in-flight attempt, callers see the last completed result.
func (g *Geometry) EnsureStarted() {
	if generation, ok := g.beginStart(); ok {
		go g.start(generation)
	}
}

// UpdateActiveWindow is the D-Bus method the script calls with the focused
// window. See payload.go for the format. Malformed pushes are dropped and the
// previous geometry kept.
func (g *Geometry) UpdateActiveWindow(payload string) *dbus.Error {
	window, ok := parseWindowPayload(payload)
	if !ok {
		return nil
	}

	g.mu.Lock()
	g.window, g.valid = window, true
	g.mu.Unlock()

	// Never log the title. The class is fine, the app watcher logs it too.
	g.log().Debug("KWin active window geometry",
		zap.Int("x", window.Rect.Min.X), zap.Int("y", window.Rect.Min.Y),
		zap.Int("w", window.Rect.Dx()), zap.Int("h", window.Rect.Dy()),
		zap.String("class", window.Class))

	return nil
}

// ClearActiveWindow is the D-Bus method the script calls when no reportable
// window is focused (desktop focused, window minimized or closed). It empties
// the cache with no error, so callers fall back to the active screen.
//
// reason is a fixed word from the script. It's there because a no-argument
// callDBus is untested.
func (g *Geometry) ClearActiveWindow(reason string) *dbus.Error {
	g.invalidate()

	g.log().Debug("KWin reports no focused window", zap.String("reason", reason))

	return nil
}

// Focused returns the focused window as KWin last reported it. ok=false with
// a nil error means installed (or first install running) with nothing
// focused. A non-nil error means install failed, which callers must not treat
// as "no focused window". The error stays during retries and clears once an
// attempt succeeds.
func (g *Geometry) Focused() (Window, bool, error) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	if g.valid {
		return g.window, true, nil
	}

	return Window{}, false, g.startErr
}

// Bounds is Focused, returning just the rect, for
// SystemPort.FocusedWindowBounds.
func (g *Geometry) Bounds() (image.Rectangle, bool, error) {
	window, ok, err := g.Focused()

	return window.Rect, ok, err
}

// invalidate empties the cache.
func (g *Geometry) invalidate() {
	g.mu.Lock()
	g.window, g.valid = Window{}, false
	g.mu.Unlock()
}

// adoptLogger keeps the first non-nil logger offered.
func (g *Geometry) adoptLogger(logger *zap.Logger) {
	if logger == nil {
		return
	}

	g.logger.CompareAndSwap(nil, logger.Named("kwin"))
}

func (g *Geometry) log() *zap.Logger {
	if adopted := g.logger.Load(); adopted != nil {
		return adopted
	}

	return nopLogger
}

// start runs an install and its retries while holding the claim, so no second
// installer runs. Each failure is published as it happens.
func (g *Geometry) start(generation uint64) {
	g.runInstall(generation, g.installer, installRetryBackoff)
}

// runInstall is start's loop with dependencies injected for tests.
func (g *Geometry) runInstall(
	generation uint64,
	install func() error,
	backoff time.Duration,
) {
	for attempt := range installRetries + 1 {
		err := install()
		if err == nil || attempt == installRetries {
			g.endStart(generation, err)

			return
		}

		g.recordAttempt(generation, err)
		time.Sleep(backoff << attempt)
	}
}

// beginStart claims the install and returns its generation. It returns false
// if an attempt is running or the script is installed.
func (g *Geometry) beginStart() (uint64, bool) {
	g.startMu.Lock()
	defer g.startMu.Unlock()

	if g.starting || g.installed {
		return 0, false
	}

	g.starting = true

	return g.generation, true
}

// endStart records the final attempt and releases the claim.
//
// A stale generation publishes nothing, since a stale success would look like
// an unfocused desktop. It schedules a new attempt, since a KWin that arrived
// meanwhile couldn't start one.
func (g *Geometry) endStart(generation uint64, err error) {
	g.startMu.Lock()
	g.starting = false
	current := generation == g.generation

	if current {
		g.installed = err == nil
	}

	g.startMu.Unlock()

	if !current {
		g.log().Debug("KWin geometry install finished for a compositor that has since gone")
		g.EnsureStarted()

		return
	}

	g.recordAttempt(generation, err)
}

// forgetInstall marks the bridge uninstalled, retires in-flight attempts and
// returns the new generation.
func (g *Geometry) forgetInstall() uint64 {
	g.startMu.Lock()
	defer g.startMu.Unlock()

	g.installed = false
	g.generation++

	return g.generation
}

// recordAttempt stores an attempt's error for Focused without releasing the
// claim, and warns once per process. nil clears it. Stale generations are
// ignored, see endStart.
func (g *Geometry) recordAttempt(generation uint64, err error) {
	g.startMu.Lock()

	if generation != g.generation {
		g.startMu.Unlock()

		return
	}

	firstFailure := err != nil && !g.warned
	g.warned = g.warned || err != nil
	g.startMu.Unlock()

	g.mu.Lock()
	g.startErr = err
	g.mu.Unlock()

	switch {
	case err == nil:
		g.log().Debug("KWin geometry script installed")
	case firstFailure:
		g.log().Warn("KWin geometry script unavailable", zap.Error(err))
	default:
		g.log().Debug("KWin geometry script still unavailable", zap.Error(err))
	}
}

// install arms the restart watch, checks KWin is on the bus, then exports the
// receiver and loads the script. Nothing is exported without KWin (#1430).
// The watch goes first on purpose, see watchKWin.
func (g *Geometry) install() error {
	conn, err := g.connection()
	if err != nil {
		return fmt.Errorf("session bus: %w", err)
	}

	g.watchKWin(conn)

	var hasOwner bool

	ownerErr := conn.BusObject().Call(dbusNameHasOwner, 0, scriptingDest).Store(&hasOwner)
	if ownerErr != nil {
		return fmt.Errorf("NameHasOwner(%s): %w", scriptingDest, ownerErr)
	}

	if !hasOwner {
		return errKWinAbsent
	}

	exportErr := conn.Export(g, dbus.ObjectPath(bridgePath), bridgeIface)
	if exportErr != nil {
		return fmt.Errorf("export %s: %w", bridgePath, exportErr)
	}

	reply, nameErr := conn.RequestName(bridgeName, dbus.NameFlagReplaceExisting)
	if nameErr != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		g.log().Warn("KWin bridge could not own its bus name",
			zap.Error(nameErr), zap.Int("reply", int(reply)))
		// Continue. The export still gets calls if the name frees up.
	}

	return g.installScript(conn)
}

// connection returns the bridge's bus connection, dialing a new one if it's
// missing or closed. install re-arms everything on a new one.
func (g *Geometry) connection() (*dbus.Conn, error) {
	g.startMu.Lock()
	defer g.startMu.Unlock()

	if g.conn != nil && g.conn.Connected() {
		return g.conn, nil
	}

	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}

	g.conn = conn

	return conn, nil
}

// connectionClosed is called by a watcher when its channel closes. It returns
// true only if conn is still current, so a stale watcher can't clear the
// cache or schedule another install.
func (g *Geometry) connectionClosed(conn *dbus.Conn) bool {
	g.startMu.Lock()
	defer g.startMu.Unlock()

	if g.conn != conn {
		return false
	}

	g.conn = nil

	return true
}

// installScript writes the KWin script to disk, then loads and starts it.
func (g *Geometry) installScript(conn *dbus.Conn) error {
	dir, dirErr := scriptDir()
	if dirErr != nil {
		return dirErr
	}

	path := filepath.Join(dir, scriptFileName)

	writeErr := writeScript(path)
	if writeErr != nil {
		return writeErr
	}

	obj := conn.Object(scriptingDest, scriptingPath)

	// Best-effort unload of a stale copy from a previous run.
	_ = obj.Call(scriptingIface+".unloadScript", 0, path).Err

	var id int32

	loadErr := obj.Call(scriptingIface+".loadScript", 0, path).Store(&id)
	if loadErr != nil {
		return fmt.Errorf("loadScript: %w", loadErr)
	}

	startErr := obj.Call(scriptingIface+".start", 0).Err
	if startErr != nil {
		return fmt.Errorf("start: %w", startErr)
	}

	return nil
}

// scriptDir returns $XDG_RUNTIME_DIR, and only that. Never fall back to
// os.TempDir(), since KWin executes the file and /tmp is world writable.
//
// The dir must be 0700 per the XDG spec. Ownership isn't checked, since a
// 0700 dir owned by someone else fails the write anyway.
func scriptDir() (string, error) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return "", errNoRuntimeDir
	}

	// Stat follows symlinks, so the real target directory is checked.
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("XDG_RUNTIME_DIR: %w", err)
	}

	if !info.IsDir() {
		return "", fmt.Errorf("%w: %s is not a directory at all", errRuntimeDirNotPrivate, dir)
	}

	if info.Mode().Perm()&scriptDirShared != 0 {
		return "", fmt.Errorf(
			"%w: %s is mode %04o, wanted 0700",
			errRuntimeDirNotPrivate, dir, info.Mode().Perm(),
		)
	}

	return dir, nil
}

// writeScript writes a temp file beside path and renames it over, like
// internal/adapter/platform/linux/portal_restore_token.go. The file gets
// scriptFileMode, and KWin never sees a partial script.
func writeScript(path string) error {
	// Unique temp name so racing daemons don't share a partial file.
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}

	defer func() { _ = os.Remove(temp.Name()) }()

	err = temp.Chmod(scriptFileMode)
	if err != nil {
		_ = temp.Close()

		return err
	}

	_, err = temp.WriteString(geometryScript)
	if err != nil {
		_ = temp.Close()

		return err
	}

	err = temp.Close()
	if err != nil {
		return err
	}

	return os.Rename(temp.Name(), path)
}
