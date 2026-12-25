package grid

import (
	"image"
	"strings"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/domain"
)

// Manager handles variable-length grid coordinate input and manages grid state.
type Manager struct {
	domain.BaseManager

	grid          *Grid
	mainGridInput string            // Main-grid input, restored when backspace leaves the subgrid
	labelLength   int               // Length of labels (2, 3, or 4)
	onUpdate      func(redraw bool) // redraw is only used for exiting subgrid
	onShowSub     func(cell *Cell)
	inSubgrid     bool
	// subgridOff completes a selection at the cell's center once its label is
	// typed. The subgrid never opens.
	subgridOff   bool
	selectedCell *Cell
	// Subgrid configuration
	subDims domain.GridDimensions
	subKeys string
}

// NewManager creates a new grid manager with the specified configuration.
//
// subDims is the subgrid shape, passed as one value so rows and cols can't be
// swapped on the way to SubgridCells (#1294).
func NewManager(
	grid *Grid,
	subDims domain.GridDimensions,
	subKeys string,
	onUpdate func(redraw bool),
	onShowSub func(cell *Cell),
	logger *zap.Logger,
) *Manager {
	labelLength := 3 // Default
	if grid != nil && len(grid.Cells()) > 0 {
		labelLength = len(grid.Cells()[0].Coordinate())
	}

	return &Manager{
		Logger:      logger,
		grid:        grid,
		labelLength: labelLength,
		onUpdate:    onUpdate,
		onShowSub:   onShowSub,
		subDims:     subDims,
		subKeys:     string(SubgridKeys(subKeys, subDims.CellCount())),
	}
}

// HandleInput takes one coordinate key. It returns the target point and true
// when the selection completes, else a zero point and false.
func (m *Manager) HandleInput(key string) (image.Point, bool) {
	// Ignore keys that aren't one valid character.
	upper := strings.ToUpper(key)

	allowed := false
	if m.inSubgrid {
		allowed = strings.Contains(m.subKeys, upper)
	} else if m.grid != nil {
		allowed = strings.Contains(m.grid.ValidCharacters(), upper)
	}

	if len(key) != 1 || !allowed {
		return image.Point{}, false
	}

	// For main grid, ensure the new input would match at least one coordinate.
	if !m.inSubgrid && m.grid != nil {
		newInput := m.CurrentInput() + upper
		if !m.hasMatchingCoordinate(newInput) {
			return image.Point{}, false
		}
	}

	if m.inSubgrid && m.selectedCell != nil {
		return m.handleSubgridSelection(upper)
	}

	m.SetCurrentInput(m.CurrentInput() + upper)

	// Transition to subgrid when main grid coordinate is complete
	if !m.inSubgrid && len(m.CurrentInput()) >= m.labelLength {
		return m.handleLabelLengthReached()
	}

	if m.onUpdate != nil {
		m.onUpdate(false)
	}

	return image.Point{}, false
}

// CurrentGrid returns the grid.
func (m *Manager) CurrentGrid() *Grid {
	return m.grid
}

// SelectedCell returns the selected cell. That is the cell an open subgrid
// divides, or the cell a full label picked with the subgrid off. It reports
// false while the label is still being typed.
func (m *Manager) SelectedCell() (*Cell, bool) {
	if m.selectedCell == nil {
		return nil, false
	}

	return m.selectedCell, true
}

// SetSubgridEnabled decides what a full cell label does. On, it opens the
// subgrid. Off, it completes the selection at the cell's center.
func (m *Manager) SetSubgridEnabled(enabled bool) {
	m.subgridOff = !enabled
}

// Reset resets the input state and triggers a redraw via the onUpdate callback.
func (m *Manager) Reset() {
	m.ResetSilent()

	if m.onUpdate != nil {
		m.onUpdate(false)
	}
}

// ResetSilent resets the input state without triggering the onUpdate callback.
func (m *Manager) ResetSilent() {
	m.SetCurrentInput("")
	m.mainGridInput = ""
	m.inSubgrid = false
	m.selectedCell = nil
}

// Grid returns the grid.
func (m *Manager) Grid() *Grid {
	return m.grid
}

// UpdateGrid updates the grid used by the manager.
func (m *Manager) UpdateGrid(g *Grid) {
	m.grid = g
	if g != nil && len(g.Cells()) > 0 {
		m.labelLength = len(g.Cells()[0].Coordinate())
	}
}

// UpdateSubKeys sets the subgrid keys, capped the way overlays draw them
// (SubgridKeys), so accepted keys match the visible ones.
func (m *Manager) UpdateSubKeys(subKeys string) {
	m.subKeys = string(SubgridKeys(subKeys, m.subDims.CellCount()))
}

