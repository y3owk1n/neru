//go:build linux

package linux

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/godbus/dbus/v5"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Shared xdg-desktop-portal plumbing: dialing the session bus, calls answered
// by a Request's Response signal, and closing sessions. KWin implements
// neither wlr protocol, so KDE uses RemoteDesktop for input
// (portal_remotedesktop.go) and ScreenCast for capture (portal_screencast.go).
// Separate sessions on separate connections, so hints and grid alone never
// ask to share the screen.
//
// Connections are private since the portal ends a session when its
// connection closes. Never use dbus.SessionBus() here.
const (
	// portalBusName is xdg-desktop-portal's well-known name.
	portalBusName = "org.freedesktop.portal.Desktop"
	// portalObjectPath exports every portal interface.
	portalObjectPath = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	// portalRequestPathPrefix starts a Request's object path, followed by our
	// unique name and handle token, so we can listen before calling.
	portalRequestPathPrefix = "/org/freedesktop/portal/desktop/request/"
	// portalRequestNamespace holds every Request, so one match rule per
	// connection is enough.
	portalRequestNamespace = dbus.ObjectPath("/org/freedesktop/portal/desktop/request")
	// portalRequestInterface has the Response signal.
	portalRequestInterface = "org.freedesktop.portal.Request"
	// portalResponseSignal is the Response signal's member name.
	portalResponseSignal = "Response"
	// portalSessionCloseMethod closes a session without waiting for the portal
	// to notice the connection closed.
	portalSessionCloseMethod = "org.freedesktop.portal.Session.Close"
)

// portalPersistUntilRevoked is persist_mode 2. Mode 1 doesn't survive a
// restart.
const portalPersistUntilRevoked uint32 = 2

// Response codes from the portal's Request::Response signal.
const (
	portalResponseSuccess  uint32 = 0
	portalResponseCanceled uint32 = 1
	portalResponseEnded    uint32 = 2
)

// portalHandleTokenKey is the option holding the token the portal builds the
// Request path from.
const portalHandleTokenKey = "handle_token"

// portalSessionHandleTokenKey is the CreateSession option holding the token
// the session path is built from.
const portalSessionHandleTokenKey = "session_handle_token"

// portalRestoreTokenKey is the option for a stored grant and the key Start
// returns the new token under, for both interfaces.
const portalRestoreTokenKey = "restore_token"

// portalNoParentWindow is Start's parent_window. Neru's layer shell overlays
// have no toplevel, so the portal places the dialog.
const portalNoParentWindow = ""

// noPortalCallFlags is a plain method call. Don't set NO_REPLY_EXPECTED. The
// reply has the Request handle.
const noPortalCallFlags = 0

// portalSignalBuffer fits one Response per call in the longest handshake,
// with room to spare. godbus defers delivery when full.
const portalSignalBuffer = 4

// portalHandleTokenBytes is the handle token's random bytes. It only needs to
// be unique among in-flight requests on one connection.
const portalHandleTokenBytes = 8

// Portal interface names for errors, so users know which grant failed.
const (
	portalNameRemoteDesktop = "RemoteDesktop"
	portalNameScreenCast    = "ScreenCast"
)

// portalBusDialer is process-wide since a wedged session bus is too. It
// closes private connections no caller is still waiting for.
var portalBusDialer = &sessionBusDialer{
	connect: connectPrivateSessionBus,
	policy:  refuseWhileDialing,
}

// dialPortalBus connects to the session bus without letting a hung bus block
// the caller. The input path calls this holding the keyboard grab, and
// dbus.ConnectSessionBus can't be canceled, so the dial runs on an abandonable
// goroutine (session_bus_dial.go).
//
// Only one dial is outstanding at a time, shared by both grants, so a wedged
// bus fails later callers at once. The slot frees when ConnectSessionBus
// returns, so an open consent dialog blocks nothing.
func dialPortalBus(ctx context.Context) (*dbus.Conn, error) {
	return portalBusConnection(ctx, portalBusDialer)
}

// portalBusConnection dials once and phrases the failure: no bus, timed out,
// or another dial still in flight.
func portalBusConnection(ctx context.Context, dialer *sessionBusDialer) (*dbus.Conn, error) {
	conn, err := dialer.dial(ctx)

	switch {
	case err == nil:
		return conn, nil
	case errors.Is(err, errSessionBusDialInFlight):
		return nil, derrors.New(
			derrors.CodeTimeout,
			"an earlier connection to the D-Bus session bus is still unanswered, "+
				"so xdg-desktop-portal cannot be reached yet",
		)
	case errors.Is(err, errSessionBusDialAbandoned):
		return nil, derrors.Wrap(
			ctx.Err(),
			derrors.CodeTimeout,
			"the D-Bus session bus did not accept a connection in time",
		)
	default:
		return nil, derrors.Wrap(
			err,
			derrors.CodeNotSupported,
			"no reachable D-Bus session bus, so xdg-desktop-portal cannot be "+
				"asked for a session",
		)
	}
}

