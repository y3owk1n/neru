package components_test

import (
	"image"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
)

// testCharacters is the label alphabet the grid fixtures are built from.
const testCharacters = "abcd"

// newGridComponent builds a GridComponent whose Manager holds a grid from the
// given labels. Overlay is nil, which the Manager checks for.
func newGridComponent(
	t *testing.T,
	characters, rowLabels, colLabels string,
) *components.GridComponent {
	t.Helper()

	log := zap.NewNop()

	initial := domainGrid.NewGridWithLabels(
		characters,
		rowLabels,
		colLabels,
		image.Rect(0, 0, 800, 600),
		log,
	)

	manager := domainGrid.NewManager(
		initial,
		domain.GridDimensions{Rows: 2, Cols: 2},
		characters,
		nil,
		nil,
		log,
	)

	return &components.GridComponent{Manager: manager}
}

// gridConfig returns a default config with the grid on and the labels resolved
// as the loader resolves them. UpdateConfig reads resolved labels.
func gridConfig(characters, rowLabels, colLabels string) *config.Config {
	cfg := config.DefaultConfig()
	cfg.Grid.Enabled = true
	cfg.Grid.Characters = characters
	cfg.Grid.RowLabels = rowLabels
	cfg.Grid.ColLabels = colLabels
	cfg.ResolveGridLabels()

	return cfg
}

func TestGridComponent_UpdateConfigLabels(t *testing.T) {
	tests := []struct {
		name string
		// Labels the component starts with.
		characters, rowLabels, colLabels string
		// Labels in the reloaded config.
		newCharacters, newRowLabels, newColLabels string
		// wantCharacters is the set the grid must end up with, when that isn't just
		// newCharacters upper-cased.
		wantCharacters string
		wantRecreate   bool
	}{
		{
			// Empty labels are inferred from characters. The grid's inferred labels and
			// the resolved config must compare equal, or every reload drops grid input.
			name:       "identical config keeps the existing grid",
			characters: testCharacters, rowLabels: "", colLabels: "",
			newCharacters: testCharacters, newRowLabels: "", newColLabels: "",
			wantRecreate: false,
		},
		{
			name:       "characters changing case only keeps the existing grid",
			characters: testCharacters, rowLabels: "", colLabels: "",
			newCharacters: "ABCD", newRowLabels: "", newColLabels: "",
			wantRecreate: false,
		},
		{
			name:       "different characters recreate the grid",
			characters: testCharacters, rowLabels: "", colLabels: "",
			newCharacters: "wxyz", newRowLabels: "", newColLabels: "",
			wantRecreate: true,
		},
		{
			name:       "different row labels recreate the grid",
			characters: testCharacters, rowLabels: "ab", colLabels: "cd",
			newCharacters: testCharacters, newRowLabels: "cd", newColLabels: "cd",
			wantRecreate: true,
		},
		{
			name:       "different column labels recreate the grid",
			characters: testCharacters, rowLabels: "ab", colLabels: "cd",
			newCharacters: testCharacters, newRowLabels: "ab", newColLabels: "ab",
			wantRecreate: true,
		},
		{
			name:       "row labels changing case only keeps the existing grid",
			characters: testCharacters, rowLabels: "ab", colLabels: "cd",
			newCharacters: testCharacters, newRowLabels: "AB", newColLabels: "cd",
			wantRecreate: false,
		},
		{
			// Repeats are dropped when the grid is built, so this is the same set.
			// Comparing the raw string would rebuild on every reload.
			name:       "a character listed twice keeps the existing grid",
			characters: testCharacters, rowLabels: "", colLabels: "",
			newCharacters: "abcda", newRowLabels: "", newColLabels: "",
			wantCharacters: "ABCD",
			wantRecreate:   false,
		},
		{
			// Same for a label set. The derivation keeps repeats so config can report
			// them, but the grid dropped it.
			name:       "a row label listed twice keeps the existing grid",
			characters: testCharacters, rowLabels: "ab", colLabels: "cd",
			newCharacters: testCharacters, newRowLabels: "aba", newColLabels: "cd",
			wantRecreate: false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			component := newGridComponent(
				t,
				testCase.characters,
				testCase.rowLabels,
				testCase.colLabels,
			)

			before := component.Manager.Grid()

			component.UpdateConfig(
				gridConfig(testCase.newCharacters, testCase.newRowLabels, testCase.newColLabels),
				zap.NewNop(),
			)

			after := component.Manager.Grid()

			if after == nil {
				t.Fatal("Manager.Grid() is nil after UpdateConfig")
			}

			if recreated := after != before; recreated != testCase.wantRecreate {
				t.Errorf("grid recreated = %t, want %t", recreated, testCase.wantRecreate)
			}

			// A rebuild reuses the old bounds. A zero rectangle would put every cell off
			// screen.
			if got := after.Bounds(); got != before.Bounds() {
				t.Errorf("grid bounds = %v after UpdateConfig, want %v", got, before.Bounds())
			}

			// Rebuilt or not, the grid must match the reloaded labels.
			want := testCase.wantCharacters
			if want == "" {
				want = upper(testCase.newCharacters)
			}

			if got := after.Characters(); got != want {
				t.Errorf("Characters() = %q, want %q", got, want)
			}
		})
	}
}

