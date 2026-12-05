//go:build integration && linux

package atspi

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"go.uber.org/zap"
)

// The UI watcher runs against a fake registry and fake applications on a
// private dbus-daemon, once as at-spi2-core 2.46+ answers and once as an
// older registry that takes no application name.

// fakeRegistry records the RegisterEvent and DeregisterEvent calls it gets.
type fakeRegistry struct {
	scoped bool

	mu    sync.Mutex
	calls []string
}

func (r *fakeRegistry) Introspect() (string, *dbus.Error) {
	if r.scoped {
		return `<node><interface name="org.a11y.atspi.Registry"><method name="RegisterEvent">` +
			`<arg direction="in" name="event" type="s"/><arg direction="in" name="properties" type="as"/>` +
			`<arg direction="in" name="app_bus_name" type="s"/></method></interface></node>`, nil
	}

	return `<node><interface name="org.a11y.atspi.Registry"><method name="RegisterEvent">` +
		`<arg direction="in" name="event" type="s"/></method></interface></node>`, nil
}

func (r *fakeRegistry) record(call string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.calls = append(r.calls, call)
}

func (r *fakeRegistry) recorded() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.calls)
}

// scopedRegistry answers the 2.46+ signatures, globalRegistry the older ones.
type (
	scopedRegistry struct{ *fakeRegistry }
	globalRegistry struct{ *fakeRegistry }
)

func (r scopedRegistry) RegisterEvent(event string, _ []string, app string) *dbus.Error {
	r.record("register " + event + " " + app)

	return nil
}

func (r scopedRegistry) DeregisterEvent(event, app string) *dbus.Error {
	r.record("deregister " + event + " " + app)

	return nil
}

func (r globalRegistry) RegisterEvent(event string) *dbus.Error {
	r.record("register " + event)

	return nil
}

func (r globalRegistry) DeregisterEvent(event string) *dbus.Error {
	r.record("deregister " + event)

	return nil
}

// fakeRole answers GetRole for one element.
type fakeRole struct{ role uint32 }

func (f fakeRole) GetRole() (uint32, *dbus.Error) { return f.role, nil }

func startRegistry(t *testing.T, address string, scoped bool) *fakeRegistry {
	t.Helper()

	conn := connectBus(t, address)
	registry := &fakeRegistry{scoped: scoped}

	var methods any = globalRegistry{registry}
	if scoped {
		methods = scopedRegistry{registry}
	}

	exports := map[string]any{
		"org.a11y.atspi.Registry":             methods,
		"org.freedesktop.DBus.Introspectable": registry,
	}

	for iface, object := range exports {
		err := conn.Export(object, atspiRegistryObjPath, iface)
		if err != nil {
			t.Fatalf("export %s: %v", iface, err)
		}
	}

	reply, err := conn.RequestName(atspiRegistryDest, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own %s: reply %v, error %v", atspiRegistryDest, reply, err)
	}

	return registry
}

// startApp connects a fake application that exports a button and a text run.
func startApp(t *testing.T, address string) *dbus.Conn {
	t.Helper()

	app := connectBus(t, address)

	for path, role := range map[dbus.ObjectPath]uint32{"/button": atspiRolePB, "/text": atspiRoleStatic} {
		err := app.Export(fakeRole{role: role}, path, atspiAccessibleIfc)
		if err != nil {
			t.Fatalf("export %s: %v", path, err)
		}
	}

	return app
}

// emitAdd sends a ChildrenChanged add of child at index 0, as a toolkit does.
func emitAdd(t *testing.T, app *dbus.Conn, child dbus.ObjectPath) {
	t.Helper()

	err := app.Emit("/section", childChanged, "add", int32(0), int32(0),
		dbus.MakeVariant(accRef{Name: app.Names()[0], Path: child}), map[string]dbus.Variant{})
	if err != nil {
		t.Fatalf("emit: %v", err)
	}
}

func newTestUIWatcher(t *testing.T, address string) *uiWatcher {
	t.Helper()

	watcher := newUIWatcher(zap.NewNop(), func(handler dbus.SignalHandler) (*dbus.Conn, error) {
		return dbus.Connect(address, dbus.WithSignalHandler(handler))
	})
	t.Cleanup(watcher.close)

	return watcher
}

