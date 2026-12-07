//go:build linux

package kwin

import (
	"sync"

	"github.com/godbus/dbus/v5"
	"go.uber.org/zap"
)

// Watches KWin joining or leaving the bus. `kwin --replace` or a Plasma crash
// kills the script, and the cache would otherwise go stale.

const (
	dbusNameOwnerMember = "NameOwnerChanged"
	dbusNameOwnerSignal = dbusIface + "." + dbusNameOwnerMember

	// NameOwnerChanged has (name, oldOwner, newOwner).
	nameOwnerArgs     = 3
	nameOwnerNewIndex = 2

	// ownerSignalBuffer has room for each signal on the connection, including
	// unmatched ones like NameAcquired, to stay off godbus's overflow path
	// (a goroutine per signal).
	ownerSignalBuffer = 32
)

// claim tracks which connection holds the restart watch. A new connection can
// claim before the old watcher exits, and a watcher releases only its own.
type claim struct {
	mu   sync.Mutex
	conn *dbus.Conn
}

// take reports whether the caller should arm the watch on conn.
func (c *claim) take(conn *dbus.Conn) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn == conn {
		return false
	}

	c.conn = conn

	return true
}

// release clears the claim if conn holds it.
func (c *claim) release(conn *dbus.Conn) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn == conn {
		c.conn = nil
	}
}

// watchKWin subscribes to org.kde.KWin owner changes. Losing the name clears
// the cache, gaining it installs the script.
//
// Armed before checking KWin is present, since a daemon started with the
// session often beats KWin to the bus. A match rule owns and exports nothing,
// so this stays within #1430. Armed once per connection.
func (g *Geometry) watchKWin(conn *dbus.Conn) {
	if !g.watching.take(conn) {
		return
	}

	matchErr := conn.AddMatchSignal(
		dbus.WithMatchInterface(dbusIface),
		dbus.WithMatchMember(dbusNameOwnerMember),
		dbus.WithMatchArg(0, scriptingDest),
	)
	if matchErr != nil {
		g.watching.release(conn)
		g.log().Debug("KWin restart watch unavailable", zap.Error(matchErr))

		return
	}

	signals := make(chan *dbus.Signal, ownerSignalBuffer)
	conn.Signal(signals)

	go g.serveOwnerChanges(conn, signals)
}

// serveOwnerChanges runs for the life of the connection. When the channel
// closes it clears the cache, records errBusClosed and reinstalls on a new
// connection.
func (g *Geometry) serveOwnerChanges(conn *dbus.Conn, signals <-chan *dbus.Signal) {
	for signal := range signals {
		owner, ok := kwinOwnerFrom(signal)
		if !ok {
			continue
		}

		g.kwinOwnerChanged(owner)
	}

	g.watching.release(conn)

	if !g.connectionClosed(conn) {
		return
	}

	g.log().Debug("KWin bridge connection closed; reinstalling on a new one")

	g.invalidate()
	g.recordAttempt(g.forgetInstall(), errBusClosed)
	g.EnsureStarted()
}

// kwinOwnerFrom returns the new owner from a NameOwnerChanged for
// org.kde.KWin, empty when released. Checks shape since the bus also delivers
// unmatched signals like NameAcquired.
func kwinOwnerFrom(signal *dbus.Signal) (string, bool) {
	if signal == nil || signal.Name != dbusNameOwnerSignal || len(signal.Body) < nameOwnerArgs {
		return "", false
	}

	name, nameOK := signal.Body[0].(string)
	if !nameOK || name != scriptingDest {
		return "", false
	}

	owner, ownerOK := signal.Body[nameOwnerNewIndex].(string)
	if !ownerOK {
		return "", false
	}

	return owner, true
}

// kwinOwnerChanged clears the cache and forgets the install when KWin leaves
// or joins the bus.
//
// Leaving records errKWinAbsent, since an empty cache with no error means
// "nothing focused". The next successful install clears it.
func (g *Geometry) kwinOwnerChanged(owner string) {
	g.invalidate()

	// Retire in-flight attempts so a late one can't overwrite errKWinAbsent.
	generation := g.forgetInstall()

	if owner == "" {
		g.recordAttempt(generation, errKWinAbsent)

		return
	}

	g.log().Debug("KWin is on the session bus; installing the geometry script")

	g.EnsureStarted()
}
