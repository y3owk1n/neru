package config_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/domain/parity"
)

// Words the fixtures share.
const (
	screenShareHide     = "general.hide_overlay_in_screen_share"
	hintsStrategy       = "hints.strategy"
	hideCursorStep      = "action hide_cursor"
	hideCursorAction    = "hide_cursor"
	visionStrategy      = "vision"
	visionMinConfidence = "hints.vision.minimum_confidence"
	trueValue           = "true"
)

// TestPlatformSupport_NarrowColumns lists the narrow columns
// from ADR 0013.
func TestPlatformSupport_NarrowColumns(t *testing.T) {
	t.Parallel()

	declaration := config.PlatformSupport()

	tests := []struct {
		name  string
		path  string
		value string
		want  parity.Platforms
	}{
		{
			"hiding the overlay from a screen share has no X11 or Wayland counterpart",
			screenShareHide, "",
			parity.Platforms{parity.Darwin, parity.Windows},
		},
		{
			"Windows.Media.Ocr reports no confidence, so the floor is inert there",
			visionMinConfidence, "",
			parity.Platforms{parity.Darwin, parity.Linux},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			word, found := declaration.Lookup(parity.KindOption, test.path, test.value)
			if !found {
				t.Fatalf("no declaration for option %q with value %q", test.path, test.value)
			}

			if !slices.Equal(word.Platforms, test.want) {
				t.Errorf("%q is declared on %v, want %v", test.path, word.Platforms, test.want)
			}

			if word.Note == "" {
				t.Errorf("%q carries a narrow column with no note saying why", test.path)
			}
		})
	}

	// HidesFromScreenShare gates toggle-screen-share, its state, event and the
	// on_screen_share_hide hook. It must read the column above.
	for _, platform := range parity.AllPlatforms {
		want := slices.Contains(parity.Platforms{parity.Darwin, parity.Windows}, platform)
		if got := config.HidesFromScreenShare(platform); got != want {
			t.Errorf("HidesFromScreenShare(%s) = %t, want %t", platform, got, want)
		}
	}
}

func TestPlatformSupport_ValueOptions(t *testing.T) {
	t.Parallel()

	word, found := config.PlatformSupport().Lookup(parity.KindOption, hintsStrategy, "")
	if !found {
		t.Fatal("hints.strategy itself is not declared")
	}

	if !word.Platforms.Everywhere() {
		t.Errorf("hints.strategy is declared as %v; the option is written everywhere, "+
			"and only its vision value is not", word.Platforms)
	}
}

// TestX11InertWords_Passthrough is for #1613
// (X11 can't honor passthrough).
func TestX11InertWords_Passthrough(t *testing.T) {
	t.Parallel()

	const (
		passthrough = "general.passthrough_unbounded_keys"
		blacklist   = "general.passthrough_unbounded_keys_blacklist"
		exitAfter   = "general.should_exit_after_passthrough"
	)

	tests := []struct {
		name    string
		on      bool
		written map[string]string
		want    []string
	}{
		{
			name:    "passthrough written off is not a promise X11 fails to keep",
			on:      false,
			written: map[string]string{passthrough: "", blacklist: ""},
			want:    nil,
		},
		{
			name:    "passthrough on is reported with the dependents that were written",
			on:      true,
			written: map[string]string{passthrough: "", blacklist: "", exitAfter: ""},
			want:    []string{passthrough, blacklist, exitAfter},
		},
		{
			name:    "a dependent nobody wrote is not reported",
			on:      true,
			written: map[string]string{passthrough: ""},
			want:    []string{passthrough},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := config.DefaultConfig()
			cfg.General.PassthroughUnboundedKeys = test.on

			got := config.X11InertWords(cfg, config.Written{Options: test.written})
			if names := got.Names(); !slices.Equal(names, test.want) {
				t.Errorf(
					"X11InertWords(on=%t, %v) = %v, want %v",
					test.on,
					test.written,
					names,
					test.want,
				)
			}

			for _, word := range got {
				if !strings.Contains(word.Note, "X11") {
					t.Errorf(
						"%s carries the note %q, want it to name the X11 backend",
						word.Name,
						word.Note,
					)
				}
			}
		})
	}
}

