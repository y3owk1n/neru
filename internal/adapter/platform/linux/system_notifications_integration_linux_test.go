//go:build integration && linux

package linux_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Desktop Notification Specification names, spelled out here so a wrong name
// in the adapter can't pass on both sides.
const (
	notificationsName   = "org.freedesktop.Notifications"
	notificationsPath   = dbus.ObjectPath("/org/freedesktop/Notifications")
	criticalUrgency     = byte(2)
	normalUrgency       = byte(1)
	neverExpires        = int32(0)
	daemonChoosesExpiry = int32(-1)
)

// notifyCall is one delivered Notify, in spec argument order.
type notifyCall struct {
	appName  string
	replaces uint32
	icon     string
	summary  string
	body     string
	actions  []string
	hints    map[string]dbus.Variant
	expire   int32
}

// fakeDaemon fakes mako, dunst or a desktop daemon. It holds the notification
// name for the test and records what arrives.
type fakeDaemon struct {
	calls chan notifyCall
}

// Notify is the spec's only method. godbus derives the signature from these
// parameters, so a wrong order or type fails the call like a real daemon would.
func (d *fakeDaemon) Notify(
	appName string,
	replaces uint32,
	icon, summary, body string,
	actions []string,
	hints map[string]dbus.Variant,
	expire int32,
) (uint32, *dbus.Error) {
	d.calls <- notifyCall{
		appName:  appName,
		replaces: replaces,
		icon:     icon,
		summary:  summary,
		body:     body,
		actions:  actions,
		hints:    hints,
		expire:   expire,
	}

	return 1, nil
}

// startFakeDaemon takes the notification name on the session bus for this
// test. It skips when there's no bus (container, ssh) or a real daemon holds
// the name.
//
// The delivery tests and TestShowNotification_NoDaemon
// therefore never both run on one machine. Between them, dev desktops and CI
// run both.
func startFakeDaemon(t *testing.T) *fakeDaemon {
	t.Helper()

	conn, err := dbus.SessionBus()
	if err != nil {
		t.Skipf("no D-Bus session bus on this machine: %v", err)
	}

	daemon := &fakeDaemon{calls: make(chan notifyCall, 1)}

	err = conn.Export(daemon, notificationsPath, notificationsName)
	if err != nil {
		t.Fatalf("exporting the fake notification daemon failed: %v", err)
	}

	reply, err := conn.RequestName(notificationsName, dbus.NameFlagDoNotQueue)
	if err != nil {
		t.Fatalf("requesting %s failed: %v", notificationsName, err)
	}

	if reply != dbus.RequestNameReplyPrimaryOwner {
		t.Skipf("%s is already owned by a real notification daemon", notificationsName)
	}

	t.Cleanup(func() {
		_, _ = conn.ReleaseName(notificationsName)
		_ = conn.Export(nil, notificationsPath, notificationsName)
	})

	return daemon
}

// awaitNotification returns the delivered call, or fails if nothing arrives.
func (d *fakeDaemon) awaitNotification(t *testing.T) notifyCall {
	t.Helper()

	select {
	case call := <-d.calls:
		return call
	case <-time.After(5 * time.Second):
		t.Fatal("no Notify reached the daemon within 5s")

		return notifyCall{}
	}
}

func TestShowNotification_Freedesktop(t *testing.T) {
	daemon := startFakeDaemon(t)

	err := linux.ShowNotification(context.Background(), "Neru", "Scroll invert: on")
	if err != nil {
		t.Fatalf("ShowNotification failed against a live daemon: %v", err)
	}

	call := daemon.awaitNotification(t)

	if call.summary != "Neru" {
		t.Errorf("summary = %q, want %q", call.summary, "Neru")
	}

	if call.body != "Scroll invert: on" {
		t.Errorf("body = %q, want %q", call.body, "Scroll invert: on")
	}

	if urgency, ok := call.hints["urgency"].Value().(byte); !ok || urgency != normalUrgency {
		t.Errorf("urgency hint = %v, want %d", call.hints["urgency"].Value(), normalUrgency)
	}

	if call.expire != daemonChoosesExpiry {
		t.Errorf("expire_timeout = %d, want %d (daemon's choice)",
			call.expire, daemonChoosesExpiry)
	}
}

func TestShowNotification_NoDaemon(t *testing.T) {
	conn, err := dbus.SessionBus()
	if err != nil {
		t.Skipf("no D-Bus session bus on this machine: %v", err)
	}

	var owned bool

	err = conn.BusObject().
		Call("org.freedesktop.DBus.NameHasOwner", 0, notificationsName).
		Store(&owned)
	if err != nil {
		t.Fatalf("asking the bus who owns %s failed: %v", notificationsName, err)
	}

	if owned {
		t.Skipf("%s is owned here, so the no-daemon path cannot be exercised", notificationsName)
	}

	// An activatable D-Bus service holds no name until this call starts it.
	// Then the notification arrives. Only a session with nothing activatable
	// counts.
	var activatable []string

	err = conn.BusObject().
		Call("org.freedesktop.DBus.ListActivatableNames", 0).
		Store(&activatable)
	if err != nil {
		t.Fatalf("asking the bus what it can start failed: %v", err)
	}

	if slices.Contains(activatable, notificationsName) {
		t.Skipf("%s is D-Bus activatable here, so a notification would start a daemon",
			notificationsName)
	}

	err = linux.ShowNotification(context.Background(), "Neru", "nobody is listening")
	if err == nil {
		t.Fatal("ShowNotification with no daemon returned nil; the message was dropped silently")
	}

	if !derrors.IsNotSupported(err) {
		t.Errorf("ShowNotification returned %v (code %q), want CodeNotSupported",
			err, derrors.GetCode(err))
	}
}

func TestShowAlert_StaysUp(t *testing.T) {
	daemon := startFakeDaemon(t)

	err := linux.ShowAlert(context.Background(), "Neru could not load the config", "line 3")
	if err != nil {
		t.Fatalf("ShowAlert failed against a live daemon: %v", err)
	}

	call := daemon.awaitNotification(t)

	if urgency, ok := call.hints["urgency"].Value().(byte); !ok || urgency != criticalUrgency {
		t.Errorf(
			"urgency hint = %v, want %d (critical)",
			call.hints["urgency"].Value(),
			criticalUrgency,
		)
	}

	if call.expire != neverExpires {
		t.Errorf("expire_timeout = %d, want %d (never)", call.expire, neverExpires)
	}
}
