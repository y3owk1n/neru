package systray_test

import (
	"bytes"
	"context"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest"
	"go.uber.org/zap/zaptest/observer"

	"github.com/y3owk1n/neru/v2/internal/app/components/systray"
	"github.com/y3owk1n/neru/v2/internal/buildinfo"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
)

// mockApp implements AppInterface for testing.
type mockApp struct {
	mu                   sync.Mutex
	disabledModes        map[domain.Mode]bool
	isEnabled            bool
	hiddenForScreenShare bool
	scrollInverted       bool
	activatedMode        domain.Mode
	configPath           string
	reloadCalled         bool
	reloadErr            error
	activationErr        error
	enabledCallback      func(bool)
	screenShareCallback  func(bool)
	scrollInvertCallback func(bool)
}

func (m *mockApp) ModeEnabled(mode domain.Mode) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return !m.disabledModes[mode]
}

func (m *mockApp) IsEnabled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.isEnabled
}

func (m *mockApp) SetEnabled(enabled bool) {
	m.mu.Lock()
	m.isEnabled = enabled
	m.mu.Unlock()

	if m.enabledCallback != nil {
		m.enabledCallback(enabled)
	}
}

func (m *mockApp) ActivateMode(mode domain.Mode) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.activatedMode = mode

	return m.activationErr
}

func (m *mockApp) GetConfigPath() string { return m.configPath }
func (m *mockApp) ReloadConfig(ctx context.Context, configPath string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.reloadCalled = true

	return m.reloadErr
}

func (m *mockApp) OnEnabledStateChanged(callback func(bool)) uint64 {
	m.enabledCallback = callback

	return 0
}
func (m *mockApp) OffEnabledStateChanged(id uint64) {}
func (m *mockApp) ToggleEnabled() {
	m.SetEnabled(!m.IsEnabled())
}

func (m *mockApp) IsOverlayHiddenForScreenShare() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.hiddenForScreenShare
}

func (m *mockApp) SetOverlayHiddenForScreenShare(hide bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.hiddenForScreenShare = hide
}

func (m *mockApp) ToggleOverlayHiddenForScreenShare() bool {
	m.mu.Lock()
	newState := !m.hiddenForScreenShare
	m.hiddenForScreenShare = newState
	m.mu.Unlock()

	m.screenShareCallback(newState)

	return newState
}

func (m *mockApp) OnScreenShareStateChanged(callback func(bool)) uint64 {
	m.screenShareCallback = callback
	callback(m.IsOverlayHiddenForScreenShare())

	return 0
}
func (m *mockApp) OffScreenShareStateChanged(id uint64) {}
func (m *mockApp) IsScrollInverted() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.scrollInverted
}

func (m *mockApp) SetScrollInverted(inverted bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.scrollInverted = inverted
}

func (m *mockApp) ToggleScrollInvert() bool {
	m.mu.Lock()
	newState := !m.scrollInverted
	m.scrollInverted = newState
	m.mu.Unlock()

	m.scrollInvertCallback(newState)

	return newState
}

func (m *mockApp) OnScrollInvertStateChanged(callback func(bool)) uint64 {
	m.scrollInvertCallback = callback
	callback(m.IsScrollInverted())

	return 0
}
func (m *mockApp) OffScrollInvertStateChanged(id uint64) {}
func (m *mockApp) Quit()                                 {}

func (m *mockApp) reloaded() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.reloadCalled
}

func (m *mockApp) activated() domain.Mode {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.activatedMode
}

func (m *mockApp) setModeDisabled(mode domain.Mode, disabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.disabledModes == nil {
		m.disabledModes = make(map[domain.Mode]bool)
	}

	m.disabledModes[mode] = disabled
}

