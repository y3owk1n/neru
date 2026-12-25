package modes

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
)

// Acceptance for #1269. The overlay and the mode layer read the subgrid keys
// from config separately.
func TestInitializeGridManager_OverlayKeys(t *testing.T) {
	testCases := []struct {
		name           string
		sublayerKeys   string
		gridCharacters string
		hintCharacters string
	}{
		{
			name:           "keys the user configured",
			sublayerKeys:   "uiop",
			gridCharacters: gridLabelGridChars,
			hintCharacters: gridLabelHintChars,
		},
		{
			name:           "no keys configured, so the grid characters",
			gridCharacters: gridLabelGridChars,
			hintCharacters: gridLabelHintChars,
		},
		{
			name:           "no keys and no grid characters, so the hint characters",
			hintCharacters: gridLabelHintChars,
		},
		{
			name:           "more keys than the subgrid has cells",
			sublayerKeys:   "abcdefghijklmnop",
			gridCharacters: gridLabelGridChars,
			hintCharacters: gridLabelHintChars,
		},
		{
			// Nothing configured, so the grid uses the default alphabet and the subgrid
			// must follow it.
			name: "no keys, no grid characters and no hint characters",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.Grid.Enabled = true
			cfg.Grid.SublayerKeys = testCase.sublayerKeys
			cfg.Grid.Characters = testCase.gridCharacters
			cfg.Hints.HintCharacters = testCase.hintCharacters
			cfg.ResolveDerived()

			// What the overlay draws, read the way an overlay reads it.
			drawn := domainGrid.SubgridKeys(
				cfg.Grid.SublayerKeys,
				domain.SubgridRows*domain.SubgridCols,
			)
			if len(drawn) == 0 {
				t.Fatal("the overlay would draw a subgrid with no keys on it")
			}

			manager := openSubgridForKeys(t, cfg)

			for _, key := range drawn {
				if _, selected := manager.HandleInput(string(key)); !selected {
					t.Errorf("subgrid refused %q, which the overlay draws", string(key))
				}
			}

			for _, key := range notDrawn(drawn) {
				if _, selected := manager.HandleInput(string(key)); selected {
					t.Errorf("subgrid selected on %q, which the overlay never draws", string(key))
				}
			}
		})
	}
}

// openSubgridForKeys builds the grid manager from cfg and types a cell
// coordinate, so the next key is a subgrid selection. Selecting keeps the
// subgrid open.
func openSubgridForKeys(t *testing.T, cfg *config.Config) *domainGrid.Manager {
	t.Helper()

	handler := newGridLabelHandler(cfg)

	gridInstance := handler.createGridInstance(domain.CaptureScopeScreen)
	handler.initializeGridManager(gridInstance)

	manager := handler.grid.Manager
	if manager == nil {
		t.Fatal("initializeGridManager left the handler without a manager")
	}

	cells := gridInstance.Cells()
	if len(cells) == 0 {
		t.Fatal("the grid has no cells to open a subgrid on")
	}

	for _, char := range cells[0].Coordinate() {
		manager.HandleInput(string(char))
	}

	return manager
}

// notDrawn returns the letters the overlay wouldn't draw on the subgrid, so a
// test can check the manager refuses them.
func notDrawn(drawn []rune) []rune {
	isDrawn := make(map[rune]bool, len(drawn))
	for _, key := range drawn {
		isDrawn[key] = true
	}

	var missing []rune

	for key := 'A'; key <= 'Z'; key++ {
		if !isDrawn[key] {
			missing = append(missing, key)
		}
	}

	return missing
}
