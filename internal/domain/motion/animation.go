package motion

// MinCursorAnimationDuration is the floor for smooth cursor animations in ms.
// Animators raise shorter ones to it, so the validator rejects a lower
// smooth_cursor.relative_movement_duration.
const MinCursorAnimationDuration = 10

// SmoothCursor is how the cursor animates a move. Durations are in ms. Fields
// match the smooth_cursor table one for one, and config converts directly, so
// a mismatch fails to compile.
type SmoothCursor struct {
	MoveMouseEnabled         bool
	Steps                    int
	MaxDuration              int
	DurationPerPixel         float64
	RelativeMovementDuration int
}

// SmoothScroll is how a scroll animates. Durations are in ms. The fields
// match the smooth_scroll table one for one, as SmoothCursor's do.
type SmoothScroll struct {
	Enabled          bool
	Steps            int
	MaxDuration      int
	DurationPerPixel float64
}

// Animation holds the cursor and scroll settings a platform adapter reads on
// each move.
type Animation struct {
	Cursor SmoothCursor
	Scroll SmoothScroll
}

// AnimationSource returns the current Animation, or false when there is none
// yet. Adapters call it on each move, so a reload applies on the next one.
type AnimationSource func() (Animation, bool)
