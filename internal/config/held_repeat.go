package config

import (
	"math"
	"slices"
	"time"

	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/motion"
)

// HeldRepeatActionName returns the name of a lone "action <name> ..." binding, or "".
func HeldRepeatActionName(actions []string) string {
	if len(actions) != 1 {
		return ""
	}

	parts := SplitStepArgs(actions[0])
	if len(parts) < 2 || parts[0] != action.PrefixAction {
		return ""
	}

	return parts[1]
}

// AccelAppliesTo reports whether the named action is in the acceleration allowlist.
func (c HeldRepeatConfig) AccelAppliesTo(name string) bool {
	return c.AccelEnabled && slices.Contains(c.AccelTargets, name)
}

// HeldMotion reports whether a held binding glides, with its direction and
// step length. Only a lone move_mouse_relative with non-zero --dx/--dy
// qualifies, while held_repeat.enabled is set. Flags parse like the executor
// parses them.
func (c HeldRepeatConfig) HeldMotion(actions []string) (motion.Direction, float64, bool) {
	if !c.Enabled || action.Name(HeldRepeatActionName(actions)) != action.NameMoveMouseRelative {
		return motion.Direction{}, 0, false
	}

	deltaX, deltaY, ok := action.ParseDeltaFlags(SplitStepArgs(actions[0]))
	if !ok {
		return motion.Direction{}, 0, false
	}

	dir := motion.FromDelta(deltaX, deltaY)
	if dir.IsZero() {
		return motion.Direction{}, 0, false
	}

	return dir, math.Hypot(float64(deltaX), float64(deltaY)), true
}

// Ramp returns the glide speed for the integrator. One step per interval,
// climbing per the accel options. With accel_enabled off the multiplier is 1.
func (c HeldRepeatConfig) Ramp() motion.Ramp {
	ramp := motion.Ramp{
		Interval:   time.Duration(c.Interval) * time.Millisecond,
		Multiplier: 1,
	}

	if c.AccelAppliesTo(string(action.NameMoveMouseRelative)) {
		ramp.Multiplier = c.AccelMaxMultiplier
		ramp.Duration = time.Duration(c.AccelRampMs) * time.Millisecond
	}

	return ramp
}
