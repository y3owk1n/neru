package platform_test

import (
	"context"
	"runtime"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/parity"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// systemCapabilityProbe pairs a capability with a cheap read-only call into
// the same subsystem, to check the declared status against real behavior.
// Capabilities with only side-effecting entry points (cursor moves, overlays,
// key injection) are left out. TestCapabilities_ProbeCoverage
// lists which.
type systemCapabilityProbe struct {
	key   ports.CapabilityKey
	read  func(ports.PlatformCapabilities) ports.FeatureCapability
	probe func(context.Context, ports.SystemPort) error
}

func systemCapabilityProbes() []systemCapabilityProbe {
	return []systemCapabilityProbe{
		{
			key:  ports.CapabilityProcess,
			read: func(c ports.PlatformCapabilities) ports.FeatureCapability { return c.Process },
			probe: func(ctx context.Context, port ports.SystemPort) error {
				_, err := port.FocusedApplicationPID(ctx)

				return err
			},
		},
		{
			key:  ports.CapabilityScreen,
			read: func(c ports.PlatformCapabilities) ports.FeatureCapability { return c.Screen },
			probe: func(ctx context.Context, port ports.SystemPort) error {
				_, err := port.ScreenBounds(ctx)

				return err
			},
		},
		{
			key:  ports.CapabilityCursor,
			read: func(c ports.PlatformCapabilities) ports.FeatureCapability { return c.Cursor },
			probe: func(ctx context.Context, port ports.SystemPort) error {
				_, err := port.CursorPosition(ctx)

				return err
			},
		},
	}
}

// newSystemPort builds the platform's real SystemPort. On Linux with no
// display server (headless CI, containers, SSH) it skips on CodeNotSupported.
// Any other error fails.
func newSystemPort(t *testing.T) ports.SystemPort {
	t.Helper()

	systemPort, err := platform.NewSystemPort()
	if err == nil {
		return systemPort
	}

	if derrors.IsNotSupported(err) {
		t.Skipf("no usable %s display backend in this environment: %v", runtime.GOOS, err)
	}

	t.Fatalf("NewSystemPort() error = %v, want nil", err)

	return nil
}

func TestCapabilities_StatusMatchesAdapter(t *testing.T) {
	systemPort := newSystemPort(t)
	capabilities := systemPort.Capabilities()
	ctx := context.Background()

	for _, probe := range systemCapabilityProbes() {
		t.Run(string(probe.key), func(t *testing.T) {
			declared := probe.read(capabilities)
			err := probe.probe(ctx, systemPort)
			notSupported := derrors.IsNotSupported(err)

			switch declared.Status {
			case ports.FeatureStatusSupported, ports.FeatureStatusHeadless:
				if notSupported {
					t.Errorf(
						"capability %q is declared %q on %s but its adapter returned "+
							"CodeNotSupported: %v",
						probe.key, declared.Status, runtime.GOOS, err,
					)
				}

			case ports.FeatureStatusStub:
				if !notSupported {
					t.Errorf(
						"capability %q is declared %q on %s but its adapter did not return "+
							"CodeNotSupported (got %v); a stub must report NotSupported explicitly "+
							"rather than silently succeeding",
						probe.key, declared.Status, runtime.GOOS, err,
					)
				}

			default:
				t.Errorf("capability %q has unknown status %q", probe.key, declared.Status)
			}
		})
	}
}

func TestCapabilities_DowngradedExplained(t *testing.T) {
	live := newSystemPort(t).Capabilities()

	staticPresets := map[string]ports.PlatformCapabilities{
		"darwin":  ports.DarwinCapabilities(),
		"linux":   ports.LinuxCapabilities(),
		"windows": ports.WindowsCapabilities(),
	}

	preset, known := staticPresets[runtime.GOOS]
	if !known {
		t.Skipf("no static preset registered for %s", runtime.GOOS)
	}

	declared := make(map[ports.CapabilityKey]ports.FeatureCapability)
	for _, entry := range preset.Entries() {
		declared[entry.Key] = entry.FeatureCapability
	}

	for _, entry := range live.Entries() {
		if entry.Status != ports.FeatureStatusStub {
			continue
		}

		if declared[entry.Key].Status != ports.FeatureStatusSupported {
			// Statically stubbed. Its detail is already the static description.
			continue
		}

		// Downgraded at runtime. The detail must differ from the static one,
		// which describes a working feature.
		if entry.Detail == declared[entry.Key].Detail {
			t.Errorf(
				"capability %q was downgraded to stub at runtime but still carries the "+
					"static supported-description %q; it should explain the downgrade",
				entry.Key, entry.Detail,
			)
		}

		if entry.Detail == "" {
			t.Errorf("capability %q was downgraded to stub with no explanation", entry.Key)
		}
	}
}

func TestCapabilities_PlatformLabel(t *testing.T) {
	platform := newSystemPort(t).Capabilities().Platform

	if platform == runtime.GOOS {
		return
	}

	prefix := runtime.GOOS + "/"
	if !strings.HasPrefix(platform, prefix) {
		t.Errorf("Capabilities().Platform = %q, want %q or %q<backend>",
			platform, runtime.GOOS, prefix)

		return
	}

	if strings.TrimPrefix(platform, prefix) == "" {
		t.Errorf("Capabilities().Platform = %q has an empty backend suffix", platform)
	}
}

func TestCapabilities_StatusAndDetail(t *testing.T) {
	entries := newSystemPort(t).Capabilities().Entries()

	if len(entries) == 0 {
		t.Fatal("Capabilities().Entries() is empty")
	}

	validStatuses := map[ports.FeatureStatus]bool{
		ports.FeatureStatusSupported: true,
		ports.FeatureStatusHeadless:  true,
		ports.FeatureStatusStub:      true,
	}

	for _, entry := range entries {
		if !validStatuses[entry.Status] {
			t.Errorf("capability %q has status %q, which is not one of supported/headless/stub",
				entry.Key, entry.Status)
		}

		if entry.Detail == "" {
			t.Errorf("capability %q has no detail; `neru doctor` would print it unexplained",
				entry.Key)
		}

		if entry.Key == "" {
			t.Errorf("capability with field %q has an empty wire key", entry.Field)
		}
	}
}

// TestCapabilities_ProbeCoverage fails for a new capability until it
// gets a probe or an exclusion with a reason.
func TestCapabilities_ProbeCoverage(t *testing.T) {
	// No read-only entry point on SystemPort. Their subsystem tests check
	// these.
	uncovered := map[ports.CapabilityKey]string{
		ports.CapabilityScroll:        "injects a real scroll into the focused app",
		ports.CapabilityMouseButtons:  "injects a real click into the focused app",
		ports.CapabilityAccessibility: "needs an AX client fixture; covered by internal/adapter/accessibility",
		ports.CapabilityOverlay:       "needs a live overlay manager; covered by internal/adapter/overlay",
		ports.CapabilityNotifications: "only entry point displays UI to the user",
		ports.CapabilityGlobalHotkeys: "registration mutates global OS state",
		ports.CapabilityKeyboardEventTap: "installing a tap mutates global OS state; " +
			"covered by internal/adapter/eventtap",
		ports.CapabilityAppWatcher:        "requires a focus change to observe",
		ports.CapabilityDarkModeDetection: "IsDarkMode returns no error, so NotSupported is unobservable",
		ports.CapabilityVision:            "a probe would trigger a screen-capture permission prompt",
		ports.CapabilityKeyFeed:           "injects real keystrokes into the focused app",
		ports.CapabilitySystray:           "needs a live run loop and adds a tray icon",
		ports.CapabilityClipboard:         "a probe would overwrite the user's clipboard",
	}

	covered := make(map[ports.CapabilityKey]bool)
	for _, probe := range systemCapabilityProbes() {
		covered[probe.key] = true
	}

	for _, entry := range newSystemPort(t).Capabilities().Entries() {
		reason, excused := uncovered[entry.Key]

		switch {
		case covered[entry.Key] && excused:
			t.Errorf(
				"capability %q is both probed and listed as uncovered; remove it from the exclusions",
				entry.Key,
			)

		case !covered[entry.Key] && !excused:
			t.Errorf(
				"capability %q is neither probed by TestCapabilities_StatusMatchesAdapter "+
					"nor listed in the documented exclusions. Add a side-effect-free probe, or add it to "+
					"`uncovered` with the reason it cannot have one.",
				entry.Key,
			)

		case excused && reason == "":
			t.Errorf("capability %q is excluded from probing with no stated reason", entry.Key)
		}
	}

	// No stale names here, or a renamed capability silently goes unprobed.
	known := make(map[ports.CapabilityKey]bool)
	for _, entry := range newSystemPort(t).Capabilities().Entries() {
		known[entry.Key] = true
	}

	for key := range uncovered {
		if !known[key] {
			t.Errorf("exclusion list names %q, which is not a registered capability", key)
		}
	}
}

func TestNewSystemPort_HideCursor(t *testing.T) {
	current, declared := parity.Current()
	if !declared {
		t.Skipf("no platform column for %s", runtime.GOOS)
	}

	word, found := action.PlatformSupport().
		Lookup(parity.KindAction, string(action.NameHideCursor), "")
	if !found {
		t.Fatal("hide_cursor has no platform declaration")
	}

	_, hides := newSystemPort(t).(ports.SystemCursorHider)

	if want := word.Platforms.Supports(current); hides != want {
		t.Fatalf("system port on %s implements ports.SystemCursorHider = %t, want %t "+
			"to match the hide_cursor platform column", current, hides, want)
	}
}
