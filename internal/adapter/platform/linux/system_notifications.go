//go:build linux

package linux

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Desktop notifications and alerts for every Linux backend, over the tray's
// session bus. Pure Go, so no _nocgo twin. Minimal wlroots setups often have
// no daemon, so every failure says why.
const (
	notifyBusName              = "org.freedesktop.Notifications"
	notifyObjectPath           = dbus.ObjectPath("/org/freedesktop/Notifications")
	notifyMethod               = "org.freedesktop.Notifications.Notify"
	notifyAppName              = "Neru"
	nameHasOwnerMethod         = "org.freedesktop.DBus.NameHasOwner"
	listActivatableNamesMethod = "org.freedesktop.DBus.ListActivatableNames"
	// Bus errors that mean no daemon is running.
	serviceUnknownError = "org.freedesktop.DBus.Error.ServiceUnknown"
	nameHasNoOwnerError = "org.freedesktop.DBus.Error.NameHasNoOwner"
	urgencyHint         = "urgency"
	// noNotificationIcon leaves app_icon empty for the daemon's default.
	noNotificationIcon = ""
	// noCallFlags must not include NO_REPLY_EXPECTED. Errors arrive in the
	// reply.
	noCallFlags = 0
)

// Urgency levels from the freedesktop Desktop Notification Specification.
const (
	urgencyNormal   byte = 1
	urgencyCritical byte = 2
)

// Expiry timeouts in milliseconds. -1 lets the daemon pick, 0 never expires.
const (
	expireDaemonChoice int32 = -1
	expireNever        int32 = 0
)

// replacesNothing is the replaces_id for a new notification. Neru keeps no ids.
const replacesNothing uint32 = 0

// notifyTimeout caps one round trip when ctx has no deadline.
const notifyTimeout = 2 * time.Second

// Delivery failures shown to the user.
const (
	noSessionBusDetail = "no reachable D-Bus session bus on this linux session, so " +
		notifyBusName + " cannot be asked to show anything"
	noDaemonDetail = "no notification daemon on this linux session. Nothing owns " +
		notifyBusName + ", and the session bus has no service registered to start one " +
		"on demand. Install or start one (mako, dunst, or the desktop's own)"
	dialTimedOutDetail = "the D-Bus session bus on this linux session did not accept a " +
		"connection in time"
)

// notification is one desktop notification.
type notification struct {
	summary string
	body    string
	urgency byte
	expire  int32
}

// toastNotification is what ShowNotification sends. Normal urgency, daemon
// picks the expiry.
func toastNotification(title, message string) notification {
	return notification{
		summary: title,
		body:    message,
		urgency: urgencyNormal,
		expire:  expireDaemonChoice,
	}
}

// alertNotification is what ShowAlert sends. Linux clients can't show a modal
// like NSAlert, so it's a critical notification, which the spec says daemons
// must not expire.
func alertNotification(title, message string) notification {
	return notification{
		summary: title,
		body:    message,
		urgency: urgencyCritical,
		expire:  expireNever,
	}
}

// notifier delivers notifications over the session bus.
type notifier struct {
	// dialer bounds the uncancellable dial (session_bus_dial.go).
	dialer *sessionBusDialer

	mu sync.Mutex
	// conn caches the last dial's connection. A failed dial clears it.
	conn *dbus.Conn
}

// newNotifier builds a notifier whose callers wait on a running dial. The
// connection is processWide since the tray shares it.
func newNotifier(connect func() (*dbus.Conn, error)) *notifier {
	return &notifier{
		dialer: &sessionBusDialer{
			connect:     connect,
			policy:      awaitTheDialInFlight,
			processWide: true,
		},
	}
}

// sessionNotifier is the process-wide notifier, sharing the tray's connection.
var sessionNotifier = newNotifier(dbus.SessionBus)

// ShowNotification shows a desktop notification. No session bus or daemon is
// CodeNotSupported.
func ShowNotification(ctx context.Context, title, message string) error {
	return sessionNotifier.send(ctx, toastNotification(title, message))
}

// ShowAlert shows a message that stays up until dismissed. No session bus or
// daemon is CodeNotSupported. See alertNotification.
func ShowAlert(ctx context.Context, title, message string) error {
	return sessionNotifier.send(ctx, alertNotification(title, message))
}

// send delivers one notification and waits for the reply. Failures map to
// derrors codes.
func (n *notifier) send(ctx context.Context, note notification) error {
	callCtx, cancel := withNotifyDeadline(ctx)
	defer cancel()

	conn, err := n.session(callCtx)
	if err != nil {
		return err
	}

	call := conn.Object(notifyBusName, notifyObjectPath).CallWithContext(
		callCtx,
		notifyMethod,
		noCallFlags,
		notifyAppName,
		replacesNothing,
		noNotificationIcon,
		note.summary,
		note.body,
		[]string{},
		map[string]dbus.Variant{urgencyHint: dbus.MakeVariant(note.urgency)},
		note.expire,
	)
	if call.Err != nil {
		return notifyError(call.Err)
	}

	return nil
}

