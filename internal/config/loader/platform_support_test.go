package loader_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
	"github.com/y3owk1n/neru/v2/internal/domain/parity"
)

// inertConfigTOML has a block, an option value and an action that only some
// platforms act on. What is inert depends on the host.
const inertConfigTOML = `
[smooth_scroll]
enabled = true
steps = 12

[hints]
strategy = "vision"

[hotkeys]
"Ctrl+Shift+H" = "action hide_cursor"
`

// Load-time half of ADR 0013.
func TestLoadWithValidation_InertWords(t *testing.T) {
	result, logs := loadWithObservedLogger(t, inertConfigTOML, "")

	if result.ValidationError != nil {
		t.Fatalf("an inert word was refused: %v", result.ValidationError)
	}

	platform, known := parity.Current()
	if !known {
		if len(result.Inert) > 0 {
			t.Errorf("result.Inert = %v on a platform with no column at all", result.Inert.Names())
		}

		return
	}

	want := config.InertWords(config.Written{
		Options: map[string]string{
			"smooth_scroll.enabled": "true",
			"smooth_scroll.steps":   "",
			"hints.strategy":        "vision",
		},
		Steps: []string{"action hide_cursor"},
	}, platform)

	if !slices.Equal(result.Inert.Names(), want.Names()) {
		t.Errorf(
			"the load reported %v as inert on %s, want %v; the load and the "+
				"declaration have to answer this the same way",
			result.Inert.Names(), platform, want.Names(),
		)
	}

	// A warning doesn't undo the settings.
	if !result.Config.SmoothScroll.Enabled {
		t.Error("smooth_scroll.enabled was cleared, want it left as written")
	}

	if len(want) == 0 {
		if logged := countLogged(logs, "do nothing on "); logged != 0 {
			t.Errorf("nothing is inert on %s, but the warning was logged %d times",
				platform, logged)
		}

		return
	}

	// Logged once, however many words it names.
	logged := countLogged(logs, "in this configuration")
	if logged != 1 {
		t.Errorf("the platform-support warning was logged %d times, want exactly 1", logged)
	}

	if !slices.ContainsFunc(result.Warnings, func(warning string) bool {
		return strings.Contains(warning, string(platform))
	}) {
		t.Errorf(
			"result.Warnings = %q, want one naming %s so `neru config validate` prints it",
			result.Warnings, platform,
		)
	}
}

func TestLoadWithValidation_InertUnwritten(t *testing.T) {
	result, _ := loadWithObservedLogger(t, "[grid]\nenabled = true\n", "")

	if len(result.Inert) > 0 {
		t.Errorf(
			"a configuration writing only grid.enabled reported %v as inert; "+
				"only what somebody wrote is judged",
			result.Inert.Names(),
		)
	}
}

func TestLoadWithValidation_InertOverrideFile(t *testing.T) {
	result, _ := loadWithObservedLogger(t,
		"[grid]\nenabled = true\n",
		"[smooth_scroll]\nenabled = true\n",
	)

	platform, known := parity.Current()
	if !known {
		return
	}

	want := config.InertWords(
		config.Written{Options: map[string]string{"smooth_scroll.enabled": "true"}},
		platform,
	)

	if !slices.Equal(result.Inert.Names(), want.Names()) {
		t.Errorf(
			"an override writing smooth_scroll.enabled reported %v on %s, want %v",
			result.Inert.Names(), platform, want.Names(),
		)
	}
}

func TestLoadWithValidation_InertRefusedFile(t *testing.T) {
	result, _ := loadWithObservedLogger(t, `
[smooth_scroll]
enabled = true

[hints]
hint_characters = ""
`, "")

	if result.ValidationError == nil {
		t.Fatal("an empty hints.hint_characters was accepted; this test needs a refused file")
	}

	if len(result.Inert) > 0 {
		t.Errorf(
			"a refused file still reported %v as inert; the configuration now "+
				"running is the defaults",
			result.Inert.Names(),
		)
	}
}

// passthroughConfigTOML turns on modifier passthrough and both options that
// depend on it, the full set the X11 backend can't honor.
const passthroughConfigTOML = `
[general]
passthrough_unbounded_keys = true
should_exit_after_passthrough = true
passthrough_unbounded_keys_blacklist = ["Ctrl+C"]
`

// passthroughOptions are the expected words, in declaration order.
var passthroughOptions = []string{
	"general.passthrough_unbounded_keys",
	"general.passthrough_unbounded_keys_blacklist",
	"general.should_exit_after_passthrough",
}

// onX11 wires the X11 limit onto the loader as main.go does on X11. Faked so
// the test runs on any machine (#1613).
func onX11(svc *loader.Service) *loader.Service {
	return svc.WithBackendInert(config.X11InertWords)
}

// Load-time half of #1613.
func TestLoadWithValidation_PassthroughX11(t *testing.T) {
	result, logs := loadWithObservedLogger(t, passthroughConfigTOML, "", onX11)

	if result.ValidationError != nil {
		t.Fatalf("passthrough on X11 was refused: %v", result.ValidationError)
	}

	for _, want := range passthroughOptions {
		if !slices.Contains(result.Inert.Names(), want) {
			t.Errorf("result.Inert = %v, want it to carry %s for `neru doctor`",
				result.Inert.Names(), want)
		}
	}

	var about []string

	for _, warning := range result.Warnings {
		if strings.Contains(warning, "passthrough_unbounded_keys") {
			about = append(about, warning)
		}
	}

	if len(about) != 1 {
		t.Fatalf("got %d warnings about passthrough, want exactly 1: %q", len(about), about)
	}

	for _, want := range append(
		[]string{"3 settings", "X11", "XGrabKeyboard", "the daemon runs"},
		passthroughOptions...,
	) {
		if !strings.Contains(about[0], want) {
			t.Errorf("the warning %q does not mention %q", about[0], want)
		}
	}

	if logged := countLogged(logs, "XGrabKeyboard"); logged != 1 {
		t.Errorf("the X11 passthrough warning was logged %d times, want exactly 1", logged)
	}

	// The option stays as written for a later load under Wayland.
	if !result.Config.General.PassthroughUnboundedKeys {
		t.Error("passthrough_unbounded_keys was cleared, want it left as written")
	}
}

func TestLoadWithValidation_PassthroughOffX11(t *testing.T) {
	result, logs := loadWithObservedLogger(t, passthroughConfigTOML, "")

	for _, name := range passthroughOptions {
		if slices.Contains(result.Inert.Names(), name) {
			t.Errorf("result.Inert = %v names %s off X11, where the option works",
				result.Inert.Names(), name)
		}
	}

	for _, warning := range result.Warnings {
		if strings.Contains(warning, "passthrough_unbounded_keys") {
			t.Errorf("result.Warnings carries %q off X11, want nothing about passthrough", warning)
		}
	}

	if logged := countLogged(logs, "XGrabKeyboard"); logged != 0 {
		t.Errorf("the X11 passthrough warning was logged %d times off X11, want 0", logged)
	}
}
