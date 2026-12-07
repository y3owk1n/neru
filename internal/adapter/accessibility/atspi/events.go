//go:build linux

package atspi

import (
	"context"

	"github.com/godbus/dbus/v5"
	"go.uber.org/zap"
)

// Active window tracking. Wayland gives no toplevel to AT-SPI mapping, so
// frame selection would scan every app. A window:activate listener caches the
// window, and findActiveFrame checks it against the live focus before use.
const (
	// atspiRegistryObjPath is the registry object RegisterEvent is called on,
	// not the tree root.
	atspiRegistryObjPath = dbus.ObjectPath("/org/a11y/atspi/registry")

	// atspiRegistryRegisterEvent tells the registry which events we want. Some
	// toolkits emit only to registered listeners.
	atspiRegistryRegisterEvent = "org.a11y.atspi.Registry.RegisterEvent"

	// atspiRegisterWindowActivate is the RegisterEvent argument for window
	// activation.
	atspiRegisterWindowActivate = "window:activate"

	// atspiEventWindowIfc and atspiSignalWindowActivate are the interface and
	// full signal name of the activation event.
	atspiEventWindowIfc       = "org.a11y.atspi.Event.Window"
	atspiSignalWindowActivate = "org.a11y.atspi.Event.Window.activate"

	// atspiEventChanBuffer sizes the signal channel. Activations are rare. When
	// the channel is full the signal is dropped and frame selection scans.
	atspiEventChanBuffer = 64
)

// atspiActiveWindow is the last window:activate source, with the identity to
// check it against focus.
type atspiActiveWindow struct {
	frame   accRef
	appName string // app name, checked against the focused app_id
	title   string // window title, tells sibling windows apart
}

// ensureA11yEvents registers the window:activate listener on conn once.
// Failures are fine, since frame selection falls back to the registry scan.
func (c *Client) ensureA11yEvents(conn *dbus.Conn) {
	// Publish the stop channel under activeMu so Close always finds it. Register
	// without the lock so a wedged registry blocks only this call.
	c.activeMu.Lock()
	if c.eventsClosed || c.eventsReady {
		c.activeMu.Unlock()

		return
	}

	stop := make(chan struct{})
	c.eventsStop = stop
	c.eventsReady = true
	c.activeMu.Unlock()

	matchCtx, cancelMatch := context.WithTimeout(context.Background(), atspiCallTimeout)
	err := conn.AddMatchSignalContext(matchCtx,
		dbus.WithMatchInterface(atspiEventWindowIfc),
		dbus.WithMatchMember("activate"),
	)

	cancelMatch()

	if err != nil {
		c.logger.Debug("AT-SPI AddMatchSignal failed; relying on scan fallback",
			zap.Error(err))

		// Roll back so a later call can retry, unless Close took the stop.
		c.activeMu.Lock()

		if c.eventsStop == stop {
			c.eventsStop = nil
			c.eventsReady = false
		}

		c.activeMu.Unlock()

		return
	}

	// Register after the match succeeds. The timeout keeps a wedged bus from
	// hanging the first hints request. Failure is fine, as some desktops
	// broadcast anyway.
	regCtx, cancel := context.WithTimeout(context.Background(), atspiCallTimeout)
	regCall := conn.Object(atspiRegistryDest, atspiRegistryObjPath).
		CallWithContext(regCtx, atspiRegistryRegisterEvent, 0, atspiRegisterWindowActivate)

	cancel()

	if regCall.Err != nil {
		c.logger.Debug("AT-SPI RegisterEvent failed; relying on scan fallback",
			zap.Error(regCall.Err))
	}

	signals := make(chan *dbus.Signal, atspiEventChanBuffer)
	conn.Signal(signals)

	go c.consumeWindowEvents(conn, signals, stop)

	c.logger.Debug("AT-SPI window:activate listener started")
}

// consumeWindowEvents records each window:activate source until stop or
// signals closes.
func (c *Client) consumeWindowEvents(
	conn *dbus.Conn,
	signals chan *dbus.Signal,
	stop chan struct{},
) {
	for {
		select {
		case <-stop:
			return
		case sig, ok := <-signals:
			if !ok {
				return
			}

			if sig == nil {
				continue
			}

			// Log every signal to tell a silent listener from a failing check.
			c.logger.Debug("AT-SPI event signal",
				zap.String("name", sig.Name),
				zap.String("sender", sig.Sender),
				zap.String("path", string(sig.Path)))

			if sig.Name != atspiSignalWindowActivate {
				continue
			}

			// The source window is the signal's sender and object path.
			c.recordActiveWindow(conn, accRef{Name: sig.Sender, Path: sig.Path})
		}
	}
}

// recordActiveWindow caches a newly active window's identity. Runs on the
// listener goroutine, off the hints path.
func (c *Client) recordActiveWindow(conn *dbus.Conn, frame accRef) {
	if frame.Name == "" || frame.Path == "" {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), atspiCallTimeout)
	defer cancel()

	// Cache only top level windows.
	role := c.roleName(ctx, conn, frame)
	if !isWindowRole(role) {
		return
	}

	active := &atspiActiveWindow{
		frame:   frame,
		appName: c.name(ctx, conn, accRef{Name: frame.Name, Path: atspiRootPath}),
		title:   c.name(ctx, conn, frame),
	}

	c.activeMu.Lock()
	c.activeWindow = active
	c.activeMu.Unlock()

	c.logger.Debug("AT-SPI recorded active window",
		zap.String("bus", frame.Name),
		zap.String("app", active.appName))
}

// activeWindowMatching returns the cached window if it still matches focus, or
// false to fall back to the scan.
func (c *Client) activeWindowMatching(focusedAppID, focusedTitle string) (accRef, bool) {
	// No focus identity (GNOME without the extension) means the cache can't be
	// checked.
	if focusedAppID == "" {
		return accRef{}, false
	}

	c.activeMu.Lock()
	active := c.activeWindow
	c.activeMu.Unlock()

	if active == nil {
		return accRef{}, false
	}

	if !appMatchesFocusedID(active.appName, focusedAppID) {
		return accRef{}, false
	}

	// The title must match too, so switching to a sibling window misses the
	// cache. An untitled cache entry fails against a titled focus. Otherwise a
	// failed title read would let a stale sibling through.
	if focusedTitle != "" &&
		(active.title == "" || !titleMatchesFocused(active.title, focusedTitle)) {
		return accRef{}, false
	}

	return active.frame, true
}