// waitFor polls until cond holds, failing after two seconds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}

		time.Sleep(5 * time.Millisecond)
	}
}

// expectChanges checks the change count stays at want for a while.
func expectChanges(t *testing.T, changes *countingNotify, want int) {
	t.Helper()

	waitFor(t, "the change count", func() bool { return changes.count() >= want })
	time.Sleep(uiWatchQuiet + uiWatchBalance)

	if got := changes.count(); got != want {
		t.Fatalf("changes = %d, want %d", got, want)
	}
}

type countingNotify struct {
	mu sync.Mutex
	n  int
}

func (c *countingNotify) notify() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.n++
}

func (c *countingNotify) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.n
}

// registryCalls is what the fake registry records for each watched event.
func registryCalls(method, app string, scoped bool) []string {
	calls := make([]string, 0, len(uiWatchEvents))
	for _, event := range uiWatchEvents {
		call := method + " " + event
		if scoped {
			call += " " + app
		}

		calls = append(calls, call)
	}

	return calls
}

func TestUIWatcher_Post_ReportsTheWatchedAppsChangesOnly(t *testing.T) {
	for _, scoped := range []bool{true, false} {
		name := "registry older than 2.46"
		if scoped {
			name = "app-scoped registry"
		}

		t.Run(name, func(t *testing.T) {
			address := startPrivateBus(t)
			registry := startRegistry(t, address, scoped)
			app := startApp(t, address)
			other := startApp(t, address)
			appName := app.Names()[0]

			watcher := newTestUIWatcher(t, address)
			changes := &countingNotify{}
			watcher.post(uiWatchTarget{senders: []string{appName}, notify: changes.notify})

			waitFor(
				t,
				"the registrations",
				func() bool { return len(registry.recorded()) == len(uiWatchEvents) },
			)

			if got, want := registry.recorded(), registryCalls(
				"register",
				appName,
				scoped,
			); !slices.Equal(
				got,
				want,
			) {
				t.Fatalf("registrations = %q, want %q", got, want)
			}

			emitAdd(t, other, "/button")
			emitAdd(t, app, "/text")
			expectChanges(t, changes, 0)

			emitAdd(t, app, "/button")
			expectChanges(t, changes, 1)

			watcher.post(uiWatchTarget{})
			waitFor(
				t,
				"the deregistrations",
				func() bool { return len(registry.recorded()) == 2*len(uiWatchEvents) },
			)

			stopped := registry.recorded()[len(uiWatchEvents):]
			if want := registryCalls("deregister", appName, scoped); !slices.Equal(stopped, want) {
				t.Fatalf("calls after stop = %q, want %q", stopped, want)
			}

			emitAdd(t, app, "/button")
			expectChanges(t, changes, 1)
		})
	}
}

func TestUIWatcher_Post_MovesTheRegistrationsToANewApp(t *testing.T) {
	address := startPrivateBus(t)
	registry := startRegistry(t, address, true)
	first := startApp(t, address)
	second := startApp(t, address)

	watcher := newTestUIWatcher(t, address)
	changes := &countingNotify{}

	watcher.post(uiWatchTarget{senders: []string{first.Names()[0]}, notify: changes.notify})
	waitFor(
		t,
		"the first registrations",
		func() bool { return len(registry.recorded()) == len(uiWatchEvents) },
	)

	// The same target again, as every hints refresh posts, changes nothing.
	watcher.post(uiWatchTarget{senders: []string{first.Names()[0]}, notify: changes.notify})
	watcher.post(uiWatchTarget{senders: []string{second.Names()[0]}, notify: changes.notify})
	waitFor(t, "the move", func() bool { return len(registry.recorded()) == 3*len(uiWatchEvents) })

	moved := registry.recorded()[len(uiWatchEvents):]

	want := append(registryCalls("deregister", first.Names()[0], true),
		registryCalls("register", second.Names()[0], true)...)

	if !slices.Equal(moved, want) {
		t.Fatalf("calls for the move = %q, want %q", moved, want)
	}

	emitAdd(t, first, "/button")
	expectChanges(t, changes, 0)

	emitAdd(t, second, "/button")
	expectChanges(t, changes, 1)
}