// HandleBackspace applies grid backspace behavior. It deletes one input character,
// or exits subgrid and restores main-grid input context when appropriate.
func (m *Manager) HandleBackspace() (image.Point, bool) {
	if len(m.CurrentInput()) > 0 {
		m.SetCurrentInput(m.CurrentInput()[:len(m.CurrentInput())-1])

		// With the subgrid off the input is the label of the selected cell,
		// so removing a character clears the selected cell.
		if !m.inSubgrid {
			m.selectedCell = nil
		}

		if m.onUpdate != nil {
			m.onUpdate(false)
		}

		return image.Point{}, false
	}

	// With no input left, backspace leaves the subgrid.
	if m.inSubgrid {
		m.inSubgrid = false
		m.selectedCell = nil
		// Restore the main-grid input without the key that completed it.
		if len(m.mainGridInput) > 0 {
			m.SetCurrentInput(m.mainGridInput[:len(m.mainGridInput)-1])
		}

		if m.onUpdate != nil {
			m.onUpdate(true)
		}
	}

	return image.Point{}, false
}

// MoveDirection moves the selected cell count cells in dir and redraws the
// subgrid over it. Only works while a subgrid is open. Returns the new cell
// center and whether anything moved.
func (m *Manager) MoveDirection(dir domain.Direction, count int) (image.Point, bool) {
	if !m.inSubgrid || m.selectedCell == nil || m.grid == nil {
		return image.Point{}, false
	}

	count = max(count, 1)

	moved := false

	for range count {
		next := m.neighbourCell(m.selectedCell, dir)
		if next == nil {
			break
		}

		m.selectedCell = next
		// Backspace restores the main-grid input from this, so track the new
		// cell.
		m.mainGridInput = next.Coordinate()
		moved = true
	}

	center := m.selectedCell.Center()

	m.Logger.Debug("Grid directional move",
		zap.String("direction", dir.String()),
		zap.Int("count", count),
		zap.Bool("moved", moved))

	if !moved {
		return center, false
	}

	// A subgrid selection is a single keypress, so no partial input survives
	// the move.
	m.SetCurrentInput("")

	if m.onShowSub != nil {
		m.onShowSub(m.selectedCell)
	}

	return center, true
}

// neighbourCell returns the cell one cell-width from cell in dir, or nil when
// that is outside the grid.
func (m *Manager) neighbourCell(cell *Cell, dir domain.Direction) *Cell {
	bounds := cell.Bounds()
	if bounds.Empty() {
		return nil
	}

	deltaX, deltaY := dir.Delta()
	next := bounds.Add(image.Point{X: deltaX * bounds.Dx(), Y: deltaY * bounds.Dy()})

	// Probe the middle of the shifted rect with truncating division. The stored
	// center rounds up and can fall outside a one pixel rect.
	target := image.Point{
		X: next.Min.X + next.Dx()/CenterDivisor,
		Y: next.Min.Y + next.Dy()/CenterDivisor,
	}

	if !target.In(m.grid.Bounds()) {
		return nil
	}

	return m.grid.CellForPoint(target)
}

// hasMatchingCoordinate checks if any grid cell coordinate starts with the given prefix.
func (m *Manager) hasMatchingCoordinate(prefix string) bool {
	if m.grid == nil {
		return false
	}

	return m.grid.HasCoordinatePrefix(prefix)
}

// handleLabelLengthReached handles the case when label length is reached.
func (m *Manager) handleLabelLengthReached() (image.Point, bool) {
	var cell *Cell
	if m.grid != nil && !m.inSubgrid {
		cell = m.grid.CellByCoordinate(m.CurrentInput()[:m.labelLength])
	}

	if cell == nil {
		// Invalid coordinate, reset
		m.Reset()

		return image.Point{}, false
	}

	m.selectedCell = cell

	if m.subgridOff {
		// The label stays typed, so the overlay keeps the cell highlighted
		// and backspace edits it.
		if m.onUpdate != nil {
			m.onUpdate(false)
		}

		return cell.center, true
	}

	m.inSubgrid = true
	// Save the main grid input for restoring after subgrid
	m.mainGridInput = m.CurrentInput()
	m.SetCurrentInput("")

	if m.onShowSub != nil {
		m.onShowSub(cell)
	}

	// Entering the subgrid does not complete the selection.
	return cell.center, false
}

// handleSubgridSelection completes the selection at the center of the subgrid
// cell for key.
func (m *Manager) handleSubgridSelection(key string) (image.Point, bool) {
	keyIndex := strings.Index(m.subKeys, key)
	if keyIndex < 0 {
		return image.Point{}, false
	}
	// Overlays draw these same cells (internal/domain/grid/subgrid_cells.go).
	// The cursor goes to where the key was drawn.
	cells := SubgridCells(m.selectedCell.bounds, m.subDims)

	// A key past the last cell selects nothing. Use this manager's cell count,
	// since its subgrid can be larger than the shipped one.
	if keyIndex >= len(cells) {
		return image.Point{}, false
	}

	// Calculate center point of the selected subgrid cell, rounded to nearest pixel
	selected := cells[keyIndex]
	xCoordinate := selected.Min.X + gridRound(selected.Dx())
	yCoordinate := selected.Min.Y + gridRound(selected.Dy())
	m.Logger.Debug("Grid subgrid selection complete",
		zap.Int("row", keyIndex/m.subDims.Cols), zap.Int("col", keyIndex%m.subDims.Cols),
		zap.Int("x", xCoordinate), zap.Int("y", yCoordinate))

	return image.Point{X: xCoordinate, Y: yCoordinate}, true
}