func TestComponent_OnReady(t *testing.T) {
	logger := zaptest.NewLogger(t)
	mockApp := &mockApp{}

	tray := &portmocks.MockSystrayPort{}
	component := systray.NewComponent(mockApp, tray, nil, logger)

	component.OnReady()

	// The mock lets this assert the visible menu.
	items := tray.Items()
	if len(items) == 0 {
		t.Fatal("OnReady() created no menu items")
	}

	// Spot-check entries the menu always has.
	for _, want := range []string{"Help", "Open Config", "Activate Modes"} {
		if tray.FindItem(want) == nil {
			var titles []string
			for _, item := range items {
				if title := item.Title(); title != "" {
					titles = append(titles, title)
				}
			}

			t.Errorf("OnReady() built no %q item; got %v", want, titles)
		}
	}
}

// trayIconAtReady builds the menu for one enabled state and returns the
// tray's icon.
func trayIconAtReady(t *testing.T, enabled bool) []byte {
	t.Helper()

	tray := &portmocks.MockSystrayPort{}
	component := systray.NewComponent(
		&mockApp{isEnabled: enabled},
		tray,
		nil,
		zaptest.NewLogger(t),
	)

	component.OnReady()

	t.Cleanup(component.OnExit)

	icon, _ := tray.Icon()

	return icon
}

func TestComponent_OnReadyPausedIcon(t *testing.T) {
	running := trayIconAtReady(t, true)
	paused := trayIconAtReady(t, false)

	if len(running) == 0 {
		t.Fatal("the tray was left with no icon while running")
	}

	if len(paused) == 0 {
		t.Fatal("the tray was left with no icon while paused")
	}

	if bytes.Equal(running, paused) {
		t.Error("the tray shows the same icon running and paused; the paused state is invisible")
	}
}

func TestComponent_OnExit(t *testing.T) {
	logger := zaptest.NewLogger(t)
	mockApp := &mockApp{}

	tray := &portmocks.MockSystrayPort{}
	component := systray.NewComponent(mockApp, tray, nil, logger)

	component.OnReady()

	// Shutdown can call OnExit and Close more than once on overlapping paths. A
	// panic or double close fails the test.
	component.OnExit()
	component.OnExit()
	component.Close()

	if tray.FindItem("Help") == nil {
		t.Error("OnExit() should not tear down the menu the tray still owns")
	}
}

// modeChild returns the Activate Modes entry for label, with or without the
// ": Disabled" suffix.
func modeChild(
	t *testing.T,
	tray *portmocks.MockSystrayPort,
	label string,
) *portmocks.MockSystrayMenuItem {
	t.Helper()

	for _, child := range tray.FindItem("Activate Modes").Children() {
		title := child.Title()
		if title == label || title == label+": Disabled" {
			return child
		}
	}

	t.Fatalf("Activate Modes has no %q entry", label)

	return nil
}

// eventually fails the test unless cond holds within a second. The menu loop
// applies state changes on a separate goroutine.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}

		time.Sleep(5 * time.Millisecond)
	}
}

func TestComponent_ConfigChangedModeItems(t *testing.T) {
	app := &mockApp{isEnabled: true}
	app.setModeDisabled(domain.ModeBisect, true)

	tray := &portmocks.MockSystrayPort{}
	component := systray.NewComponent(app, tray, nil, zaptest.NewLogger(t))

	component.OnReady()
	t.Cleanup(component.OnExit)

	bisect := modeChild(t, tray, "Bisect")
	if !bisect.Disabled() || bisect.Title() != "Bisect: Disabled" {
		t.Fatalf(
			"bisect disabled in config: got title %q, disabled %v",
			bisect.Title(),
			bisect.Disabled(),
		)
	}

	app.setModeDisabled(domain.ModeBisect, false)
	app.setModeDisabled(domain.ModeGrid, true)
	component.ConfigChanged()

	eventually(t, "bisect to be enabled", func() bool {
		return !bisect.Disabled() && bisect.Title() == "Bisect"
	})

	grid := modeChild(t, tray, "Grid")
	eventually(t, "grid to be disabled", func() bool {
		return grid.Disabled() && grid.Title() == "Grid: Disabled"
	})
}