func TestInertWords_Options(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		written map[string]string
		target  parity.Platform
		want    []string
	}{
		{
			name:    "an option nobody wrote is not reported",
			written: map[string]string{"grid.enabled": trueValue},
			target:  parity.Linux,
			want:    nil,
		},
		{
			name:    "an option written where it is inert is reported",
			written: map[string]string{screenShareHide: trueValue},
			target:  parity.Linux,
			want:    []string{screenShareHide},
		},
		{
			name:    "the same option is not reported where it works",
			written: map[string]string{screenShareHide: trueValue},
			target:  parity.Darwin,
			want:    nil,
		},
		{
			name:    "the vision strategy is silent now that every platform has an engine",
			written: map[string]string{hintsStrategy: visionStrategy},
			target:  parity.Windows,
			want:    nil,
		},
		{
			name:    "a floor the Windows engine cannot honor is reported there",
			written: map[string]string{visionMinConfidence: "0.5"},
			target:  parity.Windows,
			want:    []string{visionMinConfidence},
		},
		{
			name:    "an option inert only on Windows is silent on Linux",
			written: map[string]string{visionMinConfidence: "0.5"},
			target:  parity.Linux,
			want:    nil,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := config.InertWords(config.Written{Options: test.written}, test.target).Names()
			if !slices.Equal(got, test.want) {
				t.Errorf("InertWords(%v) = %v, want %v", test.written, got, test.want)
			}
		})
	}
}

func TestInertWords_Steps(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		steps  []string
		target parity.Platform
		want   []string
	}{
		{
			name:   "an action that works everywhere is not reported",
			steps:  []string{"action left_click"},
			target: parity.Linux,
			want:   nil,
		},
		{
			name:   "a darwin-only action is reported where it does nothing",
			steps:  []string{hideCursorStep},
			target: parity.Linux,
			want:   []string{hideCursorAction},
		},
		{
			name:   "the same action is not reported on darwin",
			steps:  []string{hideCursorStep},
			target: parity.Darwin,
			want:   nil,
		},
		{
			name:   "an action written twice is reported once",
			steps:  []string{hideCursorStep, hideCursorStep},
			target: parity.Linux,
			want:   []string{hideCursorAction},
		},
		{
			name:   "horizontal scroll is silent now that Windows injects both axes",
			steps:  []string{"action scroll_right"},
			target: parity.Windows,
			want:   nil,
		},
		{
			name:   "the vision flags are silent now that every platform has an engine",
			steps:  []string{"hints --strategy=vision --split-word"},
			target: parity.Windows,
			want:   nil,
		},
		{
			name:   "a mode command with no narrow flag is silent",
			steps:  []string{"hints --toggle"},
			target: parity.Windows,
			want:   nil,
		},
		{
			name:   "a step that is not a command at all is silent",
			steps:  []string{"exec notify-send nothing", ""},
			target: parity.Linux,
			want:   nil,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := config.InertWords(config.Written{Steps: test.steps}, test.target).Names()
			if !slices.Equal(got, test.want) {
				t.Errorf("InertWords(%v) = %v, want %v", test.steps, got, test.want)
			}
		})
	}
}

// TestInertWords_ShippedBindings skips Windows. scroll_left and scroll_right
// inject nothing there (a Known Gaps entry).
func TestInertWords_ShippedBindings(t *testing.T) {
	t.Parallel()

	defaults := config.DefaultConfig()

	// The launcher table is empty on Linux, so read every default table.
	tables := []map[string]config.StringOrStringArray{
		defaults.Hints.Hotkeys,
		defaults.Grid.Hotkeys,
		defaults.RecursiveGrid.Hotkeys,
		defaults.Scroll.Hotkeys,
		defaults.Bisect.Hotkeys,
		defaults.Vim.Hotkeys,
		defaults.MonitorSelect.Hotkeys,
	}

	var steps []string

	for _, actions := range defaults.Hotkeys.Bindings {
		steps = append(steps, actions...)
	}

	for _, table := range tables {
		for _, actions := range table {
			steps = append(steps, actions...)
		}
	}

	if len(steps) == 0 {
		t.Fatal("the defaults bind nothing, so this check would pass vacuously")
	}

	for _, target := range []parity.Platform{parity.Darwin, parity.Linux} {
		found := config.InertWords(config.Written{Steps: steps}, target).Names()
		if len(found) > 0 {
			t.Errorf(
				"the default bindings write %v, which does nothing on %s; "+
					"either the default is wrong or the word's column is",
				found, target,
			)
		}
	}
}
