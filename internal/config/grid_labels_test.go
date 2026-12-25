package config_test

import (
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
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