func TestComponent_PausedGreysModes(t *testing.T) {
	app := &mockApp{isEnabled: false}
	tray := &portmocks.MockSystrayPort{}
	component := systray.NewComponent(app, tray, nil, zaptest.NewLogger(t))

	component.OnReady()
	t.Cleanup(component.OnExit)

	modes := tray.FindItem("Activate Modes")
	if !modes.Disabled() {
		t.Fatal("Activate Modes is selectable while Neru is paused")
	}

	app.SetEnabled(true)
	eventually(
		t,
		"Activate Modes to be enabled on resume",
		func() bool { return !modes.Disabled() },
	)

	app.SetEnabled(false)
	eventually(t, "Activate Modes to be greyed out on pause", modes.Disabled)
}

func TestComponent_VimEntry(t *testing.T) {
	app := &mockApp{isEnabled: true}
	tray := &portmocks.MockSystrayPort{}
	component := systray.NewComponent(app, tray, nil, zaptest.NewLogger(t))

	component.OnReady()
	t.Cleanup(component.OnExit)

	modeChild(t, tray, "Vim").Click()

	eventually(t, "the Vim entry to activate vim mode", func() bool {
		return app.activated() == domain.ModeVim
	})
}

func TestComponent_ToggleCheckmarks(t *testing.T) {
	tests := []struct {
		name  string
		title string
		app   *mockApp
	}{
		{
			name:  "screen share starts hidden",
			title: "Hide from Screen Share",
			app:   &mockApp{hiddenForScreenShare: true},
		},
		{
			name:  "scroll starts inverted",
			title: "Invert Scroll",
			app:   &mockApp{scrollInverted: true},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tray := &portmocks.MockSystrayPort{}
			component := systray.NewComponent(test.app, tray, nil, zaptest.NewLogger(t))

			component.OnReady()
			t.Cleanup(component.OnExit)

			item := tray.FindItem(test.title)
			if item == nil {
				t.Fatalf("the menu has no %q item", test.title)
			}

			eventually(t, "the item to start checked", item.Checked)

			item.Click()
			eventually(
				t,
				"the first click to uncheck the item",
				func() bool { return !item.Checked() },
			)

			item.Click()
			eventually(t, "the second click to check the item", item.Checked)
		})
	}
}

func TestComponent_StateNotifications(t *testing.T) {
	tests := []struct {
		name   string
		change func(app *mockApp) func(bool)
		shows  func(tray *portmocks.MockSystrayPort) bool
	}{
		{
			name: "enabled",
			change: func(app *mockApp) func(bool) {
				app.mu.Lock()
				defer app.mu.Unlock()

				app.isEnabled = true

				return app.enabledCallback
			},
			shows: func(tray *portmocks.MockSystrayPort) bool {
				return !tray.FindItem("Activate Modes").Disabled()
			},
		},
		{
			name: "screen share",
			change: func(app *mockApp) func(bool) {
				app.SetOverlayHiddenForScreenShare(true)

				return app.screenShareCallback
			},
			shows: func(tray *portmocks.MockSystrayPort) bool {
				return tray.FindItem("Hide from Screen Share").Checked()
			},
		},
		{
			name: "scroll invert",
			change: func(app *mockApp) func(bool) {
				app.SetScrollInverted(true)

				return app.scrollInvertCallback
			},
			shows: func(tray *portmocks.MockSystrayPort) bool {
				return tray.FindItem("Invert Scroll").Checked()
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := &mockApp{}
			tray := &portmocks.MockSystrayPort{}
			component := systray.NewComponent(app, tray, nil, zaptest.NewLogger(t))

			component.OnReady()
			t.Cleanup(component.OnExit)

			notify := test.change(app)
			notify(false)

			eventually(t, "the tray to show the state the app holds", func() bool {
				return test.shows(tray)
			})
		})
	}
}

// notifications records the messages the tray shows.
type notifications struct {
	mu       sync.Mutex
	messages []string
}

