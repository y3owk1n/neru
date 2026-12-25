package grid

import (
	"math"

	"github.com/y3owk1n/neru/v2/internal/domain"
)

// Candidate is a valid grid configuration.
type Candidate struct {
	cols, rows   int
	cellW, cellH int
	score        float64
}

// twoKeyCandidate is a staged two-key layout and the qualities used to rank it.
type twoKeyCandidate struct {
	plan           gridPlan
	score          float64
	cells          int
	twoDimensional bool
}

// planTwoKeyGrid splits a two-key label into 2D stages. The first key picks a
// rectangular region and the second a cell in it, so the final cols and rows
// are products of the two stages. Candidates stay within the target dimensions
// and score like findValidGridConfigurations, balancing square cells against
// using more label pairs.
func planTwoKeyGrid(
	width, height, targetCols, targetRows, prefixKeys, localKeys int,
) gridPlan {
	prefixStages := keyStageLayouts(prefixKeys, targetCols, targetRows)
	localStages := keyStageLayouts(localKeys, targetCols, targetRows)
	targetCells := targetCols * targetRows
	maxUsableCells := min(int64(targetCells), int64(prefixKeys)*int64(localKeys))

	var best twoKeyCandidate

	found := false

	for _, prefix := range prefixStages {
		for _, local := range localStages {
			cols := prefix.Cols * local.Cols
			rows := prefix.Rows * local.Rows

			cells := cols * rows
			if cols > targetCols || rows > targetRows || cells < MinCharactersLength {
				continue
			}

			cellWidth := float64(width) / float64(cols)
			cellHeight := float64(height) / float64(rows)
			precisionPenalty := float64(maxUsableCells-int64(cells)) /
				float64(maxUsableCells) * ScoreWeight
			candidate := twoKeyCandidate{
				plan: gridPlan{
					dimensions:  domain.GridDimensions{Rows: rows, Cols: cols},
					region:      local,
					labelLength: LabelLength2,
					regionCount: prefixKeys,
				},
				score:          math.Abs(cellWidth/cellHeight-1) + precisionPenalty,
				cells:          cells,
				twoDimensional: cols >= MinGridCols && rows >= MinGridRows,
			}

			if !found || betterTwoKeyCandidate(candidate, best) {
				best = candidate
				found = true
			}
		}
	}

	return best.plan
}

// keyStageLayouts returns every rectangular layout addressable by keyCount,
// bounded by the final grid target so unused labels do not inflate the search.
func keyStageLayouts(keyCount, maxCols, maxRows int) []domain.GridDimensions {
	var layouts []domain.GridDimensions

	for cols := 1; cols <= min(keyCount, maxCols); cols++ {
		rowsLimit := min(keyCount/cols, maxRows)
		for rows := 1; rows <= rowsLimit; rows++ {
			layouts = append(layouts, domain.GridDimensions{Rows: rows, Cols: cols})
		}
	}

	return layouts
}

func betterTwoKeyCandidate(candidate, current twoKeyCandidate) bool {
	switch {
	case candidate.twoDimensional != current.twoDimensional:
		return candidate.twoDimensional
	case candidate.score != current.score:
		return candidate.score < current.score
	default:
		return candidate.cells > current.cells
	}
}

// calculateOptimalCellSizes returns the cell size range for a screen. Tiers
// are apparent sizes (4K at 150% reads as 2560x1440), and the result is scaled
// back to physical pixels.
func calculateOptimalCellSizes(width, height int, scale float64) (int, int) {
	screenArea := int(float64(width) / scale * float64(height) / scale)
	screenAspect := float64(width) / float64(height)

	var minCellSize, maxCellSize int

	switch {
	case screenArea < SmallScreenArea:
		minCellSize = 30
		maxCellSize = 60
	case screenArea < MediumScreenArea:
		minCellSize = 30
		maxCellSize = 80
	case screenArea < LargeScreenArea:
		minCellSize = 40
		maxCellSize = 100
	default:
		minCellSize = 50
		maxCellSize = 120
	}

	// Adjust cell size constraints for extreme aspect ratios
	if screenAspect > ExtremeAspectRatioHigh || screenAspect < ExtremeAspectRatioLow {
		maxCellSize = int(float64(maxCellSize) * AspectRatioAdjustment)
	}

	return int(
			math.Round(float64(minCellSize) * scale),
		), int(
			math.Round(float64(maxCellSize) * scale),
		)
}

// selectBestCandidate picks the candidate with the best (lowest) score.
func selectBestCandidate(
	candidates []Candidate,
	width, height, minCellSize, maxCellSize int,
) (int, int) {
	var gridCols, gridRows int

	if len(candidates) > 0 {
		best := candidates[0]
		for _, cand := range candidates[1:] {
			if cand.score < best.score {
				best = cand
			}
		}

		gridCols = best.cols
		gridRows = best.rows
	} else {
		// No candidates, so fall back to a simple best fit.
		findBestFit := func(dimension, minSize, maxSize int) int {
			count := max(dimension/minSize, 1)
			for dimension/count > maxSize {
				count++
			}

			return count
		}
		gridCols = findBestFit(width, minCellSize, maxCellSize)
		gridRows = findBestFit(height, minCellSize, maxCellSize)
	}

	return gridCols, gridRows
}

// findValidGridConfigurations returns every cols x rows layout within the cell
// size range, scored by how square its cells are (lower is better). Ordered by
// most cols then most rows, so selectBestCandidate breaks ties toward the finer
// grid.
func findValidGridConfigurations(width, height, minCellSize, maxCellSize int) []Candidate {
	var candidates []Candidate

	minCols := max(width/maxCellSize, 1)
	maxCols := max(width/minCellSize, 1)

	minRows := max(height/maxCellSize, 1)
	maxRows := max(height/minCellSize, 1)

	for col := maxCols; col >= minCols && col >= 1; col-- {
		cellWidth := width / col
		if cellWidth < minCellSize || cellWidth > maxCellSize {
			continue
		}

		for rowIndex := maxRows; rowIndex >= minRows && rowIndex >= 1; rowIndex-- {
			cellHeight := height / rowIndex
			if cellHeight < minCellSize || cellHeight > maxCellSize {
				continue
			}

			// Calculate how square the cells are (aspect ratio deviation from 1.0)
			cellAspect := float64(cellWidth) / float64(cellHeight)

			aspectDiff := math.Abs(cellAspect - 1)

			// Prefer configurations with more cells for finer precision
			totalCells := float64(col * rowIndex)
			maxCells := float64(maxCols * maxRows)
			cellScore := (maxCells - totalCells) / maxCells * ScoreWeight

			aspectScore := aspectDiff + cellScore

			cand := Candidate{
				cols:  col,
				rows:  rowIndex,
				cellW: cellWidth,
				cellH: cellHeight,
				score: aspectScore,
			}

			candidates = append(candidates, cand)
		}
	}

	return candidates
}

// gridRound halves numerator, rounding half up. Inputs here are never
// negative.
func gridRound(numerator int) int {
	return (numerator + CenterDivisor/2) / CenterDivisor
}
