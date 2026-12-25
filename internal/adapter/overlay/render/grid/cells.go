package grid

import (
	"image"
	"strings"
	"unicode/utf8"

	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
)

// CellLook is how one grid cell draws with a prefix typed.
type CellLook struct {
	Label        string
	Fill, Border uint32
	// MatchedRunes is how many leading runes of Label the prefix matched.
	MatchedRunes int
}

// CellLookFor returns how cell draws with prefix typed. False when
// hideUnmatched hides it.
func (s Style) CellLookFor(
	cell *domainGrid.Cell, prefix string, hideUnmatched bool,
) (CellLook, bool) {
	label := strings.ToUpper(cell.Coordinate())

	matched := strings.HasPrefix(label, prefix)
	if hideUnmatched && prefix != "" && !matched {
		return CellLook{}, false
	}

	look := CellLook{Label: label, Fill: s.BackgroundColorARGB(), Border: s.LineColorARGB()}
	if matched && prefix != "" {
		look.Fill = s.MatchedBackgroundColorARGB()
		look.Border = s.MatchedBorderColorARGB()
		look.MatchedRunes = utf8.RuneCountInString(prefix)
	}

	return look, true
}

// Subgrid is a subgrid laid out in one cell. Keys[i] labels Cells[i], and
// cells past the last key stay unlabeled.
type Subgrid struct {
	// Keys are the keys the mode selects on (domain/grid/subgrid_keys.go).
	Keys []rune
	// Cells are where the mode moves the cursor (domain/grid/subgrid_cells.go).
	Cells []image.Rectangle
	// LabelSize is the size every key draws at, in points.
	LabelSize float64
}

// SubgridIn lays out the subgrid for keys in bounds, at scale.
func (s Style) SubgridIn(bounds image.Rectangle, keys string, scale float64) Subgrid {
	cells := domainGrid.SubgridCells(bounds, domain.SubgridDimensions())

	return Subgrid{
		Keys:      domainGrid.SubgridKeys(keys, domainGrid.MaxKeyIndex),
		Cells:     cells,
		LabelSize: s.SubgridLabelFontSizeIn(scale, cells),
	}
}
