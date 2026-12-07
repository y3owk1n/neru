package action

import "github.com/y3owk1n/neru/internal/domain/parity"

// Why an action's platform column is narrower than every platform.
const (
	noteCursorVisibility = "Windows has no equivalent, and a Wayland client may not hide another " +
		"client's cursor (Wayland is the main Linux stack)"
)

// PlatformSupport declares, for every action name, the platforms where it does
// something in a binding. Actions supported everywhere are listed too, and
// TestActionPlatforms checks that. See
// docs/adr/0013-parity-is-measured-in-words-not-subsystems.md.
func PlatformSupport() parity.Declaration {
	return parity.Join(
		parity.On(parity.KindAction, parity.Platforms{parity.Darwin}, noteCursorVisibility,
			string(NameHideCursor),
			string(NameShowCursor),
		),

		parity.Everywhere(parity.KindAction,
			string(NameFeed),
			string(NameScrollLeft),
			string(NameScrollRight),
			string(NameLeftClick),
			string(NameRightClick),
			string(NameMiddleClick),
			string(NameLeftMouseDown),
			string(NameLeftMouseUp),
			string(NameMouseDown),
			string(NameMouseUp),
			string(NameRightMouseDown),
			string(NameRightMouseUp),
			string(NameMiddleMouseDown),
			string(NameMiddleMouseUp),
			string(NameLeftMouseToggle),
			string(NameRightMouseToggle),
			string(NameMiddleMouseToggle),
			string(NameMoveMouse),
			string(NameMoveMouseRelative),
			string(NameScroll),
			string(NameReset),
			string(NameBackspace),
			string(NameMoveCell),
			string(NameBisect),
			string(NameWaitForModeExit),
			string(NameSaveCursorPos),
			string(NameRestoreCursorPos),
			string(NameScrollUp),
			string(NameScrollDown),
			string(NameMoveMonitor),
			string(NameGoTop),
			string(NameGoBottom),
			string(NamePageUp),
			string(NamePageDown),
			string(NameSleep),
			string(NameCycleHint),
			string(NameSearchHints),
			string(NameRefreshHints),
			string(NameSessionAction),
			string(NameCopyText),
			string(NameSnap),
		),
	)
}
