package sequence

import (
	"slices"
	"strings"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// BailOnErrorFlag marks a step fatal, so its failure stops the sequence. The
// executor strips it before dispatching the step.
const BailOnErrorFlag = "--bail-on-error"

// Outcome reports what an action sequence did. The "run" command turns it into
// a response. Hotkeys ignore it and rely on the executor's logging.
type Outcome struct {
	// Err is the error that stopped the sequence, else the first step error.
	Err error
	// FailedStep is the step text that produced Err.
	FailedStep string
	// FailedIndex is FailedStep's 1-based position. It differs from Executed
	// when later steps ran after a non-fatal failure.
	FailedIndex int
	// Executed counts steps reached, including one that failed, bailed, or was
	// rejected before it ran.
	Executed int
	// Bailed reports whether a step returned CodeChainBail, which marks a
	// canceled mode. It isn't a fault.
	Bailed bool
	// Stopped reports whether the sequence ended early through a bail or a
	// fatal failure.
	Stopped bool
}

// Policy describes how a sequence treats a failing step. Nested "run" steps
// have their own policy. A nested failure is still returned to the outer
// sequence, and an outer stop-on-error stops there.
type Policy struct {
	// StopOnError makes every step fatal. Set by "run --stop-on-error".
	StopOnError bool
}

// splitBailOnError strips a trailing bail-on-error directive from a step. Only
// the final unquoted token counts, so
// `exec sh -c "echo --bail-on-error"` and `exec printf '--bail-on-error'` pass
// through untouched. The directive anywhere else is an error, since the
// action's flag parser would report it without naming the flag.
func splitBailOnError(step string) (string, bool, error) {
	step = strings.TrimSpace(step)

	// Fast path. This runs for every step, including on key press.
	if !strings.Contains(step, BailOnErrorFlag) {
		return step, false, nil
	}

	tokens := config.SplitStepArgs(step)
	if len(tokens) < 2 { //nolint:mnd // a lone directive is not a step.
		return step, false, nil
	}

	if tokens[len(tokens)-1] == BailOnErrorFlag {
		// Quoted, so it's an argument.
		if !strings.HasSuffix(step, BailOnErrorFlag) {
			return step, false, nil
		}

		return strings.TrimSpace(strings.TrimSuffix(step, BailOnErrorFlag)), true, nil
	}

	if slices.Contains(tokens, BailOnErrorFlag) {
		return step, false, derrors.Newf(
			derrors.CodeInvalidInput,
			"%s must come last in a step",
			BailOnErrorFlag,
		)
	}

	return step, false, nil
}

// MacroSource returns a macro's log name, written as in the config.
func MacroSource(name string) string {
	return config.MacroCommand + " " + name
}
