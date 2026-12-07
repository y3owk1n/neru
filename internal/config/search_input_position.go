package config

// The values `hints.search_input_ui.position` accepts, the screen corner or
// edge the hints search box anchors to. The validator, its error message and
// the renderer all read this one list (ADR 0007).
const (
	// SearchInputPositionTopLeft anchors the box to the top left corner. The
	// offsets are its position.
	SearchInputPositionTopLeft = "top_left"

	// SearchInputPositionTopCenter centers the box horizontally along the top
	// edge.
	SearchInputPositionTopCenter = "top_center"

	// SearchInputPositionTopRight anchors the box to the top right corner.
	SearchInputPositionTopRight = "top_right"

	// SearchInputPositionCenter centers the box on both axes.
	SearchInputPositionCenter = "center"

	// SearchInputPositionBottomLeft anchors the box to the bottom left corner.
	SearchInputPositionBottomLeft = "bottom_left"

	// SearchInputPositionBottomCenter centers the box horizontally along the
	// bottom edge. This is the default.
	SearchInputPositionBottomCenter = "bottom_center"

	// SearchInputPositionBottomRight anchors the box to the bottom right
	// corner.
	SearchInputPositionBottomRight = "bottom_right"
)

// SearchInputPositionDefault is the shipped anchor. It lives in the defaults.
// The validator refuses an unset value and applies no fallback, unlike
// `hints.ui.placement`.
const SearchInputPositionDefault = SearchInputPositionBottomCenter

// SearchInputPositions returns every accepted `hints.search_input_ui.position`
// value, in docs/reference/configuration.md order. Each call returns a fresh
// slice.
func SearchInputPositions() []string {
	return []string{
		SearchInputPositionTopLeft,
		SearchInputPositionTopCenter,
		SearchInputPositionTopRight,
		SearchInputPositionCenter,
		SearchInputPositionBottomLeft,
		SearchInputPositionBottomCenter,
		SearchInputPositionBottomRight,
	}
}
