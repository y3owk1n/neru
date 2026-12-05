//go:build darwin

package darwin_test

import (
	"math"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/platform/darwin"
)

// MockAppWatcher implements AppWatcher for testing.
type MockAppWatcher struct {
	launchCalls        []AppEvent
	terminateCalls     []AppEvent
	activateCalls      []AppEvent
	deactivateCalls    []AppEvent
	frontSwitchCalls   []AppEvent
	menuTrackingCalls  atomic.Int64
	screenChangeCalls  atomic.Int64
	mcActivatedCalls   atomic.Int64
	mcDeactivatedCalls atomic.Int64
}

// AppEvent is an app event.
type AppEvent struct {
	appName  string
	bundleID string
}

func (m *MockAppWatcher) HandleLaunch(appName, bundleID string) {
	m.launchCalls = append(m.launchCalls, AppEvent{appName, bundleID})
}

func (m *MockAppWatcher) HandleTerminate(appName, bundleID string) {
	m.terminateCalls = append(m.terminateCalls, AppEvent{appName, bundleID})
}

func (m *MockAppWatcher) HandleActivate(appName, bundleID string) {
	m.activateCalls = append(m.activateCalls, AppEvent{appName, bundleID})
}

func (m *MockAppWatcher) HandleDeactivate(appName, bundleID string) {
	m.deactivateCalls = append(m.deactivateCalls, AppEvent{appName, bundleID})
}

func (m *MockAppWatcher) HandleFrontAppSwitch(appName, bundleID string) {
	m.frontSwitchCalls = append(m.frontSwitchCalls, AppEvent{appName, bundleID})
}

func (m *MockAppWatcher) HandleMenuTrackingChanged() {
	m.menuTrackingCalls.Add(1)
}

func (m *MockAppWatcher) HandleScreenParametersChanged() {
	m.screenChangeCalls.Add(1)
}

func (m *MockAppWatcher) HandleMissionControlActivated() {
	m.mcActivatedCalls.Add(1)
}

func (m *MockAppWatcher) HandleMissionControlDeactivated() {
	m.mcDeactivatedCalls.Add(1)
}

func TestAppWatcherDispatchDroppedAfterClear(t *testing.T) {
	darwin.InitializeLogger(zap.NewNop())

	mock := &MockAppWatcher{}
	darwin.SetAppWatcher(mock)
	darwin.SetAppWatcher(nil)

	darwin.HandleAppLaunch("TestApp", "com.test.app")

	if len(mock.launchCalls) != 0 {
		t.Fatalf(
			"expected no dispatch after SetAppWatcher(nil), got %d calls",
			len(mock.launchCalls),
		)
	}

	// Screen changes take the async path, which must drop the event too.
	darwin.HandleScreenParametersChanged()

	time.Sleep(20 * time.Millisecond)

	if got := mock.screenChangeCalls.Load(); got != 0 {
		t.Fatalf("expected no async dispatch after SetAppWatcher(nil), got %d calls", got)
	}
}

