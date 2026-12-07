//go:build linux

package linux

import (
	"context"

	"github.com/godbus/dbus/v5"
)

// The org.freedesktop.portal.RemoteDesktop handshake. Transport is in
// portal_bus.go.
//
// liboeffis wraps this but doesn't expose a restore token, so KDE would show
// its "Remote Control" dialog on every start. So the four D-Bus calls live
// here, and libei takes over at the EIS socket.

// RemoteDesktop methods in call order.
const (
	remoteDesktopCreateSession = "org.freedesktop.portal.RemoteDesktop.CreateSession"
	remoteDesktopSelectDevices = "org.freedesktop.portal.RemoteDesktop.SelectDevices"
	remoteDesktopStart         = "org.freedesktop.portal.RemoteDesktop.Start"
	remoteDesktopConnectToEIS  = "org.freedesktop.portal.RemoteDesktop.ConnectToEIS"
)

// Device types for the RemoteDesktop `types` bitmask.
const (
	portalDeviceKeyboard uint32 = 1
	portalDevicePointer  uint32 = 2
)

// openRemoteDesktopSession runs the RemoteDesktop handshake and returns the
// EIS socket for libei. A non-empty restoreToken restores that grant without a
// dialog. Per spec a bad token just prompts, and the caller handles backends
// that refuse it. ctx bounds every step, including the dial.
func openRemoteDesktopSession(ctx context.Context, restoreToken string) (portalGrant, error) {
	conn, err := dialPortalBus(ctx)
	if err != nil {
		return portalGrant{}, unrelatedToStoredGrant(err)
	}

	grant, err := negotiateRemoteDesktop(ctx, conn, restoreToken)
	if err != nil {
		_ = conn.Close()

		return portalGrant{}, err
	}

	return grant, nil
}

// negotiateRemoteDesktop runs CreateSession, SelectDevices, Start and
// ConnectToEIS on conn and returns the grant.
func negotiateRemoteDesktop(
	ctx context.Context,
	conn *dbus.Conn,
	restoreToken string,
) (portalGrant, error) {
	// Failures up to CreateSession happen before the token is sent.
	requester, release, err := newPortalRequester(ctx, conn, portalNameRemoteDesktop)
	if err != nil {
		return portalGrant{}, unrelatedToStoredGrant(err)
	}

	defer release()

	session, err := createPortalSession(ctx, requester, remoteDesktopCreateSession)
	if err != nil {
		return portalGrant{}, unrelatedToStoredGrant(err)
	}

	// SelectDevices sends the token and Start consumes it, so their errors stay
	// unmarked and count against the stored grant.
	err = selectRemoteDesktopDevices(ctx, requester, session, restoreToken)
	if err != nil {
		closePortalSession(conn, session)

		return portalGrant{}, err
	}

	newToken, err := startRemoteDesktopSession(ctx, requester, session)
	if err != nil {
		closePortalSession(conn, session)

		return portalGrant{}, err
	}

	// The grant is complete after Start, so the token isn't at fault.
	eisFD, err := connectToEIS(ctx, requester, session)
	if err != nil {
		closePortalSession(conn, session)

		return portalGrant{}, unrelatedToStoredGrant(err)
	}

	return portalGrant{
		eisFD:        eisFD,
		restoreToken: newToken,
		close: func() {
			closePortalSession(conn, session)

			_ = conn.Close()
		},
	}, nil
}

// selectRemoteDesktopDevices is step 2. It sends the restore token and asks
// for persistence.
func selectRemoteDesktopDevices(
	ctx context.Context,
	requester *portalRequester,
	session dbus.ObjectPath,
	restoreToken string,
) error {
	_, err := requester.call(ctx, remoteDesktopSelectDevices,
		portalSelectDevicesOptions(restoreToken), session)

	return err
}

// startRemoteDesktopSession is step 3, which shows the consent dialog when
// nothing is restored. It returns the next restore token, empty if the portal
// didn't persist the grant.
func startRemoteDesktopSession(
	ctx context.Context,
	requester *portalRequester,
	session dbus.ObjectPath,
) (string, error) {
	results, err := requester.call(ctx, remoteDesktopStart,
		map[string]dbus.Variant{},
		session, portalNoParentWindow)
	if err != nil {
		return "", err
	}

	// No token means no persistence, and the next start prompts again.
	token, _ := results[portalRestoreTokenKey].Value().(string)

	return token, nil
}

// connectToEIS is step 4, a plain call returning the socket directly. The
// caller owns the fd.
func connectToEIS(
	ctx context.Context,
	requester *portalRequester,
	session dbus.ObjectPath,
) (int, error) {
	var socket dbus.UnixFD

	err := requester.portal.CallWithContext(
		ctx,
		remoteDesktopConnectToEIS,
		noPortalCallFlags,
		session,
		map[string]dbus.Variant{},
	).Store(&socket)
	if err != nil {
		return 0, portalCallFailed(
			err,
			"the RemoteDesktop portal granted a session but would not hand over an "+
				"EIS socket to inject through",
		)
	}

	return int(socket), nil
}

// portalSelectDevicesOptions builds the SelectDevices options. portalRequester
// adds the handle token. An empty restore token is left out, since some
// backends reject an empty one.
func portalSelectDevicesOptions(restoreToken string) map[string]dbus.Variant {
	options := map[string]dbus.Variant{
		"types":        dbus.MakeVariant(portalDeviceKeyboard | portalDevicePointer),
		"persist_mode": dbus.MakeVariant(portalPersistUntilRevoked),
	}

	if restoreToken != "" {
		options[portalRestoreTokenKey] = dbus.MakeVariant(restoreToken)
	}

	return options
}

// Compile check, so a signature drift can't drop this grant from
// establishPortalGrant.
var _ portalRestorableGrant = portalGrant{}