func (n *notifications) port() *portmocks.MockSystemPort {
	return &portmocks.MockSystemPort{
		ShowNotificationFunc: func(_ context.Context, _, message string) error {
			n.mu.Lock()
			defer n.mu.Unlock()

			n.messages = append(n.messages, message)

			return nil
		},
	}
}

func (n *notifications) shown() []string {
	n.mu.Lock()
	defer n.mu.Unlock()

	return append([]string(nil), n.messages...)
}

func TestComponent_ModeClickRefusal(t *testing.T) {
	app := &mockApp{
		isEnabled: true,
		activationErr: derrors.New(derrors.CodeActionFailed,
			"vim mode needs the screen recording permission"),
	}
	shown := &notifications{}
	tray := &portmocks.MockSystrayPort{}
	component := systray.NewComponent(app, tray, shown.port(), zaptest.NewLogger(t))

	component.OnReady()
	t.Cleanup(component.OnExit)

	modeChild(t, tray, "Vim").Click()

	eventually(t, "the refusal to be notified", func() bool {
		messages := shown.shown()

		return len(messages) == 1 && messages[0] == "vim mode needs the screen recording permission"
	})
}

// The failure case waits for the warning because the tray logs it after the
// reload returns, and ending earlier raced with the log write.
func TestComponent_ReloadClick(t *testing.T) {
	tests := []struct {
		name      string
		reloadErr error
		want      string
	}{
		{name: "success", want: "Config reloaded"},
		{name: "failure", reloadErr: derrors.New(derrors.CodeInvalidConfig, "bad config")},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := &mockApp{isEnabled: true, reloadErr: test.reloadErr}
			shown := &notifications{}
			tray := &portmocks.MockSystrayPort{}

			// The tee writes to the observer second, so anything the observer has is
			// already in the test log.
			observed, logs := observer.New(zapcore.WarnLevel)
			logger := zap.New(zapcore.NewTee(zaptest.NewLogger(t).Core(), observed))
			component := systray.NewComponent(app, tray, shown.port(), logger)

			component.OnReady()
			t.Cleanup(component.OnExit)

			tray.FindItem("Reload Config").Click()
			eventually(t, "the reload to run", app.reloaded)

			if test.want == "" {
				eventually(t, "the failed reload to be logged", func() bool {
					return logs.FilterMessage("Failed to reload config from systray").Len() == 1
				})

				if got := shown.shown(); len(got) != 0 {
					t.Fatalf(
						"a failed reload notified %q, but its alert already reports the failure",
						got,
					)
				}

				return
			}

			eventually(t, "the reload to be notified", func() bool {
				got := shown.shown()

				return len(got) == 1 && got[0] == test.want
			})
		})
	}
}

func TestComponent_AboutClick(t *testing.T) {
	tray := &portmocks.MockSystrayPort{}
	component := systray.NewComponent(&mockApp{}, tray, nil, zaptest.NewLogger(t))

	component.OnReady()
	t.Cleanup(component.OnExit)

	tray.Items()[0].Click()
	eventually(t, "the About panel to open", func() bool {
		return tray.AboutVersion() == buildinfo.Version
	})
}

func TestComponent_ModeClickSecureInput(t *testing.T) {
	app := &mockApp{
		isEnabled: true,
		activationErr: derrors.New(derrors.CodeSecureInputEnabled,
			"secure input is enabled - a password field may be focused"),
	}
	shown := &notifications{}
	tray := &portmocks.MockSystrayPort{}
	component := systray.NewComponent(app, tray, shown.port(), zaptest.NewLogger(t))

	component.OnReady()
	t.Cleanup(component.OnExit)

	modeChild(t, tray, "Vim").Click()
	eventually(t, "the mode click to run", func() bool { return app.activated() == domain.ModeVim })

	time.Sleep(50 * time.Millisecond)

	if got := shown.shown(); len(got) != 0 {
		t.Fatalf("the tray notified %q, but the mode handler already notifies secure input", got)
	}
}