func TestCallbacks(t *testing.T) {
	darwin.InitializeLogger(zap.NewNop())

	mock := &MockAppWatcher{}
	darwin.SetAppWatcher(mock)
	t.Cleanup(func() {
		darwin.SetAppWatcher(nil)
	})

	// Enable Mission Control detection so the handlers forward events
	darwin.SetDetectMissionControlEnabled(true)
	t.Cleanup(func() {
		darwin.SetDetectMissionControlEnabled(false)
	})

	t.Run("HandleAppLaunch", func(t *testing.T) {
		darwin.HandleAppLaunch("TestApp", "com.test.app")

		if len(mock.launchCalls) != 1 {
			t.Errorf("Expected 1 launch call, got %d", len(mock.launchCalls))
		}

		if mock.launchCalls[0].appName != "TestApp" {
			t.Errorf("Expected app name 'TestApp', got '%s'", mock.launchCalls[0].appName)
		}

		if mock.launchCalls[0].bundleID != "com.test.app" {
			t.Errorf("Expected bundle ID 'com.test.app', got '%s'", mock.launchCalls[0].bundleID)
		}
	})

	t.Run("HandleAppTerminate", func(t *testing.T) {
		darwin.HandleAppTerminate("TestApp", "com.test.app")

		if len(mock.terminateCalls) != 1 {
			t.Errorf("Expected 1 terminate call, got %d", len(mock.terminateCalls))
		}
	})

	t.Run("HandleAppActivate", func(t *testing.T) {
		darwin.HandleAppActivate("TestApp", "com.test.app")

		if len(mock.activateCalls) != 1 {
			t.Errorf("Expected 1 activate call, got %d", len(mock.activateCalls))
		}
	})

	t.Run("HandleAppDeactivate", func(t *testing.T) {
		darwin.HandleAppDeactivate("TestApp", "com.test.app")

		if len(mock.deactivateCalls) != 1 {
			t.Errorf("Expected 1 deactivate call, got %d", len(mock.deactivateCalls))
		}
	})

	t.Run("HandleFrontAppSwitched", func(t *testing.T) {
		darwin.HandleFrontAppSwitched("Notification Center", "com.apple.notificationcenterui")

		if len(mock.frontSwitchCalls) != 1 ||
			mock.frontSwitchCalls[0].bundleID != "com.apple.notificationcenterui" {
			t.Errorf("front switch calls = %v, want one for com.apple.notificationcenterui",
				mock.frontSwitchCalls)
		}
	})

	t.Run("HandleMenuTrackingChanged", func(t *testing.T) {
		darwin.HandleMenuTrackingChanged()

		// The handler is dispatched in a goroutine, so wait briefly for it to complete.
		time.Sleep(50 * time.Millisecond)

		if got := mock.menuTrackingCalls.Load(); got != 1 {
			t.Errorf("Expected 1 menu tracking call, got %d", got)
		}
	})

	t.Run("HandleScreenParametersChanged", func(t *testing.T) {
		darwin.HandleScreenParametersChanged()

		// The handler is dispatched in a goroutine, so wait briefly for it to complete.
		time.Sleep(50 * time.Millisecond)

		if got := mock.screenChangeCalls.Load(); got != 1 {
			t.Errorf("Expected 1 screen change call, got %d", got)
		}
	})

	t.Run("HandleMissionControlActivated", func(t *testing.T) {
		darwin.HandleMissionControlActivated()

		// The handler is dispatched in a goroutine, so wait briefly for it to complete.
		time.Sleep(50 * time.Millisecond)

		if got := mock.mcActivatedCalls.Load(); got != 1 {
			t.Errorf("Expected 1 mission control activated call, got %d", got)
		}
	})

	t.Run("HandleMissionControlDeactivated", func(t *testing.T) {
		darwin.HandleMissionControlDeactivated()

		// The handler is dispatched in a goroutine, so wait briefly for it to complete.
		time.Sleep(50 * time.Millisecond)

		if got := mock.mcDeactivatedCalls.Load(); got != 1 {
			t.Errorf("Expected 1 mission control deactivated call, got %d", got)
		}
	})
}

func TestActiveScreenBounds(t *testing.T) {
	darwin.InitializeLogger(zap.NewNop())

	bounds := darwin.ActiveScreenBounds()

	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		t.Errorf("ActiveScreenBounds() returned invalid bounds: %v", bounds)
	}

	if bounds.Min.X < -10000 || bounds.Min.Y < -10000 {
		t.Errorf("ActiveScreenBounds() returned unreasonable min values: %v", bounds.Min)
	}

	if bounds.Dx() > 10000 || bounds.Dy() > 10000 {
		t.Errorf(
			"ActiveScreenBounds() returned unreasonably large dimensions: %dx%d",
			bounds.Dx(),
			bounds.Dy(),
		)
	}
}

// TestSetApplicationAttribute pins the false a caller gets when the attribute
// cannot be set. Each row is one the bridge refuses whether or not this process
// holds accessibility permission, so the test never changes another app.
func TestSetApplicationAttribute(t *testing.T) {
	tests := []struct {
		name      string
		pid       int
		attribute string
	}{
		{
			name:      "unknown attribute on this process",
			pid:       os.Getpid(),
			attribute: "AXNeruNoSuchAttribute",
		},
		{
			name:      "real attribute on a pid no process holds",
			pid:       math.MaxInt32,
			attribute: "AXManualAccessibility",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			darwin.InitializeLogger(zap.NewNop())

			if darwin.SetApplicationAttribute(testCase.pid, testCase.attribute, true) {
				t.Errorf(
					"SetApplicationAttribute(%d, %q, true) = true, want false",
					testCase.pid,
					testCase.attribute,
				)
			}
		})
	}
}

// TestIsSecureInputEnabled exercises the CGO binding.
//
// The real value depends on whether a password field happens to be focused, so
// this cannot assert a specific result. It does assert the probe is a stable
// pure read. Two calls with nothing between them must agree, which catches an
// uninitialized bridge returning garbage.
func TestIsSecureInputEnabled(t *testing.T) {
	darwin.InitializeLogger(zap.NewNop())

	first := darwin.IsSecureInputEnabled()

	for range 5 {
		if darwin.IsSecureInputEnabled() != first {
			t.Fatal("IsSecureInputEnabled() returned different values on consecutive calls")
		}
	}
}
