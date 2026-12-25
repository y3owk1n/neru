//go:build linux

package linux_test

import (
	"context"
	"image"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// unimplementedBackend matches no dispatch branch. Each method falls through
// to its stub.
const unimplementedBackend = "test-unimplemented-backend"

// Backend labels as platform.LinuxBackend.String() spells them.
const (
	x11Backend     = "x11"
	wlrootsBackend = "wayland-wlroots"
	kdeBackend     = "wayland-kde"
	cosmicBackend  = "wayland-cosmic"
	gnomeBackend   = "wayland-gnome"
)

// stubCall is a SystemAdapter method name and a call to it that keeps only the
// error.
type stubCall struct {
	name string
	call func(context.Context, *linux.SystemAdapter) error
}

func stubCalls() []stubCall {
	return []stubCall{
		{
			name: "FocusedApplicationPID",
			call: func(ctx context.Context, a *linux.SystemAdapter) error {
				_, err := a.FocusedApplicationPID(ctx)

				return err
			},
		},
		{
			name: "ScreenBounds",
			call: func(ctx context.Context, a *linux.SystemAdapter) error {
				_, err := a.ScreenBounds(ctx)

				return err
			},
		},
		{
			name: "ScreenScale",
			call: func(ctx context.Context, a *linux.SystemAdapter) error {
				_, err := a.ScreenScale(ctx, image.Rect(0, 0, 1, 1))

				return err
			},
		},
		{
			name: "Screens",
			call: func(ctx context.Context, a *linux.SystemAdapter) error {
				_, err := a.Screens(ctx)

				return err
			},
		},
		{
			name: "FocusedWindowBounds",
			call: func(ctx context.Context, a *linux.SystemAdapter) error {
				_, _, err := a.FocusedWindowBounds(ctx)

				return err
			},
		},
		{
			name: "CursorPosition",
			call: func(ctx context.Context, a *linux.SystemAdapter) error {
				_, err := a.CursorPosition(ctx)

				return err
			},
		},
	}
}

// TestSystemAdapter_UnimplementedBackend fails a case when
// its method gets implemented. Update the capability matrix then.
func TestSystemAdapter_UnimplementedBackend(t *testing.T) {
	adapter := linux.NewSystemAdapter(unimplementedBackend)
	ctx := context.Background()

	for _, testCase := range stubCalls() {
		t.Run(testCase.name, func(t *testing.T) {
			err := testCase.call(ctx, adapter)
			if err == nil {
				t.Fatalf(
					"%s on an unimplemented backend returned nil; callers cannot tell the "+
						"feature is missing and will act on a zero value",
					testCase.name,
				)
			}

			if !derrors.IsNotSupported(err) {
				t.Errorf(
					"%s returned %v (code %q), want CodeNotSupported so callers can degrade "+
						"via derrors.IsNotSupported",
					testCase.name, err, derrors.GetCode(err),
				)
			}
		})
	}
}

func TestSystemAdapter_ErrorNamesBackend(t *testing.T) {
	adapter := linux.NewSystemAdapter(unimplementedBackend)
	ctx := context.Background()

	for _, testCase := range stubCalls() {
		t.Run(testCase.name, func(t *testing.T) {
			err := testCase.call(ctx, adapter)
			if err == nil {
				t.Fatalf("%s returned nil, expected a NotSupported error", testCase.name)
			}

			if !strings.Contains(err.Error(), unimplementedBackend) {
				t.Errorf("%s error %q does not name the backend %q",
					testCase.name, err.Error(), unimplementedBackend)
			}
		})
	}
}

func TestSystemAdapter_CanceledContext(t *testing.T) {
	adapter := linux.NewSystemAdapter(unimplementedBackend)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for _, testCase := range stubCalls() {
		t.Run(testCase.name, func(t *testing.T) {
			// A panic fails the subtest. Some error must come back.
			err := testCase.call(ctx, adapter)
			if err == nil {
				t.Errorf("%s with a canceled context returned nil", testCase.name)
			}
		})
	}
}

func TestSystemAdapter_PlatformLabel(t *testing.T) {
	tests := []struct {
		backend string
		want    string
	}{
		{unimplementedBackend, "linux/" + unimplementedBackend},
		{x11Backend, "linux/" + x11Backend},
		{wlrootsBackend, "linux/" + wlrootsBackend},
		{"", "linux"},
	}

	for _, testCase := range tests {
		t.Run(testCase.want, func(t *testing.T) {
			got := linux.NewSystemAdapter(testCase.backend).PlatformLabel()
			if got != testCase.want {
				t.Errorf("PlatformLabel() with backend %q = %q, want %q",
					testCase.backend, got, testCase.want)
			}
		})
	}
}

func TestSystemAdapter_CapabilitySuffix(t *testing.T) {
	capabilities := linux.NewSystemAdapter(unimplementedBackend).Capabilities()

	want := "linux/" + unimplementedBackend
	if capabilities.Platform != want {
		t.Errorf("Capabilities().Platform = %q, want %q", capabilities.Platform, want)
	}

	// No detected backend reports the bare platform with no trailing separator.
	if got := linux.NewSystemAdapter("").Capabilities().Platform; got != "linux" {
		t.Errorf("Capabilities().Platform with no backend = %q, want %q", got, "linux")
	}
}

func TestSystemAdapter_NoHideCursor(t *testing.T) {
	if _, hides := any(linux.NewSystemAdapter(x11Backend)).(ports.SystemCursorHider); hides {
		t.Fatal("linux.SystemAdapter implements ports.SystemCursorHider, " +
			"but hide_cursor is declared macOS only")
	}
}

func TestSystemAdapter_CapabilitiesMatch(t *testing.T) {
	// Every backend name the dispatch sees, implemented or not.
	backends := []string{
		unimplementedBackend,
		"",
		x11Backend,
		wlrootsBackend,
		kdeBackend,
		cosmicBackend,
		gnomeBackend,
	}

	ctx := context.Background()

	for _, backend := range backends {
		name := backend
		if name == "" {
			name = "(undetected)"
		}

		t.Run(name, func(t *testing.T) {
			// On GNOME the process capability is the extension bridge's live
			// state. The bridge connects asynchronously, so a probe and a call
			// can disagree when the extension is running.
			if backend == gnomeBackend {
				skipWhenGNOMEExtensionIsLive(t)
			}

			adapter := linux.NewSystemAdapter(backend)
			capabilities := adapter.Capabilities()

			checks := []struct {
				key      string
				declared func() bool
				call     func() error
			}{
				{
					key:      "process",
					declared: func() bool { return capabilities.Process.Supported() },
					call: func() error {
						_, err := adapter.FocusedApplicationPID(ctx)

						return err
					},
				},
				{
					key:      "screen",
					declared: func() bool { return capabilities.Screen.Supported() },
					call: func() error {
						_, err := adapter.ScreenBounds(ctx)

						return err
					},
				},
				{
					key:      "cursor",
					declared: func() bool { return capabilities.Cursor.Supported() },
					call: func() error {
						_, err := adapter.CursorPosition(ctx)

						return err
					},
				},
			}

			for _, check := range checks {
				err := check.call()
				notSupported := derrors.IsNotSupported(err)

				switch {
				case check.declared() && notSupported:
					t.Errorf(
						"backend %q declares %q supported but the adapter returned "+
							"CodeNotSupported: %v",
						backend, check.key, err,
					)

				case !check.declared() && err == nil:
					// A stub that returns nil breaks caller fallback. It may report
					// CodeNotSupported or a live runtime failure, never nil.
					t.Errorf(
						"backend %q declares %q stubbed but the adapter succeeded; "+
							"a stub must return an error rather than a zero value with nil",
						backend, check.key,
					)
				}
			}
		})
	}
}

func TestSystemAdapter_DowngradedExplained(t *testing.T) {
	capabilities := linux.NewSystemAdapter(unimplementedBackend).Capabilities()

	downgraded := []struct {
		key  string
		read func() (string, bool)
	}{
		{"process", func() (string, bool) {
			return capabilities.Process.Detail, capabilities.Process.Supported()
		}},
		{"screen", func() (string, bool) {
			return capabilities.Screen.Detail, capabilities.Screen.Supported()
		}},
		{"cursor", func() (string, bool) {
			return capabilities.Cursor.Detail, capabilities.Cursor.Supported()
		}},
		{"scroll", func() (string, bool) {
			return capabilities.Scroll.Detail, capabilities.Scroll.Supported()
		}},
		{"mouse_buttons", func() (string, bool) {
			return capabilities.MouseButtons.Detail, capabilities.MouseButtons.Supported()
		}},
	}

	for _, entry := range downgraded {
		detail, supported := entry.read()

		if supported {
			t.Errorf("capability %q is reported supported on an unimplemented backend", entry.key)

			continue
		}

		if detail == "" {
			t.Errorf("capability %q was downgraded with no explanation", entry.key)

			continue
		}

		// The detail must mention the backend or the missing prerequisite.
		if !strings.Contains(detail, unimplementedBackend) &&
			!strings.Contains(detail, "CGO") {
			t.Errorf(
				"capability %q detail %q neither names the backend nor the missing "+
					"prerequisite, so it is not actionable",
				entry.key, detail,
			)
		}
	}
}

func TestSystemAdapter_NoGeometrySource(t *testing.T) {
	// An inherited compositor socket from another session must not count.
	for _, name := range []string{"NIRI_SOCKET", "SWAYSOCK", "HYPRLAND_INSTANCE_SIGNATURE"} {
		t.Setenv(name, "")
	}

	adapter := linux.NewSystemAdapter(wlrootsBackend)

	_, found, err := adapter.FocusedWindowBounds(context.Background())
	if found {
		t.Fatal("FocusedWindowBounds reported a window with no compositor to ask")
	}

	if !derrors.IsNotSupported(err) {
		t.Fatalf("FocusedWindowBounds error = %v (code %q), want CodeNotSupported so "+
			"callers can tell a missing source from an unfocused desktop",
			err, derrors.GetCode(err))
	}

	if !strings.Contains(err.Error(), wlrootsBackend) {
		t.Errorf("error %q does not name the backend %q", err.Error(), wlrootsBackend)
	}
}

// TestSystemAdapter_NoBridgeOffKDE is the other half of #1430.
func TestSystemAdapter_NoBridgeOffKDE(t *testing.T) {
	for _, backend := range []string{x11Backend, wlrootsBackend, cosmicBackend, gnomeBackend, unimplementedBackend} {
		t.Run(backend, func(t *testing.T) {
			runtimeDir := t.TempDir()
			t.Setenv("XDG_RUNTIME_DIR", runtimeDir)

			linux.NewSystemAdapter(backend)

			entries, readErr := os.ReadDir(runtimeDir)
			if readErr != nil {
				t.Fatalf("ReadDir(%s) error = %v", runtimeDir, readErr)
			}

			for _, entry := range entries {
				t.Errorf(
					"building the %s adapter wrote %s into XDG_RUNTIME_DIR; no compositor "+
						"bridge may start on a backend that did not identify it",
					backend, entry.Name(),
				)
			}
		})
	}
}

func TestSystemAdapter_MoveCursorToPoint(t *testing.T) {
	adapter := linux.NewSystemAdapter(unimplementedBackend)

	err := adapter.MoveCursorToPoint(context.Background(), image.Point{X: 10, Y: 10}, true)
	if err == nil {
		t.Fatal("MoveCursorToPoint on an unimplemented backend returned nil")
	}

	if !derrors.IsNotSupported(err) {
		t.Errorf("MoveCursorToPoint returned %v (code %q), want CodeNotSupported",
			err, derrors.GetCode(err))
	}
}

func TestSystemAdapter_MoveCursorInstantly(t *testing.T) {
	adapter := linux.NewSystemAdapter(unimplementedBackend)

	err := adapter.MoveCursorInstantly(context.Background(), image.Point{X: 10, Y: 10})
	if err == nil {
		t.Fatal("MoveCursorInstantly on an unimplemented backend returned nil")
	}

	if !derrors.IsNotSupported(err) {
		t.Errorf("MoveCursorInstantly returned %v (code %q), want CodeNotSupported",
			err, derrors.GetCode(err))
	}
}

func TestSystemAdapter_FocusedPIDOnGNOME(t *testing.T) {
	skipWhenGNOMEExtensionIsLive(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	adapter := linux.NewSystemAdapter(gnomeBackend)

	_, err := adapter.FocusedApplicationPID(context.Background())
	if !derrors.IsNotSupported(err) {
		t.Fatalf("FocusedApplicationPID() error = %v, want CodeNotSupported", err)
	}

	if !strings.Contains(err.Error(), "GNOME Shell extension") {
		t.Fatalf("FocusedApplicationPID() error = %q, want it to name the extension", err.Error())
	}

	if strings.Contains(err.Error(), "focused window") {
		t.Fatalf(
			"FocusedApplicationPID() error = %q, must not promise an answer once a window is focused",
			err.Error(),
		)
	}
}

func TestSystemAdapter_AppWatcherGNOME(t *testing.T) {
	skipWhenGNOMEExtensionIsLive(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	capabilities := linux.NewSystemAdapter(gnomeBackend).Capabilities()

	if capabilities.AppWatcher.Status != ports.FeatureStatusStub {
		t.Fatalf(
			"AppWatcher.Status = %q, want %q",
			capabilities.AppWatcher.Status,
			ports.FeatureStatusStub,
		)
	}

	if !strings.Contains(capabilities.AppWatcher.Detail, "GNOME Shell extension") {
		t.Fatalf(
			"AppWatcher.Detail = %q, want it to name the extension",
			capabilities.AppWatcher.Detail,
		)
	}
}

// gnomeExtensionProbeTimeout bounds the session bus check for the Neru GNOME
// Shell extension. No answer in time counts as no extension.
const gnomeExtensionProbeTimeout = 2 * time.Second

// skipWhenGNOMEExtensionIsLive skips a test that assumes no Neru GNOME Shell
// extension when the extension is running. The bridge is process wide and
// queries the real session bus. A test can't fake it.
func skipWhenGNOMEExtensionIsLive(t *testing.T) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), gnomeExtensionProbeTimeout)
	defer cancel()

	conn, err := linux.ConnectSessionBus(ctx)
	if err != nil {
		return
	}

	defer func() { _ = conn.Close() }()

	var hasOwner bool

	err = conn.BusObject().
		CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, "org.neru.Shell").
		Store(&hasOwner)
	if err == nil && hasOwner {
		t.Skip("the Neru GNOME Shell extension is running in this session")
	}
}
