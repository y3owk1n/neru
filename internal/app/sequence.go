package app

import (
	"context"

	"github.com/y3owk1n/neru/v2/internal/app/keybinding"
	"github.com/y3owk1n/neru/v2/internal/app/sequence"
)

// newSequenceExecutor builds the executor. Dependencies go in as functions
// or small interfaces, so it can be tested without the App.
func (a *App) newSequenceExecutor() *sequence.Executor {
	// Avoid a typed nil, which would pass the executor's nil check.
	var commands sequence.CommandHandler
	if a.ipcController != nil {
		commands = a.ipcController
	}

	return sequence.NewExecutor(sequence.ExecutorDeps{
		Commands:    commands,
		Config:      a.configSnapshot,
		BaseContext: func() context.Context { return a.ctx },
		Enabled:     a.appState.IsEnabled,
		// A step that opens a mode must ignore modifiers still held from its
		// hotkey, or the new mode reads them as pressed on purpose.
		SuppressModifiers: func(source string) {
			if a.modes == nil {
				return
			}

			a.modes.SuppressModifiersUntilReleased(keybinding.ModifiersFromKey(source))
		},
		Logger: a.logger,
	})
}

// sequences returns the executor, building one if startup hasn't. Cheap.
func (a *App) sequences() *sequence.Executor {
	if a.sequenceExecutor != nil {
		return a.sequenceExecutor
	}

	return a.newSequenceExecutor()
}

// executeActionSequenceWithPolicy runs steps in order under policy and
// returns the outcome.
func (a *App) executeActionSequenceWithPolicy(
	ctx context.Context,
	source string,
	steps []string,
	policy sequence.Policy,
) sequence.Outcome {
	return a.sequences().RunWithPolicy(ctx, source, steps, policy)
}

// executeMacro runs the named macro's steps as a nested sequence.
func (a *App) executeMacro(ctx context.Context, name string, args []string) error {
	return a.sequences().RunMacro(ctx, name, args)
}

// runActionSequence runs a sequence and discards the outcome, for hotkeys and
// held key repeat.
func (a *App) runActionSequence(source string, steps []string) {
	a.sequences().RunAndForget(source, steps)
}

// runActionSequenceWithEnv is runActionSequence with env added to every exec
// step. A mode's --on-exit sees its selection this way.
func (a *App) runActionSequenceWithEnv(source string, steps []string, env []string) {
	a.sequences().RunAndForgetWithEnv(source, steps, env)
}
