package modes

// defaultCursorFollowSelection says the real cursor follows the selection
// when the activation doesn't say. One default for all modes, since only
// hints, grid and recursive grid reach it (cursorFollowSelector in
// extensions.go, selectionModes in internal/domain/modecmd/flags.go).
const defaultCursorFollowSelection = true

// resolveCursorFollowSelection returns override, or the default when nil.
func resolveCursorFollowSelection(override *bool) bool {
	if override != nil {
		return *override
	}

	return defaultCursorFollowSelection
}
