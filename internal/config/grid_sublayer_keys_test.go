package config_test

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
)

func TestResolveSublayerKeys(t *testing.T) {
	testCases := []struct {
		name           string
		sublayerKeys   string
		gridCharacters string
		hintCharacters string
		want           string
	}{
		{
			name:           "configured keys are kept",
			sublayerKeys:   "uiop",
			gridCharacters: gridLabelGridChars,
			hintCharacters: gridLabelHintChars,
			want:           "uiop",
		},
		{
			name:           "unset keys are the characters the grid is labeled with",
			gridCharacters: gridLabelGridChars,
			hintCharacters: gridLabelHintChars,
			want:           gridLabelsFromGridChars,
		},
		{
			name:           "blank keys are not a key set",
			sublayerKeys:   gridLabelBlank,
			gridCharacters: gridLabelGridChars,
			hintCharacters: gridLabelHintChars,
			want:           gridLabelsFromGridChars,
		},
		{
			name:           "unset keys follow the grid through the hint-characters fallback",
			gridCharacters: "",
			hintCharacters: gridLabelHintChars,
			want:           gridLabelsFromHintChars,
		},
		{
			// Nothing to infer from, but the grid still uses the default
			// alphabet, so the subgrid must too.
			name:           "no characters anywhere still leaves a subgrid to navigate",
			gridCharacters: "",
			hintCharacters: "",
			want:           gridLabelsFloor,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.Grid.SublayerKeys = testCase.sublayerKeys
			cfg.Grid.Characters = testCase.gridCharacters
			cfg.Hints.HintCharacters = testCase.hintCharacters

			cfg.ResolveSublayerKeys()

			if cfg.Grid.SublayerKeys != testCase.want {
				t.Errorf(
					"Grid.SublayerKeys = %q, want %q",
					cfg.Grid.SublayerKeys, testCase.want,
				)
			}
		})
	}
}

func TestResolveSublayerKeys_Idempotent(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Grid.SublayerKeys = ""
	cfg.Grid.Characters = "asdfg"

	cfg.ResolveSublayerKeys()
	settled := cfg.Grid.SublayerKeys

	cfg.Grid.Characters = "qwert"
	cfg.ResolveSublayerKeys()

	if cfg.Grid.SublayerKeys != settled {
		t.Errorf("Grid.SublayerKeys = %q on a second run, want %q", cfg.Grid.SublayerKeys, settled)
	}
}
