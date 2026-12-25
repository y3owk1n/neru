//go:build linux

package atspi

import (
	"github.com/godbus/dbus/v5"
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
)

// readA11yStatus reads IsEnabled and ScreenReaderEnabled from
// org.a11y.Status. Toolkits build their tree only once these are on.
func (c *Client) readA11yStatus() (bool, bool, error) {
	conn, connErr := dbus.SessionBus()
	if connErr != nil {
		return false, false, connErr
	}

	obj := conn.Object(a11yBusDest, a11yBusPath)

	var isVariant dbus.Variant

	getErr := obj.Call("org.freedesktop.DBus.Properties.Get", 0,
		a11yStatusIfc, a11yPropIsEnabled).Store(&isVariant)
	if getErr != nil {
		return false, false, getErr
	}

	isOn, _ := isVariant.Value().(bool)

	var srVariant dbus.Variant

	getErr = obj.Call("org.freedesktop.DBus.Properties.Get", 0,
		a11yStatusIfc, a11yPropScreenReader).Store(&srVariant)
	if getErr != nil {
		return false, false, getErr
	}

	srOn, _ := srVariant.Value().(bool)

	return isOn, srOn, nil
}

// setA11yStatus writes IsEnabled and ScreenReaderEnabled on org.a11y.Status.
// IsEnabled goes on first and off last.
func (c *Client) setA11yStatus(srEnabled, isEnabled bool) error {
	conn, connErr := dbus.SessionBus()
	if connErr != nil {
		return connErr
	}

	obj := conn.Object(a11yBusDest, a11yBusPath)

	var props []string
	if !srEnabled {
		props = []string{a11yPropScreenReader, a11yPropIsEnabled}
	} else {
		props = []string{a11yPropIsEnabled, a11yPropScreenReader}
	}

	for _, prop := range props {
		var propVal bool
		switch prop {
		case a11yPropIsEnabled:
			propVal = isEnabled
		case a11yPropScreenReader:
			propVal = srEnabled
		}

		err := obj.Call("org.freedesktop.DBus.Properties.Set", 0,
			a11yStatusIfc, prop, dbus.MakeVariant(propVal)).Err
		if err != nil {
			return err
		}
	}

	c.logger.Debug("AT-SPI status set",
		zap.Bool("is_enabled", isEnabled),
		zap.Bool("screen_reader_enabled", srEnabled))

	return nil
}

// setA11yProp writes a single org.a11y.Status property.
func (c *Client) setA11yProp(prop string, val bool) error {
	conn, err := dbus.SessionBus()
	if err != nil {
		return err
	}

	return conn.Object(a11yBusDest, a11yBusPath).
		Call("org.freedesktop.DBus.Properties.Set", 0,
			a11yStatusIfc, prop, dbus.MakeVariant(val)).Err
}

// ensureA11yEnabled turns AT-SPI on once and saves the old status for Close to
// restore. a11yMu is held across the D-Bus calls, so Close never sees a half
// done activation.
func (c *Client) ensureA11yEnabled() error {
	c.a11yMu.Lock()
	defer c.a11yMu.Unlock()

	if c.activated {
		return nil
	}

	if c.closed {
		return errClientClosed
	}

	savedIsOn, savedSrOn, err := c.readA11yStatus()
	if err != nil {
		return err
	}

	c.savedIsOn = savedIsOn
	c.savedSrOn = savedSrOn

	err = c.setA11yProp(a11yPropIsEnabled, true)
	if err != nil {
		return err
	}

	err = c.setA11yProp(a11yPropScreenReader, true)
	if err != nil {
		_ = c.setA11yProp(a11yPropIsEnabled, c.savedIsOn) // best-effort rollback

		return err
	}

	go c.windowOrigin.start()

	c.activated = true

	c.logger.Debug("AT-SPI accessibility enabled (lazy)")

	return nil
}

// dialA11yBus opens a new connection to the AT-SPI bus. A non-nil handler gets
// the signals in place of godbus's channel fan out.
func (c *Client) dialA11yBus(handler dbus.SignalHandler) (*dbus.Conn, error) {
	session, err := dbus.SessionBus()
	if err != nil {
		return nil, err
	}

	var addr string

	err = session.Object(a11yBusDest, a11yBusPath).
		Call("org.a11y.Bus.GetAddress", 0).Store(&addr)
	if err != nil {
		return nil, err
	}

	if handler == nil {
		return dbus.Connect(addr)
	}

	return dbus.Connect(addr, dbus.WithSignalHandler(handler))
}

// ensureA11yConn lazily connects to the dedicated AT-SPI bus.
func (c *Client) ensureA11yConn() (*dbus.Conn, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Recheck closed under mu. Close sets it before taking mu, so either we bail
	// or Close sees c.a11y and closes it. Nothing leaks.
	c.a11yMu.Lock()
	closed := c.closed
	c.a11yMu.Unlock()

	if closed {
		return nil, errClientClosed
	}

	if c.a11yReady && c.a11y != nil && c.a11y.Connected() {
		return c.a11y, nil
	}

	conn, connErr := c.dialA11yBus(nil)
	if connErr != nil {
		return nil, connErr
	}

	c.a11y = conn
	c.a11yReady = true

	// The window:activate listener is tied to the old connection. Stop it, force
	// a re-register, and drop the cached window.
	c.activeMu.Lock()

	if c.eventsStop != nil {
		close(c.eventsStop)
		c.eventsStop = nil
	}

	c.eventsReady = false
	c.activeWindow = nil

	c.activeMu.Unlock()

	return conn, nil
}

// focusStableSince reports whether focus still matches the frame selection by
// app_id and title. A mismatch means the frame is stale. With no app_id (X11)
// it returns true. Identical or empty titles hide a switch between siblings.
func (c *Client) focusStableSince(selectedAppID, selectedTitle string) bool {
	currentAppID, currentTitle, ok := linux.FocusedAppIdentity(
		platform.DetectLinuxBackend().String(),
	)
	if !ok {
		return true
	}

	return currentAppID == selectedAppID && currentTitle == selectedTitle
}
