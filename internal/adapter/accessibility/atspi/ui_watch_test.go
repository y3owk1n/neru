//go:build linux

package atspi

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/derrors"
)

const (
	testApp      = ":1.68"
	testSection  = dbus.ObjectPath("/org/a11y/atspi/accessible/12")
	testChild    = dbus.ObjectPath("/org/a11y/atspi/accessible/40")
	atspiRolePB  = 43 // ATSPI_ROLE_PUSH_BUTTON
	childChanged = atspiEventObjectIfc + ".ChildrenChanged"
)

// childrenChanged builds the event as godbus decodes it off the wire, where
// the variant's (so) arrives as a slice.
func childrenChanged(detail string, index int32) *dbus.Signal {
	return &dbus.Signal{
		Sender: testApp,
		Path:   testSection,
		Name:   childChanged,
		Body: []any{
			detail, index, int32(0),
			dbus.MakeVariant([]any{testApp, testChild}),
			map[string]dbus.Variant{},
		},
	}
}

func event(name, detail string) *dbus.Signal {
	return &dbus.Signal{
		Sender: testApp,
		Path:   testSection,
		Name:   name,
		Body: []any{
			detail,
			int32(1),
			int32(0),
			dbus.MakeVariant(int32(0)),
			map[string]dbus.Variant{},
		},
	}
}

