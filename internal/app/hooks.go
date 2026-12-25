package app

import (
	"slices"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/sequence"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/event"
)

const (
	// hookEventBuffer is how many events the runner buffers while busy. The
	// loop never blocks for long, so filling it takes a huge burst.
	hookEventBuffer = 64

	// hookStopTimeout bounds the wait for hooks at shutdown. The root context
	// is canceled by then, so this only catches steps that ignore it.
	hookStopTimeout = time.Second
)

// hookRunner runs the [hooks] steps for each bus event. One goroutine reads
// the bus, plus at most one per running hook, so a hook never overlaps
// itself.
type hookRunner struct {
	stop     func()
	loopDone chan struct{}
	running  sync.WaitGroup

	mu    sync.Mutex
	hooks map[event.Name]*hookState
}

// hookState tracks one hook between events.
type hookState struct {
	busy bool
	// Events in (from, to] were raised while the hook last ran, so they don't
	// start it again.
	from, to uint64
}

// startHooks subscribes the hook runner to the bus. Call it before the app
// watcher starts so the first focus change is heard.
func (a *App) startHooks() {
	events, stop := a.events.Subscribe(hookEventBuffer)

	a.hookRunner = &hookRunner{
		stop:     stop,
		loopDone: make(chan struct{}),
		hooks:    make(map[event.Name]*hookState),
	}

	go a.runHooks(a.hookRunner, events)
}

// stopHooks ends the subscription and waits up to hookStopTimeout for
// running hooks.
func (a *App) stopHooks() {
	runner := a.hookRunner
	if runner == nil {
		return
	}

	runner.stop()
	<-runner.loopDone

	done := make(chan struct{})

	go func() {
		runner.running.Wait()
		close(done)
	}()

	timer := time.NewTimer(hookStopTimeout)
	defer timer.Stop()

	select {
	case <-done:
	case <-timer.C:
		a.logger.Warn("Timed out waiting for hooks to finish",
			zap.Duration("waited", hookStopTimeout))
	}
}

func (a *App) runHooks(runner *hookRunner, events <-chan event.Event) {
	defer close(runner.loopDone)

	for evt := range events {
		if evt.Dropped > 0 {
			a.logger.Warn("Hook runner missed events",
				zap.Uint64("dropped", evt.Dropped))
		}

		// Shutting down, so buffered events start nothing. runQuitHook runs
		// the quit hook.
		if a.ctx.Err() != nil || evt.Name == event.Quit {
			continue
		}

		steps := a.configSnapshot().Hooks.Steps(evt.Name)
		if len(steps) == 0 {
			continue
		}

		if !a.hookMayRun(evt.Name) {
			continue
		}

		if !runner.claim(evt) {
			a.logger.Debug("Hook skipped while it was running",
				zap.String("event", string(evt.Name)),
				zap.Uint64("seq", evt.Seq))

			continue
		}

		runner.running.Go(func() {
			if evt.Name == event.Enable {
				a.awaitResume()
			}

			ctx := sequence.WithHook(a.ctx, evt.Env())
			a.executeActionSequenceWithPolicy(
				ctx,
				config.HookField(evt.Name),
				steps,
				sequence.Policy{},
			)

			runner.finish(evt.Name, a.events.Seq())
		})
	}
}

// hookMayRun reports whether the hook for name runs now. While paused only
// pause, resume, ready, quit and mode exit hooks run. The only exit while
// paused is the mode the pause closed.
func (a *App) hookMayRun(name event.Name) bool {
	switch name {
	case event.Enable, event.Disable, event.ModeExit, event.Ready, event.Quit:
		return true
	case event.ModeEnter, event.Select, event.AppFocus, event.ConfigReload,
		event.MissionControlActivated, event.MissionControlDeactivated,
		event.ScrollInvert, event.ScreenShareHide, event.CursorSave,
		event.CursorRestore, event.StickyModifiers, event.MonitorMove,
		event.ScreenChange:
		return a.appState.IsEnabled()
	}

	return false
}

// runQuitHook publishes quit and runs the quit hook's exec steps before the
// root context is canceled. The runner skips quit, so it runs once. No quit
// if hooks never started.
//
// Exec steps only. On macOS shutdown runs on the main thread after the Cocoa
// loop stops, so a step waiting on the main queue would hang.
//
// A timer bounds the wait, since steps run on the daemon's context
// (sequence.Executor.stepContext).
func (a *App) runQuitHook() {
	if a.hookRunner == nil {
		return
	}

	evt := event.Event{Name: event.Quit}
	a.events.Publish(evt)

	steps := slices.DeleteFunc(
		slices.Clone(a.configSnapshot().Hooks.Steps(event.Quit)),
		func(step string) bool { return !action.IsExecStep(step) },
	)
	if len(steps) == 0 {
		return
	}

	done := make(chan struct{})

	go func() {
		defer close(done)

		a.executeActionSequenceWithPolicy(
			sequence.WithHook(a.ctx, evt.Env()),
			config.HookField(event.Quit),
			steps,
			sequence.Policy{},
		)
	}()

	timer := time.NewTimer(hookStopTimeout)
	defer timer.Stop()

	select {
	case <-done:
	case <-timer.C:
		a.logger.Warn("Timed out waiting for the quit hook",
			zap.Duration("waited", hookStopTimeout))
	}
}

// awaitResume waits for a resume in progress to apply. Resume publishes
// before the state flips (setEnabledLocked), so its hook waits here.
//
// Locking enabledMu is just a barrier. Runs on the hook goroutine, so a stuck
// resume at shutdown falls under hookStopTimeout.
func (a *App) awaitResume() {
	a.enabledMu.Lock()
	a.enabledMu.Unlock() //nolint:staticcheck // a barrier: wait for the resume to apply
}

// claim marks evt's hook running, unless it already is or evt was raised
// while it last ran.
func (r *hookRunner) claim(evt event.Event) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	state, known := r.hooks[evt.Name]
	if !known {
		state = &hookState{}
		r.hooks[evt.Name] = state
	}

	if state.busy || (evt.Seq > state.from && evt.Seq <= state.to) {
		return false
	}

	state.busy = true
	state.from = evt.Seq

	return true
}

// finish marks name's hook stopped. lastSeq is the last event published
// while it ran.
func (r *hookRunner) finish(name event.Name, lastSeq uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	state := r.hooks[name]
	state.busy = false
	state.to = lastSeq
}
