package config_test

import (
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
)

// Fields the warnings must name.
const (
	fieldCharacters = "grid.characters"
	fieldRowLabels  = "grid.row_labels"
	fieldColLabels  = "grid.col_labels"
)

// validateGridWithWarnings runs the ladder with no written config and returns
// the warnings. Fails the test if the config is refused. See ADR 0002.
func validateGridWithWarnings(t *testing.T, cfg *config.Config) []string {
	t.Helper()

	return validateGridAgainstWritten(t, cfg, config.WrittenConfig{})
}

// validateGridAgainstWritten runs the ladder against the written config, as a
// load does ([config.LoadResult.Written]).
func validateGridAgainstWritten(
	t *testing.T,
	cfg *config.Config,
	written config.WrittenConfig,
) []string {
	t.Helper()

	warnings := &config.Warnings{}

	err := cfg.ValidateWithWarnings(warnings, written)
	if err != nil {
		t.Fatalf("ValidateWithWarnings() refused a configuration that loads: %v", err)
	}

	return warnings.Messages()
}

// gridLabelsAsLoaded returns the derived config and the written one for these
// values. Only the written copy keeps an empty label meaning "infer". Column
// labels stay empty as the control.
func gridLabelsAsLoaded(characters, rowLabels string) (*config.Config, *config.Config) {
	written := config.DefaultConfigForDecoding()
	written.Grid.Characters = characters
	written.Grid.RowLabels = rowLabels

	running := config.DefaultConfigForDecoding()
	running.Grid.Characters = characters
	running.Grid.RowLabels = rowLabels
	running.ResolveDerived()

	return running, written
}

// warningsMentioning returns the warnings that name field.
func warningsMentioning(warnings []string, field string) []string {
	var found []string

	for _, warning := range warnings {
		if strings.Contains(warning, field) {
			found = append(found, warning)
		}
	}

	return found
}

func TestConfigValidateGrid_ResolvedLabels(t *testing.T) {
	cfg := config.DefaultConfig()

	if cfg.Grid.RowLabels == "" || cfg.Grid.ColLabels == "" {
		t.Fatalf("DefaultConfig() left labels unresolved (row %q, col %q); "+
			"this test would then be checking the raw-empty case instead",
			cfg.Grid.RowLabels, cfg.Grid.ColLabels)
	}

	if got := validateGridWithWarnings(t, cfg); len(got) > 0 {
		t.Errorf("warnings = %q, want none", got)
	}
}

func TestConfigValidateGrid_EmptyLabels(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Grid.RowLabels = ""
	cfg.Grid.ColLabels = ""
	cfg.Grid.SublayerKeys = ""

	if got := validateGridWithWarnings(t, cfg); len(got) > 0 {
		t.Errorf("warnings = %q, want none", got)
	}
}

func TestConfigValidateGrid_ShortLabels(t *testing.T) {
	tests := []struct {
		name       string
		set        func(*config.Config)
		field      string
		relabelled bool
	}{
		{
			name:  "row labels",
			set:   func(c *config.Config) { c.Grid.RowLabels = "A" },
			field: fieldRowLabels,
		},
		{
			name:  "col labels",
			set:   func(c *config.Config) { c.Grid.ColLabels = "A" },
			field: fieldColLabels,
		},
		{
			name:       "characters",
			set:        func(c *config.Config) { c.Grid.Characters = "a" },
			field:      fieldCharacters,
			relabelled: true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			testCase.set(cfg)

			got := warningsMentioning(validateGridWithWarnings(t, cfg), testCase.field)
			if len(got) != 1 {
				t.Fatalf("warnings for %s = %q, want exactly one", testCase.field, got)
			}

			if !strings.Contains(got[0], "at least") {
				t.Errorf("warning %q does not say how many characters are needed", got[0])
			}

			if strings.Contains(got[0], "a-z") != testCase.relabelled {
				t.Errorf("warning %q mentions a-z = %v, want %v",
					got[0], !testCase.relabelled, testCase.relabelled)
			}
		})
	}
}

// TestConfigValidateGrid_SublayerKeys is for #1271. The runtime caps
// sublayer_keys at the subgrid cell count, which this package can't see.
func TestConfigValidateGrid_SublayerKeys(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Grid.SublayerKeys = "a a"

	got := warningsMentioning(validateGridWithWarnings(t, cfg), "grid.sublayer_keys")
	if len(got) > 0 {
		t.Errorf("warnings for grid.sublayer_keys = %q, want none", got)
	}
}

