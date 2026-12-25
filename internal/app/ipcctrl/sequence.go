package ipcctrl

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/app/sequence"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
)

// sequenceRunner runs action steps under a failure policy and reports the
// outcome. Injected so the IPC layer doesn't reach into the App.
type sequenceRunner func(
	ctx context.Context,
	source string,
	steps []string,
	policy sequence.Policy,
) sequence.Outcome

// macroRunner runs one named macro, the same call a "macro" step makes. It
// takes the arguments split, as the CLI sends them, so they skip a quoting
// round trip.
type macroRunner func(ctx context.Context, name string, args []string) error

// stopOnErrorFlag makes every step of a run fatal.
const stopOnErrorFlag = "--stop-on-error"

// handleMacro runs the macro named by the first argument with the rest as its
// arguments, passed through as given so spaces and quotes survive.
func (c *Controller) handleMacro(ctx context.Context, cmd ipc.Command) ipc.Response {
	if len(cmd.Args) == 0 || strings.TrimSpace(cmd.Args[0]) == "" {
		return refuseAction("macro requires a name (e.g., neru macro window_click)")
	}

	if c.ExecuteMacro == nil {
		return failAction("macros are not available")
	}

	// Trim only the name. Trimming or dropping arguments would change them or
	// shift later ones onto the wrong placeholder.
	name, macroArgs := strings.TrimSpace(cmd.Args[0]), cmd.Args[1:]

	c.Logger.Debug("Running macro", zap.Int("arg_count", len(macroArgs)))

	macroErr := c.ExecuteMacro(ctx, name, macroArgs)
	if macroErr == nil {
		return succeed(fmt.Sprintf("ran macro %q", name))
	}

	return failWith(macroFailureCode(macroErr), macroErr.Error())
}

// macroFailureCode maps a macro failure to its IPC code. A bail is a canceled
// mode. An invalid call (unknown macro, wrong argument count) differs from a
// step that ran and failed.
func macroFailureCode(err error) string {
	switch {
	case derrors.IsCode(err, derrors.CodeChainBail):
		return ipc.CodeChainBail
	case derrors.IsCode(err, derrors.CodeInvalidInput):
		return ipc.CodeInvalidInput
	default:
		return ipc.CodeActionFailed
	}
}

// handleRun executes the steps carried by the command, in order.
func (c *Controller) handleRun(ctx context.Context, cmd ipc.Command) ipc.Response {
	args, policy := splitSequencePolicy(cmd.Args)

	steps := nonBlankSteps(args)
	if len(steps) == 0 {
		return refuseAction(
			"run requires at least one action step (e.g., neru run 'action left_click' hints)",
		)
	}

	if c.ExecuteSequence == nil {
		return failAction("action sequences are not available")
	}

	c.Logger.Debug("Running action sequence", zap.Int("step_count", len(steps)))

	outcome := c.ExecuteSequence(ctx, domain.CommandRun, steps, policy)

	switch {
	case outcome.FailedIndex == 0 && outcome.Err != nil:
		// Refused before any step ran. Today only nesting too deep does this.
		return refuseAction("sequence did not run: " + outcome.Err.Error())
	case outcome.Bailed:
		return failWith(ipc.CodeChainBail, fmt.Sprintf(
			"sequence stopped at step %d (%s): %s",
			outcome.FailedIndex,
			outcome.FailedStep,
			outcome.Err,
		))
	case outcome.Stopped:
		// Later steps didn't run, unlike the case below.
		return failAction(fmt.Sprintf(
			"sequence stopped at step %d (%s): %s",
			outcome.FailedIndex,
			outcome.FailedStep,
			outcome.Err,
		))
	case outcome.Err != nil:
		// Say later steps ran only if there were any.
		tail := ""
		if outcome.Executed > outcome.FailedIndex {
			tail = ", later steps still ran"
		}

		return failAction(fmt.Sprintf(
			"step %d (%s) failed%s: %s",
			outcome.FailedIndex,
			outcome.FailedStep,
			tail,
			outcome.Err,
		))
	default:
		return succeed(fmt.Sprintf("ran %d step(s)", outcome.Executed))
	}
}

// splitSequencePolicy pulls the policy flags out of the steps.
func splitSequencePolicy(args []string) ([]string, sequence.Policy) {
	var policy sequence.Policy

	remaining := make([]string, 0, len(args))

	for _, arg := range args {
		if strings.TrimSpace(arg) == stopOnErrorFlag {
			policy.StopOnError = true

			continue
		}

		remaining = append(remaining, arg)
	}

	return remaining, policy
}

// nonBlankSteps trims each step and drops empty ones.
func nonBlankSteps(args []string) []string {
	steps := make([]string, 0, len(args))

	for _, arg := range args {
		trimmed := strings.TrimSpace(arg)
		if trimmed == "" {
			continue
		}

		steps = append(steps, trimmed)
	}

	return steps
}
