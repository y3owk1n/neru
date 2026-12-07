package config

// The values `hints.ui.placement` accepts: where a hint badge sits relative to
// its element. The only declaration (ADR 0007).
//
// overlay.h mirrors them as HINT_PLACEMENT_* macros, checked by
// internal/architecture/hint_placement_vocabulary_test.go.
const (
	// HintPlacementTop draws the badge above, arrow pointing down.
	HintPlacementTop = "top"

	// HintPlacementCenter draws the badge centered, no arrow.
	HintPlacementCenter = "center"

	// HintPlacementBottom draws the badge below, arrow pointing up. The default.
	HintPlacementBottom = "bottom"
)

// HintPlacementDefault is used when the config names no placement.
const HintPlacementDefault = HintPlacementBottom

// HintPlacements returns every accepted `hints.ui.placement` value, in the
// order docs/reference/configuration.md lists them, as a fresh slice.
func HintPlacements() []string {
	return []string{HintPlacementTop, HintPlacementCenter, HintPlacementBottom}
}