// portalRequester makes portal calls answered by a Request Response signal.
type portalRequester struct {
	conn    *dbus.Conn
	portal  dbus.BusObject
	sender  string
	name    string
	signals chan *dbus.Signal
}

// newPortalRequester subscribes to Response signals on conn and returns the
// requester and a release func. Subscribing before any call avoids the race
// the portal spec warns of, where a Response beats the method reply. Call
// release when the handshake ends. name appears in every error.
func newPortalRequester(
	ctx context.Context,
	conn *dbus.Conn,
	name string,
) (*portalRequester, func(), error) {
	names := conn.Names()
	if len(names) == 0 {
		return nil, nil, derrors.New(
			derrors.CodeActionFailed,
			"the D-Bus session bus assigned no unique name, so no portal request "+
				"could be listened for",
		)
	}

	requester := &portalRequester{
		conn:    conn,
		portal:  conn.Object(portalBusName, portalObjectPath),
		sender:  names[0],
		name:    name,
		signals: make(chan *dbus.Signal, portalSignalBuffer),
	}

	conn.Signal(requester.signals)

	// One match rule is enough for all Requests, since they share a path namespace.
	err := conn.AddMatchSignalContext(ctx,
		dbus.WithMatchInterface(portalRequestInterface),
		dbus.WithMatchMember(portalResponseSignal),
		dbus.WithMatchPathNamespace(portalRequestNamespace),
	)
	if err != nil {
		conn.RemoveSignal(requester.signals)

		return nil, nil, derrors.Wrapf(
			err,
			derrors.CodeActionFailed,
			"could not subscribe to the %s portal's replies",
			name,
		)
	}

	release := func() {
		_ = conn.RemoveMatchSignal(
			dbus.WithMatchInterface(portalRequestInterface),
			dbus.WithMatchMember(portalResponseSignal),
			dbus.WithMatchPathNamespace(portalRequestNamespace),
		)

		conn.RemoveSignal(requester.signals)
	}

	return requester, release, nil
}

// call makes one portal call and waits for its Request to answer. It sets the
// handle token itself, since the Response path derives from it.
func (r *portalRequester) call(
	ctx context.Context,
	method string,
	options map[string]dbus.Variant,
	args ...any,
) (map[string]dbus.Variant, error) {
	handleToken := portalHandleToken()
	options[portalHandleTokenKey] = dbus.MakeVariant(handleToken)

	var handle dbus.ObjectPath

	err := r.portal.CallWithContext(
		ctx,
		method,
		noPortalCallFlags,
		append(append([]any{}, args...), options)...,
	).Store(&handle)
	if err != nil {
		return nil, portalCallFailed(err, "the "+r.name+" portal refused "+method)
	}

	// Prefer the returned handle. Derive the path only if the portal sent none.
	if handle == "" {
		handle = portalRequestPath(r.sender, handleToken)
	}

	return r.await(ctx, handle, method)
}

// await blocks until the Request at handle sends its Response or ctx is done.
func (r *portalRequester) await(
	ctx context.Context,
	handle dbus.ObjectPath,
	method string,
) (map[string]dbus.Variant, error) {
	responseName := portalRequestInterface + "." + portalResponseSignal

	for {
		select {
		case <-ctx.Done():
			return nil, derrors.Wrapf(
				ctx.Err(),
				derrors.CodeTimeout,
				"the %s portal did not answer %s in time",
				r.name,
				method,
			)
		case signal, open := <-r.signals:
			if !open {
				return nil, derrors.Newf(
					derrors.CodeActionFailed,
					"the D-Bus session bus closed while waiting for %s",
					method,
				)
			}

			if signal.Path != handle || signal.Name != responseName {
				continue
			}

			code, results, err := decodePortalResponse(r.name, signal)
			if err != nil {
				return nil, err
			}

			err = portalResponseError(r.name, code)
			if err != nil {
				return nil, err
			}

			return results, nil
		}
	}
}

