//go:build windows

package windows

import (
	"context"
	"time"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/motion"
	recursivegridcomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/domain"
)

// Recursive grid depth transition, using the render/motion curve. A goroutine
// paces frames. Each takes renderMu, queues the interpolated cells, and hands
// them to the UI thread through Flush, where unpainted frames coalesce.

// transitionPlan is everything a transition frame paints, resolved at start so
// a later draw can't change it.
type transitionPlan struct {
	zoom         recursivegridcomponent.ZoomPlan
	keyRunes     []rune
	nextKeyRunes []rune
	nextDims     domain.GridDimensions
	style        recursivegridcomponent.Style
	// held fits both ends and is used until the last frame, which uses
	// settled.
	held, settled recursivegridcomponent.FittedSizes
	duration      time.Duration
}

// startTransition paints plan over its duration. Caller holds renderMu and has
// canceled any previous transition.
func (o *winOverlay) startTransition(plan transitionPlan) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	o.transitionCancel = cancel
	o.transitionDone = done

	go o.runTransition(ctx, plan, done)
}

func (o *winOverlay) runTransition(ctx context.Context, plan transitionPlan, done chan struct{}) {
	defer close(done)

	startTime := time.Now()

	for {
		frameStart := time.Now()

		o.renderMu.Lock()

		// Read after locking, so a frame that waited paints the current
		// position.
		rawProgress := min(float64(time.Since(startTime))/float64(plan.duration), 1)

		// A draw that canceled us may have been waiting on this lock.
		select {
		case <-ctx.Done():
			o.renderMu.Unlock()

			return
		default:
		}

		if o.window != nil && o.window.Healthy() {
			cells, pointer, settled := o.zoom.Frame(plan.zoom, rawProgress)
			// The last frame uses the settled sizes.
			sizes := plan.held
			if settled {
				sizes = plan.settled
			}

			o.paintRecursiveGrid(
				cells,
				plan.keyRunes,
				plan.nextKeyRunes,
				plan.nextDims,
				plan.style,
				sizes,
				pointer,
			)
		}

		if rawProgress >= 1 {
			o.transitionCancel = nil
			o.transitionDone = nil
		}

		o.renderMu.Unlock()

		if rawProgress >= 1 {
			return
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(motion.FrameInterval - time.Since(frameStart)):
		}
	}
}

// cancelTransition stops a running transition without waiting. The goroutine
// rechecks the cancel under renderMu, so a caller holding the lock sees no
// more frames. Every draw on this surface calls it first.
func (o *winOverlay) cancelTransition() {
	if o == nil || o.transitionCancel == nil {
		return
	}

	o.transitionCancel()
	o.transitionCancel = nil
	o.transitionDone = nil
}

// forgetTransition cancels a running transition and forgets the last depth,
// so the next recursive grid frame draws in place. Called on clear, resize, and
// every other mode's draw.
func (o *winOverlay) forgetTransition() {
	if o == nil {
		return
	}

	o.cancelTransition()
	o.zoom.Forget()
}
