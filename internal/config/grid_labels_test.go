package config_test

import (
	"strings"
	"testing"

	"github.com/y3owk1n/neru/internal/config"
	domainGrid "github.com/y3owk1n/neru/internal/domain/grid"
)

// Grid inputs. gridLabelHintChars is used when grid.characters is blank.
const (
	gridLabelHintChars = "qwerty"
	gridLabelGridChars = "asdfghjkl"
	gridLabelBlank     = "   "
)

// The labels each input resolves to. gridLabelsFloor is used for a set too
// short to label with.
const (
	gridLabelsFromGridChars = "ASDFGHJKL"
	gridLabelsFromHintChars = "QWERTY"
)

var gridLabelsFloor = strings.ToUpper(domainGrid.DefaultCharacters)

func TestResolveGridLabels(t *testing.T) {
	testCases := []struct {
		name           string
		gridCharacters string
		hintCharacters string
		rowLabels      string
		colLabels      string
		wantRowLabels  string
		wantColLabels  string
	}{
		{
			name:           "unset labels are inferred from the grid characters",
			gridCharacters: gridLabelGridChars,
			hintCharacters: gridLabelHintChars,
			wantRowLabels:  gridLabelsFromGridChars,
			wantColLabels:  gridLabelsFromGridChars,
		},
		{
			name:           "configured labels are kept, uppercased",
			gridCharacters: gridLabelGridChars,
			hintCharacters: gridLabelHintChars,
			rowLabels:      "abc",
			colLabels:      "def",
			wantRowLabels:  "ABC",
			wantColLabels:  "DEF",
		},
		{
			name:           "one configured label leaves the other inferred",
			gridCharacters: "asdf",
			hintCharacters: gridLabelHintChars,
			rowLabels:      "xy",
			wantRowLabels:  "XY",
			wantColLabels:  "ASDF",
		},
		{
			name:           "blank grid characters infer from the hint characters",
			gridCharacters: gridLabelBlank,
			hintCharacters: gridLabelHintChars,
			wantRowLabels:  gridLabelsFromHintChars,
			wantColLabels:  gridLabelsFromHintChars,
		},
		{
			name:           "a character set too short to label anything infers the default alphabet",
			gridCharacters: "a",
			hintCharacters: gridLabelHintChars,
			wantRowLabels:  gridLabelsFloor,
			wantColLabels:  gridLabelsFloor,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.Grid.Characters = testCase.gridCharacters
			cfg.Hints.HintCharacters = testCase.hintCharacters
			cfg.Grid.RowLabels = testCase.rowLabels
			cfg.Grid.ColLabels = testCase.colLabels

			cfg.ResolveGridLabels()

			if cfg.Grid.RowLabels != testCase.wantRowLabels {
				t.Errorf(
					"Grid.RowLabels = %q, want %q",
					cfg.Grid.RowLabels, testCase.wantRowLabels,
				)
			}

			if cfg.Grid.ColLabels != testCase.wantColLabels {
				t.Errorf(
					"Grid.ColLabels = %q, want %q",
					cfg.Grid.ColLabels, testCase.wantColLabels,
				)
			}
		})
	}
}

// TestConfigDefaults_GridLabelsBlank is for #1281. A default
// label would warn users about a line they never wrote.
func TestConfigDefaults_GridLabelsBlank(t *testing.T) {
	cfg := config.DefaultConfigForDecoding()

	for _, label := range []struct {
		field string
		value string
	}{
		{field: "grid.row_labels", value: cfg.Grid.RowLabels},
		{field: "grid.col_labels", value: cfg.Grid.ColLabels},
	} {
		if label.value != "" {
			t.Errorf(
				"%s defaults to %q; a derived label with a default reads as one the "+
					"user wrote, and every warning about it names a line nobody has",
				label.field, label.value,
			)
		}
	}
}
