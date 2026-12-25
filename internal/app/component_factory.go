package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	"github.com/y3owk1n/neru/v2/internal/app/components/bisect"
	"github.com/y3owk1n/neru/v2/internal/app/components/grid"
	"github.com/y3owk1n/neru/v2/internal/app/components/hints"
	"github.com/y3owk1n/neru/v2/internal/app/components/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/app/components/scroll"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// ComponentFactory builds the per-mode components: mode state and the
// callbacks that drive the overlay through ports.OverlayPort. It builds no
// overlay.
type ComponentFactory struct {
	config *config.Config
	logger *zap.Logger
	// overlayPort receives grid's incremental updates, plain calls per ADR
	// 0003.
	overlayPort ports.OverlayPort
}

// NewComponentFactory creates a new component factory.
func NewComponentFactory(
	config *config.Config,
	logger *zap.Logger,
	overlayPort ports.OverlayPort,
) *ComponentFactory {
	return &ComponentFactory{
		config:      config,
		logger:      logger,
		overlayPort: overlayPort,
	}
}

// CreateHintsComponent creates the hints component. Built even when hints are
// disabled, since a reload can enable the mode without rebuilding it.
func (f *ComponentFactory) CreateHintsComponent() *components.HintsComponent {
	return &components.HintsComponent{
		Context: &hints.Context{},
	}
}

// CreateGridComponent creates the grid component. Built even when grid is
// disabled, since a reload can enable the mode without rebuilding it.
func (f *ComponentFactory) CreateGridComponent() *components.GridComponent {
	ctx := &grid.Context{}

	var gridInstance *domainGrid.Grid

	ctx.SetGridInstance(&gridInstance)

	component := &components.GridComponent{
		Context: ctx,
	}

	component.Manager = domainGrid.NewManager(
		nil,
		domain.SubgridDimensions(),
		// Subgrid keys, resolved by config.ResolveSublayerKeys.
		f.config.Grid.SublayerKeys,
		func(_ bool) {
			instancePtr := ctx.GridInstance()
			if instancePtr == nil || *instancePtr == nil || (*instancePtr).Characters() == "" {
				return
			}

			f.overlayPort.UpdateGridMatches(component.Manager.CurrentInput())
		},
		func(cell *domainGrid.Cell) {
			// No pointer. The handler replaces this manager on every
			// activation, and that one builds the pointer (modes/grid.go).
			f.overlayPort.ShowGridSubgrid(cell, ports.GridPointer{})
		},
		f.logger,
	)

	return component
}

// CreateScrollComponent creates the scroll component. It holds scroll context
// and key mappings only. The mode indicator is a separate overlay.
func (f *ComponentFactory) CreateScrollComponent() *components.ScrollComponent {
	return &components.ScrollComponent{
		Context: &scroll.Context{},
	}
}

// CreateBisectComponent creates the bisect component. The region is set on
// activation from the cursor's screen.
func (f *ComponentFactory) CreateBisectComponent() *components.BisectComponent {
	return &components.BisectComponent{Context: &bisect.Context{}}
}

// CreateRecursiveGridComponent creates the recursive grid component.
func (f *ComponentFactory) CreateRecursiveGridComponent() *components.RecursiveGridComponent {
	return &components.RecursiveGridComponent{
		Context: &recursivegrid.Context{},
	}
}
