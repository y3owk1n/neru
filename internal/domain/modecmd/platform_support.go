package modecmd

import "github.com/y3owk1n/neru/v2/internal/domain/parity"

// PlatformSupport declares the platforms each mode flag does something on.
// TestModeFlagPlatforms fails when a flag is missing
// (ADR 0013). All flags work on all platforms today. Give a flag a narrower
// column when it needs one.
func PlatformSupport() parity.Declaration {
	return parity.Everywhere(parity.KindModeFlag,
		FlagAction.String(),
		FlagModifier.String(),
		FlagOnExit.String(),
		FlagRepeat.String(),
		FlagToggle.String(),
		FlagSearch.String(),
		FlagHideOnEmptySearch.String(),
		FlagConfirmOnLabel.String(),
		FlagExitOnUnmatched.String(),
		FlagRole.String(),
		FlagText.String(),
		FlagStrategy.String(),
		FlagSplitWord.String(),
		FlagCaptureScope.String(),
		FlagLabelDirection.String(),
		FlagTargets.String(),
		FlagNoSubgrid.String(),
		FlagZoomToDepth.String(),
		FlagCursorSelectionMode.String(),
	)
}
