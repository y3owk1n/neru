package loader

import (
	"slices"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain/parity"
)

// Words the fixtures share.
const (
	screenShareHide  = "general.hide_overlay_in_screen_share"
	hideCursorStep   = "action hide_cursor"
	leftClickStep    = "action left_click"
	visionStrategy   = "vision"
	hideCursorAction = "hide_cursor"
)

// Load-time half of ADR 0013.
func TestWarnInertWords_SaysItOnce(t *testing.T) {
	t.Parallel()

	warnings := &config.Warnings{}

	written := config.Written{
		Options: map[string]string{screenShareHide: "true"},
		Steps:   []string{hideCursorStep},
	}

	inert := warnInertWords(warnings, written, parity.Linux)

	if got := inert.Names(); !slices.Equal(got, []string{screenShareHide, hideCursorAction}) {
		t.Fatalf(
			"warnInertWords found %v, want [general.hide_overlay_in_screen_share hide_cursor]",
			got,
		)
	}

	messages := warnings.Messages()
	if len(messages) != 1 {
		t.Fatalf("warnInertWords recorded %d warnings, want exactly 1: %q", len(messages), messages)
	}

	for _, want := range []string{
		"2 settings",
		"do nothing on linux",
		screenShareHide,
		hideCursorAction,
		"neru doctor",
	} {
		if !strings.Contains(messages[0], want) {
			t.Errorf("the warning %q does not mention %q", messages[0], want)
		}
	}
}

func TestListInert_Truncates(t *testing.T) {
	t.Parallel()

	many := make(parity.Declaration, 0, listedInertWords+3)

	for index := range listedInertWords + 3 {
		many = append(many, parity.Word{
			Kind: parity.KindOption,
			Name: strings.Repeat("a", index+1),
		})
	}

	listed := listInert(many)
	if !strings.HasSuffix(listed, "and 3 more") {
		t.Errorf("listInert(...) = %q, want it to stop at %d and count the rest",
			listed, listedInertWords)
	}

	if got := strings.Count(listed, ", ") + 1; got != listedInertWords {
		t.Errorf("listInert(...) named %d entries before counting, want %d",
			got, listedInertWords)
	}
}

func TestWrittenConfiguration(t *testing.T) {
	t.Parallel()

	raw := map[string]any{
		"smooth_scroll": map[string]any{"enabled": true, "steps": int64(12)},
		"hints":         map[string]any{"strategy": visionStrategy},
		"hotkeys":       map[string]any{"Ctrl+Shift+H": hideCursorStep},
		"macros":        map[string]any{"twice": []any{leftClickStep, leftClickStep}},
	}

	written := writtenConfiguration(raw, "")

	for path, want := range map[string]string{
		"smooth_scroll.enabled": "",
		"smooth_scroll.steps":   "",
		"hints.strategy":        visionStrategy,
	} {
		got, wrote := written.Options[path]
		if !wrote {
			t.Errorf("written.Options has no %q", path)

			continue
		}

		if got != want {
			t.Errorf("written.Options[%q] = %q, want %q", path, got, want)
		}
	}

	for _, want := range []string{hideCursorStep, leftClickStep, visionStrategy} {
		if !slices.Contains(written.Steps, want) {
			t.Errorf("written.Steps = %q, want it to contain %q", written.Steps, want)
		}
	}
}
