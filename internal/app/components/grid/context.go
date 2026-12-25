package grid

import (
	"github.com/y3owk1n/neru/v2/internal/app/components/session"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
)

// Context holds the state and context for grid mode operations.
type Context struct {
	session.Selection

	gridInstance **domainGrid.Grid
	noSubgrid    bool
}

// SetNoSubgrid sets whether a full cell label completes the selection, skipping
// the subgrid.
func (c *Context) SetNoSubgrid(noSubgrid bool) {
	c.noSubgrid = noSubgrid
}

// NoSubgrid returns whether a full cell label completes the selection,
// skipping the subgrid.
func (c *Context) NoSubgrid() bool {
	return c.noSubgrid
}

// SetGridInstance sets the grid instance.
func (c *Context) SetGridInstance(gridInstance **domainGrid.Grid) {
	c.gridInstance = gridInstance
}

// SetGridInstanceValue sets the value of the grid instance pointer.
func (c *Context) SetGridInstanceValue(gridInstance *domainGrid.Grid) {
	*c.gridInstance = gridInstance
}

// GridInstance returns the grid instance.
func (c *Context) GridInstance() **domainGrid.Grid {
	return c.gridInstance
}

// Reset resets the grid context to its initial state.
func (c *Context) Reset() {
	c.gridInstance = nil
	c.noSubgrid = false
	c.Selection.Reset()
}
