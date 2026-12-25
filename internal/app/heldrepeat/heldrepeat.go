// Package heldrepeat drives the repeat-while-held loop shared by both hotkey paths.
package heldrepeat

import (
	"context"
	"time"

	"github.com/y3owk1n/neru/v2/internal/config"
)

// Run blocks, repeating actions until ctx is canceled. The caller dispatches
// the first press, since the two call sites differ on whether it already fired.
func Run(
	ctx context.Context,
	cfg config.HeldRepeatConfig,
	actions []string,
	dispatch func([]string),
) {
	initialTimer := time.NewTimer(time.Duration(cfg.InitialDelay) * time.Millisecond)
	defer initialTimer.Stop()

	select {
	case <-ctx.Done():
		return
	case <-initialTimer.C:
	}

	ticker := time.NewTicker(time.Duration(cfg.Interval) * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			dispatch(actions)
		}
	}
}