func TestConfigValidateGrid_DuplicateLabels(t *testing.T) {
	tests := []struct {
		name  string
		set   func(*config.Config)
		field string
	}{
		{
			name:  "row labels",
			set:   func(c *config.Config) { c.Grid.RowLabels = "aba" },
			field: fieldRowLabels,
		},
		{
			name:  "col labels repeated case-insensitively",
			set:   func(c *config.Config) { c.Grid.ColLabels = "abA" },
			field: fieldColLabels,
		},
		{
			name:  "characters",
			set:   func(c *config.Config) { c.Grid.Characters = "abb" },
			field: fieldCharacters,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			testCase.set(cfg)

			got := warningsMentioning(validateGridWithWarnings(t, cfg), testCase.field)
			if len(got) != 1 {
				t.Fatalf("warnings for %s = %q, want exactly one", testCase.field, got)
			}
		})
	}
}

func TestConfigValidateGrid_RepeatedChar(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Grid.RowLabels = "aaab"

	got := warningsMentioning(validateGridWithWarnings(t, cfg), fieldRowLabels)
	if len(got) != 1 {
		t.Fatalf("warnings for grid.row_labels = %q, want exactly one", got)
	}
}

func TestConfigValidateGrid_TooFewUnique(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Grid.Characters = "aa"

	got := warningsMentioning(validateGridWithWarnings(t, cfg), fieldCharacters)

	want := 2
	if len(got) != want {
		t.Fatalf("warnings for grid.characters = %q, want %d", got, want)
	}

	for _, expected := range []string{"more than once", "usable character"} {
		if !strings.Contains(strings.Join(got, "\n"), expected) {
			t.Errorf("warnings = %q, want one mentioning %q", got, expected)
		}
	}
}

func TestConfigValidateGrid_UntypeableLabels(t *testing.T) {
	tests := []struct {
		name   string
		labels string
	}{
		{name: "space", labels: "a b"},
		{name: "tab", labels: "a\tb"},
		{name: "non-ascii", labels: "abé"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.Grid.RowLabels = testCase.labels

			got := warningsMentioning(validateGridWithWarnings(t, cfg), fieldRowLabels)
			if len(got) != 1 {
				t.Fatalf("warnings for grid.row_labels = %q, want exactly one", got)
			}
		})
	}
}

func TestConfigValidateGrid_InferredSource(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Grid.Characters = "abb"
	cfg.Grid.RowLabels = ""
	cfg.Grid.ColLabels = ""
	cfg.Grid.SublayerKeys = ""
	cfg.ResolveDerived()

	got := validateGridWithWarnings(t, cfg)

	if len(got) != 1 {
		t.Fatalf("warnings = %q, want exactly one naming grid.characters", got)
	}

	if !strings.Contains(got[0], fieldCharacters) {
		t.Errorf("warning = %q, want it to name grid.characters", got[0])
	}
}

func TestConfigValidateGrid_WrittenOwnKey(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Grid.RowLabels = "xyx"
	cfg.ResolveDerived()

	got := validateGridWithWarnings(t, cfg)

	want := 1
	if len(got) != want {
		t.Fatalf("warnings = %q, want %d naming grid.row_labels", got, want)
	}

	if !strings.Contains(got[0], fieldRowLabels) {
		t.Errorf("warning = %q, want it to name grid.row_labels", got[0])
	}
}

// spacedCharacters loads but has an untypeable space (#1281). It has no
// repeats and is above the floor (domain/grid.DistinctKeys). The space is its
// only fault.
const spacedCharacters = "ab c"

func TestConfigValidateGrid_WrittenAlone(t *testing.T) {
	cfg, written := gridLabelsAsLoaded("abcdef", "xyx")

	got := validateGridAgainstWritten(t, cfg, config.AsWritten(written))

	if len(got) != 1 {
		t.Fatalf("warnings = %q, want exactly one naming grid.row_labels", got)
	}

	if !strings.Contains(got[0], fieldRowLabels) {
		t.Errorf("warning = %q, want it to name grid.row_labels", got[0])
	}
}

func TestConfigValidateGrid_NoWrittenConfig(t *testing.T) {
	cfg, _ := gridLabelsAsLoaded(spacedCharacters, "AB C")

	got := validateGridWithWarnings(t, cfg)

	if len(got) != 1 {
		t.Fatalf("warnings = %q, want exactly one naming grid.characters", got)
	}

	if !strings.Contains(got[0], fieldCharacters) {
		t.Errorf("warning = %q, want it to name grid.characters", got[0])
	}
}

func TestConfigValidateGrid_Disabled(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Grid.Enabled = false
	cfg.Grid.RowLabels = "A"

	if got := validateGridWithWarnings(t, cfg); len(got) > 0 {
		t.Errorf("warnings = %q, want none for a disabled grid", got)
	}
}