// createPortalSession calls CreateSession and returns the session handle.
func createPortalSession(
	ctx context.Context,
	requester *portalRequester,
	method string,
) (dbus.ObjectPath, error) {
	results, err := requester.call(ctx, method,
		map[string]dbus.Variant{
			portalSessionHandleTokenKey: dbus.MakeVariant(portalHandleToken()),
		})
	if err != nil {
		return "", err
	}

	session, ok := portalSessionHandle(results)
	if !ok {
		return "", derrors.Newf(
			derrors.CodeActionFailed,
			"the %s portal created a session but named no session handle",
			requester.name,
		)
	}

	return session, nil
}

// portalCallFailed phrases a failed portal call. Never wrap the bus error, its
// body may quote the restore token. Only the error name is kept. Timeouts get
// CodeTimeout so a slow portal isn't taken as a rejected grant
// (storedGrantPresumedDead).
func portalCallFailed(err error, message string) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return derrors.New(derrors.CodeTimeout, message+", and the request ran out of time")
	}

	name := busErrorName(err)
	if name != "" {
		return derrors.New(derrors.CodeActionFailed, message+" ("+name+")")
	}

	return derrors.New(derrors.CodeActionFailed, message)
}

// busErrorName returns a D-Bus error's name, or "". godbus returns dbus.Error
// by value from calls and by pointer from NewError, so both are matched.
func busErrorName(err error) string {
	var busError dbus.Error

	var busErrorPtr *dbus.Error

	switch {
	case errors.As(err, &busError):
		return busError.Name
	case errors.As(err, &busErrorPtr):
		return busErrorPtr.Name
	default:
		return ""
	}
}

// closePortalSession closes a session right away, so the grant and any
// screen sharing indicator go away. No reply expected, since the suspend and
// resume reset calls it holding the keyboard grab.
func closePortalSession(conn *dbus.Conn, session dbus.ObjectPath) {
	_ = conn.Object(portalBusName, session).
		Call(portalSessionCloseMethod, dbus.FlagNoReplyExpected).Err
}

// decodePortalResponse reads a Response signal's (code, results) pair.
func decodePortalResponse(
	name string,
	signal *dbus.Signal,
) (uint32, map[string]dbus.Variant, error) {
	const responseBodyLength = 2

	if len(signal.Body) < responseBodyLength {
		return 0, nil, derrors.Newf(
			derrors.CodeActionFailed,
			"the %s portal sent a malformed reply",
			name,
		)
	}

	code, ok := signal.Body[0].(uint32)
	if !ok {
		return 0, nil, derrors.Newf(
			derrors.CodeActionFailed,
			"the %s portal sent a reply with no response code",
			name,
		)
	}

	results, _ := signal.Body[1].(map[string]dbus.Variant)

	return code, results, nil
}

// portalResponseError maps a Response code to an error. Cancel gets its own
// error since the user chose it.
func portalResponseError(name string, code uint32) error {
	switch code {
	case portalResponseSuccess:
		return nil
	case portalResponseCanceled:
		return errPortalRequestCanceled
	case portalResponseEnded:
		return derrors.Newf(
			derrors.CodeActionFailed,
			"the %s portal ended the request before it was answered",
			name,
		)
	default:
		return derrors.Newf(
			derrors.CodeActionFailed,
			"the %s portal answered with an unknown response code %d",
			name,
			code,
		)
	}
}

// portalSessionHandle reads the session handle from a CreateSession reply.
// The spec says string but some portals send an object path, so accept both.
func portalSessionHandle(results map[string]dbus.Variant) (dbus.ObjectPath, bool) {
	value, ok := results["session_handle"]
	if !ok {
		return "", false
	}

	switch handle := value.Value().(type) {
	case string:
		return dbus.ObjectPath(handle), handle != ""
	case dbus.ObjectPath:
		return handle, handle != ""
	default:
		return "", false
	}
}

// portalRequestPath derives a Request's object path per the portal spec. The
// sender's unique name loses its leading colon, dots become underscores, and
// the handle token is appended.
func portalRequestPath(sender, handleToken string) dbus.ObjectPath {
	element := strings.ReplaceAll(strings.TrimPrefix(sender, ":"), ".", "_")

	return dbus.ObjectPath(portalRequestPathPrefix + element + "/" + handleToken)
}

// portalHandleToken returns a random token. It goes into an object path, so
// it stays within [A-Za-z0-9_].
func portalHandleToken() string {
	buffer := make([]byte, portalHandleTokenBytes)

	// crypto/rand.Read never fails on supported platforms.
	_, _ = rand.Read(buffer)

	return "neru_" + hex.EncodeToString(buffer)
}