// daemonReachable reports whether a notification sent now would reach a
// daemon, without showing one. It also checks activatable names, since most
// desktops start the daemon on the first Notify.
func (n *notifier) daemonReachable(ctx context.Context) error {
	callCtx, cancel := withNotifyDeadline(ctx)
	defer cancel()

	conn, err := n.session(callCtx)
	if err != nil {
		return err
	}

	var owned bool

	err = conn.BusObject().
		CallWithContext(callCtx, nameHasOwnerMethod, noCallFlags, notifyBusName).
		Store(&owned)
	if err != nil {
		return notifyError(err)
	}

	if owned {
		return nil
	}

	var activatable []string

	err = conn.BusObject().
		CallWithContext(callCtx, listActivatableNamesMethod, noCallFlags).
		Store(&activatable)
	if err != nil {
		// Report what we know, which is that nothing owns the name.
		return derrors.Wrap(err, derrors.CodeNotSupported, noDaemonDetail)
	}

	if !daemonReachableFrom(owned, activatable) {
		return derrors.New(derrors.CodeNotSupported, noDaemonDetail)
	}

	return nil
}

// daemonReachableFrom reports whether a daemon holds the name or the bus would
// start one.
func daemonReachableFrom(owned bool, activatable []string) bool {
	return owned || slices.Contains(activatable, notifyBusName)
}

// session returns a live session bus connection, dialing through
// session_bus_dial.go if needed. A failed dial also drops the cached
// connection, which had already disconnected.
func (n *notifier) session(ctx context.Context) (*dbus.Conn, error) {
	cached := n.cachedSession()
	if cached != nil {
		return cached, nil
	}

	conn, err := n.dialer.dial(ctx)
	if err == nil {
		n.remember(conn)

		return conn, nil
	}

	if errors.Is(err, errSessionBusDialAbandoned) {
		return nil, derrors.Wrap(ctx.Err(), derrors.CodeTimeout, dialTimedOutDetail)
	}

	// Drop the dead cached connection.
	n.remember(nil)

	if errors.Is(err, errSessionBusDialEmpty) {
		return nil, derrors.New(derrors.CodeNotSupported, noSessionBusDetail)
	}

	return nil, derrors.Wrap(err, derrors.CodeNotSupported, noSessionBusDetail)
}

// cachedSession returns the cached connection if it's still connected, else
// nil.
func (n *notifier) cachedSession() *dbus.Conn {
	n.mu.Lock()
	defer n.mu.Unlock()

	if n.conn == nil || !n.conn.Connected() {
		return nil
	}

	return n.conn
}

// remember caches conn, or nil after a failed dial.
func (n *notifier) remember(conn *dbus.Conn) {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.conn = conn
}

// withNotifyDeadline applies notifyTimeout when ctx has no deadline.
func withNotifyDeadline(ctx context.Context) (context.Context, context.CancelFunc) {
	_, ok := ctx.Deadline()
	if ok {
		return context.WithCancel(ctx)
	}

	return context.WithTimeout(ctx, notifyTimeout)
}

// notifyError classifies a failed call. CodeNotSupported means the session
// can't show notifications at all. A rejected message is CodeActionFailed.
func notifyError(err error) error {
	if isMissingDaemon(err) {
		return derrors.Wrap(err, derrors.CodeNotSupported, noDaemonDetail)
	}

	// The bus closed after the liveness check. The next call redials.
	if errors.Is(err, dbus.ErrClosed) {
		return derrors.Wrap(err, derrors.CodeNotSupported, noSessionBusDetail)
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return derrors.Wrap(
			err,
			derrors.CodeTimeout,
			"the linux notification daemon did not answer in time",
		)
	}

	return derrors.Wrap(
		err,
		derrors.CodeActionFailed,
		"the linux notification daemon rejected the message",
	)
}

// isMissingDaemon reports whether err means nothing owns the notification
// name. godbus returns dbus.Error by value from calls and by pointer from
// NewError, so match both.
func isMissingDaemon(err error) bool {
	var name string

	var busError dbus.Error

	var busErrorPtr *dbus.Error

	switch {
	case errors.As(err, &busError):
		name = busError.Name
	case errors.As(err, &busErrorPtr):
		name = busErrorPtr.Name
	default:
		return false
	}

	return name == serviceUnknownError || name == nameHasNoOwnerError
}
