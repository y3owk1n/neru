package components

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components/bisect"
	"github.com/y3owk1n/neru/v2/internal/app/components/grid"
	"github.com/y3owk1n/neru/v2/internal/app/components/hints"
	"github.com/y3owk1n/neru/v2/internal/app/components/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/app/components/scroll"
	"github.com/y3owk1n/neru/v2/internal/config"
	domainBisect "github.com/y3owk1n/neru/v2/internal/domain/bisect"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	domainRecursiveGrid "github.com/y3owk1n/neru/v2/internal/domain/recursivegrid"
)

// HintsComponent holds the hints session state.
type HintsComponent struct {
	Context *hints.Context
}

// GridComponent holds the grid session state.
type GridComponent struct {
	Manager *domainGrid.Manager
	Router  *domainGrid.Router
	Context *grid.Context
}

// UpdateConfig rebuilds the grid and its subgrid keys when their config
// changes.
//
// Runs under the mode handler's `h.mu` (`modes.Handler.UpdateConfig`), since
// the manager has no lock and keystrokes read it under h.mu (#1277). Keep it
// pure. No overlay, service or port calls.
func (g *GridComponent) UpdateConfig(cfg *config.Config, logger *zap.Logger) {
	if !cfg.Grid.Enabled || g.Manager == nil {
		return
	}

	// Recreate grid if characters or labels changed
	oldGrid := g.Manager.Grid()
	if oldGrid != nil && cfg.Grid.Characters != "" {
		// Labels arrive resolved (config.ResolveGridLabels). Compare the
		// grid's deduped form so a set that only gained a repeat doesn't
		// rebuild the grid and drop in-flight input on every reload.
		characters := cfg.GridCharacters()
		newCharacters := domainGrid.ResolveCharacters(characters)
		newRowLabels := string(domainGrid.DistinctKeys(cfg.Grid.RowLabels))
		newColLabels := string(domainGrid.DistinctKeys(cfg.Grid.ColLabels))

		charactersChanged := newCharacters != oldGrid.Characters()
		rowLabelsChanged := newRowLabels != oldGrid.RowLabels()
		colLabelsChanged := newColLabels != oldGrid.ColLabels()
		maxLabelLengthChanged := cfg.Grid.MaxLabelLength != oldGrid.MaxLabelLength()

		if charactersChanged || rowLabelsChanged || colLabelsChanged ||
			maxLabelLengthChanged {
			logger.Debug("Recreating grid due to config changes",
				zap.Bool("characters_changed", charactersChanged),
				zap.Bool("row_labels_changed", rowLabelsChanged),
				zap.Bool("col_labels_changed", colLabelsChanged),
				zap.Bool("max_label_length_changed", maxLabelLengthChanged))
			newGrid := domainGrid.NewGridWithOptions(
				cfg.GridOptions(),
				oldGrid.Bounds(),
				logger,
			)
			g.Manager.UpdateGrid(newGrid)
		}
	}

	// Keys arrive resolved (config.ResolveSublayerKeys).
	g.Manager.UpdateSubKeys(cfg.Grid.SublayerKeys)
}

// ScrollComponent holds the scroll session state (no overlay).
type ScrollComponent struct {
	Context *scroll.Context
}

// UpdateConfig is empty for now. It runs under the mode handler's `h.mu`
// (`modes.Handler.UpdateConfig`, #1277), so keep it pure. No overlay, service
// or port calls.
func (s *ScrollComponent) UpdateConfig(_ *config.Config, _ *zap.Logger) {
}

// RecursiveGridComponent holds the recursive grid session state.
type RecursiveGridComponent struct {
	Manager *domainRecursiveGrid.Manager
	Context *recursivegrid.Context
}

// BisectComponent holds one bisect session: the region and the session
// context. Region is nil between sessions.
type BisectComponent struct {
	Region  *domainBisect.Region
	Context *bisect.Context
}