func TestGridComponent_UpdateConfigMaxLen(t *testing.T) {
	component := newGridComponent(t, testCharacters, "", "")
	before := component.Manager.Grid()

	cfg := gridConfig(testCharacters, "", "")
	cfg.Grid.MaxLabelLength = 2
	component.UpdateConfig(cfg, zap.NewNop())

	after := component.Manager.Grid()
	if after == before {
		t.Fatal("changing max_label_length did not recreate the grid")
	}

	if got := after.MaxLabelLength(); got != 2 {
		t.Errorf("MaxLabelLength() = %d, want 2", got)
	}

	component.UpdateConfig(cfg, zap.NewNop())

	if component.Manager.Grid() != after {
		t.Error("reloading an unchanged max_label_length rebuilt the grid")
	}
}

func TestGridComponent_UpdateConfigDisabled(t *testing.T) {
	component := newGridComponent(t, testCharacters, "", "")
	before := component.Manager.Grid()

	cfg := gridConfig("wxyz", "", "")
	cfg.Grid.Enabled = false

	component.UpdateConfig(cfg, zap.NewNop())

	if component.Manager.Grid() != before {
		t.Error("grid was recreated even though cfg.Grid.Enabled is false")
	}
}

func TestGridComponent_UpdateConfigNil(t *testing.T) {
	t.Run("nil manager", func(t *testing.T) {
		component := &components.GridComponent{}

		component.UpdateConfig(gridConfig(testCharacters, "", ""), zap.NewNop())

		if component.Manager != nil {
			t.Error("UpdateConfig built a grid manager for a component that has none")
		}
	})

	t.Run("manager with nil grid", func(t *testing.T) {
		manager := domainGrid.NewManager(
			nil,
			domain.GridDimensions{Rows: 2, Cols: 2},
			testCharacters,
			nil,
			nil,
			zap.NewNop(),
		)
		component := &components.GridComponent{Manager: manager}

		component.UpdateConfig(gridConfig("wxyz", "", ""), zap.NewNop())

		if component.Manager.Grid() != nil {
			t.Error("a nil grid was replaced; UpdateConfig should only recreate an existing grid")
		}
	})

	t.Run("empty characters in config", func(t *testing.T) {
		component := newGridComponent(t, testCharacters, "", "")
		before := component.Manager.Grid()

		cfg := gridConfig("", "", "")

		component.UpdateConfig(cfg, zap.NewNop())

		if component.Manager.Grid() != before {
			t.Error("grid was recreated from an empty character set")
		}
	})
}

// upper matches the upper-casing the grid applies to labels.
func upper(s string) string {
	out := []rune(s)
	for i, r := range out {
		if r >= 'a' && r <= 'z' {
			out[i] = r - 32
		}
	}

	return string(out)
}