func TestClassifySignal(t *testing.T) {
	slot := childSlot{sender: testApp, path: testSection, index: 2}

	tests := []struct {
		name   string
		signal *dbus.Signal
		role   uint32
		roleOK bool
		want   uiEvent
	}{
		{
			"a button added is a change",
			childrenChanged("add", 2),
			atspiRolePB,
			true,
			uiEvent{kind: uiEventChanged},
		},
		{
			"Firefox's add/system detail is read as add",
			childrenChanged("add/system", 2),
			atspiRolePB,
			true,
			uiEvent{kind: uiEventChanged},
		},
		{
			"a static child added is text",
			childrenChanged("add", 2),
			atspiRoleStatic,
			true,
			uiEvent{kind: uiEventText, slot: slot},
		},
		{
			"a label added is text, as GTK 4 adds one under the X11 grab",
			childrenChanged("add", 2),
			atspiRoleLabel,
			true,
			uiEvent{kind: uiEventText, slot: slot},
		},
		{
			"an added child that cannot be read is text",
			childrenChanged("add", 2),
			0,
			false,
			uiEvent{kind: uiEventText, slot: slot},
		},
		{
			"a removal waits for balance",
			childrenChanged("remove", 2),
			0,
			false,
			uiEvent{kind: uiEventRemoved, slot: slot},
		},
		{
			"Firefox's text rewrite at index -1 is ignored",
			childrenChanged("add", -1),
			atspiRolePB,
			true,
			uiEvent{},
		},
		{
			"a removal at index -1 is ignored",
			childrenChanged("remove/system", -1),
			0,
			false,
			uiEvent{},
		},
		{
			"an element shown is a change",
			event(atspiEventObjectIfc+".StateChanged", "showing"),
			0,
			false,
			uiEvent{kind: uiEventChanged},
		},
		{
			"a focus change is ignored",
			event(atspiEventObjectIfc+".StateChanged", "focused"),
			0,
			false,
			uiEvent{},
		},
		{
			"a text change is ignored",
			event(atspiEventObjectIfc+".TextChanged", "insert"),
			0,
			false,
			uiEvent{},
		},
		{
			"a name change is ignored",
			event(atspiEventObjectIfc+".PropertyChange", "accessible-name"),
			0,
			false,
			uiEvent{},
		},
		{
			"a window activated is a change",
			event(atspiEventWindowIfc+".Activate", ""),
			0,
			false,
			uiEvent{kind: uiEventChanged},
		},
		{
			"the lowercase window member is read too",
			event(atspiEventWindowIfc+".activate", ""),
			0,
			false,
			uiEvent{kind: uiEventChanged},
		},
		{
			"a window deactivated is ignored, as the X11 keyboard grab sends one",
			event(atspiEventWindowIfc+".Deactivate", ""),
			0,
			false,
			uiEvent{},
		},
		{"a window moved is ignored", event(atspiEventWindowIfc+".Move", ""), 0, false, uiEvent{}},
		{
			"a document loaded is a change",
			event(atspiEventDocumentIfc+".LoadComplete", ""),
			0,
			false,
			uiEvent{kind: uiEventChanged},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := classifySignal(test.signal, func(ref accRef) (uint32, bool) {
				if ref != (accRef{Name: testApp, Path: testChild}) {
					t.Errorf("role read of %+v, want the event's child", ref)
				}

				return test.role, test.roleOK
			})
			if got != test.want {
				t.Errorf("classifySignal() = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestUIChangeClassifier_Observe(t *testing.T) {
	atMs := func(ms int) time.Time { return time.Unix(0, 0).Add(time.Duration(ms) * time.Millisecond) }
	slot := func(index int32) childSlot { return childSlot{sender: testApp, path: testSection, index: index} }
	removed := func(index int32) uiEvent { return uiEvent{kind: uiEventRemoved, slot: slot(index)} }
	text := func(index int32) uiEvent { return uiEvent{kind: uiEventText, slot: slot(index)} }

	type step struct {
		ms    int
		event uiEvent
	}

	tests := []struct {
		name    string
		steps   []step
		checkAt int
		wantDue bool
	}{
		{"a removal alone counts once it goes unbalanced", []step{{0, removed(0)}}, 50, true},
		{"a removal is not due before the balance window ends", []step{{0, removed(0)}}, 49, false},
		{
			"Chromium's text rewrite, a removal then a text add, is no change",
			[]step{{0, removed(0)}, {2, text(0)}},
			60,
			false,
		},
		{
			"a text add before its removal balances it too",
			[]step{{0, text(0)}, {2, removed(0)}},
			60,
			false,
		},
		{
			"a text add at another index does not balance",
			[]step{{0, removed(0)}, {2, text(1)}},
			60,
			true,
		},
		{"a text add too late does not balance", []step{{0, text(0)}, {60, removed(0)}}, 110, true},
		{
			"one text add balances only one removal",
			[]step{{0, removed(0)}, {1, removed(0)}, {2, text(0)}},
			60,
			true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var classifier uiChangeClassifier

			for _, s := range test.steps {
				if classifier.observe(s.event, atMs(s.ms)) {
					t.Fatalf("observe(%+v) reported a change at once", s.event)
				}
			}

			if got := classifier.due(atMs(test.checkAt)); got != test.wantDue {
				t.Errorf("due(%d ms) = %v, want %v", test.checkAt, got, test.wantDue)
			}
		})
	}
}

func TestUIChangeClassifier_Observe_ReportsAChangeAtOnce(t *testing.T) {
	var classifier uiChangeClassifier

	if !classifier.observe(uiEvent{kind: uiEventChanged}, time.Now()) {
		t.Error("observe(changed) = false, want true")
	}
}

var errNoBus = errors.New("no bus")

func TestUIWatcher_Close_ReturnsWhileWatchesArrive(t *testing.T) {
	watcher := newUIWatcher(zap.NewNop(), func(dbus.SignalHandler) (*dbus.Conn, error) {
		return nil, errNoBus
	})

	var posters sync.WaitGroup

	for range 4 {
		posters.Go(func() {
			for range 50 {
				watcher.post(uiWatchTarget{senders: []string{testApp}, notify: func() {}})
				watcher.post(uiWatchTarget{})
			}
		})
	}

	closed := make(chan struct{})

	go func() {
		watcher.close()
		close(closed)
	}()

	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("close did not return")
	}

	posters.Wait()

	// A watch after close starts nothing and returns at once.
	watcher.post(uiWatchTarget{senders: []string{testApp}, notify: func() {}})
}

// TestClient_WatchUI_RefusesWhenTheScanMissedTheBus pins the refusal Linux
// users meet without an AT-SPI bus. A nil here would read as a watch taken,
// and hints would wait on changes nothing ever reports.
func TestClient_WatchUI_RefusesWhenTheScanMissedTheBus(t *testing.T) {
	client := &Client{logger: zap.NewNop(), uiWatch: newUIWatcher(zap.NewNop(), nil)}

	err := client.WatchUI(func() {})
	if !derrors.IsNotSupported(err) {
		t.Errorf("WatchUI() error = %v, want CodeNotSupported", err)
	}
}
