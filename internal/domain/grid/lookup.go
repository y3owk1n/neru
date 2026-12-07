package grid

import (
	"image"
	"strings"
)

// AllCells returns all grid cells.
func (g *Grid) AllCells() []*Cell {
	return g.cells
}

// CellByCoordinate returns the cell for a coordinate of 2, 3, or 4 characters.
func (g *Grid) CellByCoordinate(coordinate string) *Cell {
	coordinate = strings.ToUpper(coordinate)

	if cell, ok := g.index[coordinate]; ok {
		return cell
	}

	for _, cell := range g.cells {
		if cell.Coordinate() == coordinate {
			return cell
		}
	}

	return nil
}

// CellForPoint returns the cell containing point, or nil. Regions running off
// the right or bottom edge are clipped, so a point inside Bounds can still hit
// no cell.
func (g *Grid) CellForPoint(point image.Point) *Cell {
	for _, cell := range g.cells {
		if point.In(cell.bounds) {
			return cell
		}
	}

	return nil
}

// HasCoordinatePrefix returns true if any coordinate starts with the given prefix.
func (g *Grid) HasCoordinatePrefix(prefix string) bool {
	prefix = strings.ToUpper(prefix)

	return g.prefixes[prefix]
}
