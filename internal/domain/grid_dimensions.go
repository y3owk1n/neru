package domain

// Grid subgrid dimensions.
const (
	SubgridRows = 3
	SubgridCols = 3
)

// GridDimensions is the shape of a grid in rows and columns of cells. A named
// pair keeps grid.SubgridCells and recursivegrid.ComputeGridCells from
// swapping the counts. Lives here because neither grid package can import the
// other (ADR 0007).
type GridDimensions struct {
	// Rows is how many rows of cells the grid has.
	Rows int
	// Cols is how many columns of cells the grid has.
	Cols int
}

// SubgridDimensions is the shape of the subgrid a grid cell opens into. A
// function so callers can't reshape it for everyone.
func SubgridDimensions() GridDimensions {
	return GridDimensions{Rows: SubgridRows, Cols: SubgridCols}
}

// CellCount returns how many cells, and so keys, the grid has.
func (d GridDimensions) CellCount() int {
	return d.Rows * d.Cols
}
