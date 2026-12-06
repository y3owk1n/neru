package sequence

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/adapter/platform/procattr"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/modecmd"
)

// CommandHandler dispatches one action step. It is the IPC controller's
// HandleCommand, named here as an interface so the executor depends on the one
// method it calls rather than on the controller.
type CommandHandler interface {
	HandleCommand(ctx context.Context, cmd ipc.Command) ipc.Response
}

// ExecutorDeps collects what running a sequence needs.
//
// Every field is a function or a one-method interface rather than a component,
// which is what keeps this package out of the application's dependency graph.
// The executor drives modes and IPC without importing either.
type ExecutorDeps struct {
	// Commands dispatches a step that is not a shell command. A nil handler
	// makes every such step fail rather than silently succeed.
	Commands CommandHandler

	// Config reads the live configuration. It is a function because a sequence
	// must see a reload that lands between its steps, the same way a scroll
	// step picks up a step size changed mid-sequence.
	Config func() *config.Config

	// SuppressModifiers is called with the triggering source before a step
	// activates a mode, so modifiers still physically held from a hotkey do not
	// leak into that mode. Nil disables the behavior, which is correct for
	// sequences that no hotkey triggered.
	SuppressModifiers func(source string)

	// BaseContext returns the context steps run under. It is the daemon's, so a
	// blocking step is released at shutdown rather than at the caller's whim.
	// It is a function so the executor can be built before the context exists.
	BaseContext func() context.Context

	// Enabled reports whether Neru is running rather than paused by `neru
	// stop`. Every other step is refused by the command handler while paused,
	// but an exec step never reaches it, so a sequence already under way when
	// stop arrives asks here before running one. Nil means always enabled.
	Enabled func() bool

	Logger *zap.Logger
}

// Executor runs action sequences.
//
// This is the only place sequencing is implemented. Global hotkeys, per-mode
// hotkeys, held-key repeat, a mode's --on-exit, and the "run" command all
// funnel through it, so a sequence behaves the same wherever it is written.
type Executor struct {
	commands          CommandHandler
	config            func() *config.Config
	suppressModifiers func(source string)
	baseContext       func() context.Context
	enabled           func() bool
	logger            *zap.Logger
}

// NewExecutor creates a sequence executor. A nil logger is replaced with a
// no-op, matching the rest of the codebase.
func NewExecutor(deps ExecutorDeps) *Executor {
	logger := deps.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	return &Executor{
		commands:          deps.Commands,
		config:            deps.Config,
		suppressModifiers: deps.SuppressModifiers,
		baseContext:       deps.BaseContext,
		enabled:           deps.Enabled,
		logger:            logger.Named("app.sequence"),
	}
}

// Run executes steps in order under the default policy.
//
// A step that reports CodeChainBail stops the sequence. Any other failure is
// reported and the remaining steps still run, unless the step was marked
// fatal, either with the trailing --bail-on-error directive or by a policy
// that marks every step. A fatal step stops the sequence there.
//
// Steps execute against the base context rather than against ctx, so a blocking
// step (wait_for_mode_exit) is still released at shutdown. The nesting depth is
// the only thing carried over from ctx.
func (e *Executor) Run(ctx context.Context, source string, steps []string) Outcome {
	return e.RunWithPolicy(ctx, source, steps, Policy{})
}

// RunWithPolicy is Run with an explicit failure policy, for callers that set
// one for the whole sequence.
func (e *Executor) RunWithPolicy(
	ctx context.Context,
	source string,
	steps []string,
	policy Policy,
) Outcome {
	var outcome Outcome

	depth := Depth(ctx)
	if depth >= MaxDepth {
		// Nothing ran, so there is no step to point at. Executed and
		// FailedIndex stay zero and reporting says the sequence never started.
		outcome.Stopped = true
		outcome.Err = derrors.Newf(
			derrors.CodeInvalidInput,
			"action sequence nested deeper than %d levels",
			MaxDepth,
		)

		e.logger.Warn("Action sequence nested too deeply",
			zap.String("source", source),
			zap.Int("depth", depth))

		return outcome
	}

	stepCtx := e.stepContext(ctx, depth)

	for _, step := range steps {
		trimmedStep := strings.TrimSpace(step)
		if trimmedStep == "" {
			continue
		}

		dispatchStep, stepIsFatal, directiveErr := splitBailOnError(trimmedStep)
		stepIsFatal = stepIsFatal || policy.StopOnError

		outcome.Executed++

		stepErr := directiveErr
		if stepErr == nil {
			stepErr = e.step(stepCtx, source, dispatchStep)
		}

		if stepErr == nil {
			continue
		}

		bailed := derrors.IsCode(stepErr, derrors.CodeChainBail)

		// A malformed directive is always fatal. The step never ran, and
		// carrying on would act on a sequence the author did not write.
		if bailed || stepIsFatal || directiveErr != nil {
			outcome.Bailed = bailed
			outcome.Stopped = true
			outcome.Err = stepErr
			outcome.FailedStep = trimmedStep
			outcome.FailedIndex = outcome.Executed

			if bailed {
				e.logger.Debug("Action sequence bailed",
					zap.String("source", source),
					zap.Int("step", outcome.Executed))
			} else {
				e.logger.Warn("Action sequence stopped at a failed step",
					zap.String("source", source),
					zap.String("action", stepName(trimmedStep)),
					zap.Int("step", outcome.Executed),
					zap.String("code", string(derrors.GetCode(stepErr))))
			}

			return outcome
		}

		// The error carries the step's reply, which quotes the step's arguments,
		// such as an exec command line, a fed key or a config value. The caller
		// reports the error. The log keeps only its code.
		e.logger.Warn("Action sequence step failed",
			zap.String("source", source),
			zap.String("action", stepName(trimmedStep)),
			zap.Int("step", outcome.Executed),
			zap.String("code", string(derrors.GetCode(stepErr))))

		if outcome.Err == nil {
			outcome.Err = stepErr
			outcome.FailedStep = trimmedStep
			outcome.FailedIndex = outcome.Executed
		}
	}

	return outcome
}

// stepName returns the first word of a step, the only part a log may carry. The
// rest is config content, and for an exec step it is a shell command line.
func stepName(step string) string {
	fields := strings.Fields(step)
	if len(fields) == 0 {
		return ""
	}

	return fields[0]
}

// RunAndForget executes a sequence and discards the outcome. It is the entry
// point for callers that have nobody to report to, hotkeys and held-key
// repeat, both of which rely on the logging Run already does.
func (e *Executor) RunAndForget(source string, steps []string) {
	e.RunAndForgetWithEnv(source, steps, nil)
}

// RunAndForgetWithEnv is RunAndForget with env added to the environment of
// every exec step, as WithEnv adds it. A mode's --on-exit runs through it.
func (e *Executor) RunAndForgetWithEnv(source string, steps []string, env []string) {
	e.Run(WithEnv(e.base(), env), source, steps)
}

// RunMacro runs the named macro's steps as a nested sequence.
//
// Running it nested rather than splicing its steps into the caller does two
// things. The depth guard sees the nesting, so a macro that invokes itself is
// stopped like any other runaway sequence. And the caller reports
// failures against the step the author actually wrote ("macro foo 1 2") rather
// than against an expanded position they never saw.
func (e *Executor) RunMacro(ctx context.Context, name string, args []string) error {
	if name == "" {
		return derrors.New(
			derrors.CodeInvalidInput,
			"macro requires a name (e.g. \"macro window_click 100 70\")",
		)
	}

	// The table is read when the call runs, not pinned for the whole sequence,
	// which is how every other step reads configuration. A scroll step takes
	// the step size current at the time it fires. A reload mid-sequence
	// therefore affects the calls after it, and a macro deleted by that reload
	// fails here rather than running a definition the config no longer has.
	// One body is read once and expanded once, so a single call is always
	// internally consistent.
	body, defined := e.settings().Macros[name]
	if !defined {
		return derrors.Newf(derrors.CodeInvalidInput, "no macro named %q", name)
	}

	if arity := config.MacroArity(body); len(args) != arity {
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"macro %q takes %d argument(s), got %d",
			name,
			arity,
			len(args),
		)
	}

	// The nested sequence starts with its own policy. A macro decides for
	// itself which of its steps are fatal, and its overall failure is what the
	// caller sees.
	outcome := e.RunWithPolicy(
		ctx,
		MacroSource(name),
		config.ExpandMacroSteps(body, args),
		Policy{},
	)

	if outcome.Err == nil {
		return nil
	}

	// A bail inside a macro has to keep its meaning on the way out, or the
	// caller would treat a canceled mode as an ordinary failure.
	code := derrors.CodeActionFailed
	if outcome.Bailed {
		code = derrors.CodeChainBail
	}

	return derrors.Wrapf(outcome.Err, code, "macro %q", name)
}

// step runs one step of a sequence. A macro invocation expands to the sequence
// it names, and anything else is dispatched as an action.
func (e *Executor) step(ctx context.Context, source, step string) error {
	name, args, isMacro := config.ParseMacroCall(step)
	if !isMacro {
		return e.action(ctx, source, step)
	}

	return e.RunMacro(ctx, name, args)
}

// action executes a single action step, which can be either a shell command or
// an IPC command. ctx carries the sequence's nesting depth into the IPC
// handlers, so a step that starts another sequence can be stopped before it
// recurses without bound.
func (e *Executor) action(ctx context.Context, source, actionStr string) error {
	actionStr = strings.TrimSpace(actionStr)

	if actionStr == action.PrefixExec || strings.HasPrefix(actionStr, action.PrefixExec+" ") {
		if !isHook(ctx) && e.enabled != nil && !e.enabled() {
			return derrors.New(derrors.CodeExecFailed, "neru is stopped; exec step not run")
		}

		return e.shell(ctx, source, actionStr)
	}

	actionParts := config.SplitStepArgs(actionStr)
	actionStr = actionParts[0]
	params := actionParts[1:]

	if e.suppressModifiers != nil && entersAMode(actionStr) {
		e.suppressModifiers(source)
	}

	if e.commands == nil {
		return derrors.New(derrors.CodeInternal, "no command handler")
	}

	ipcResponse := e.commands.HandleCommand(ctx, ipc.Command{Action: actionStr, Args: params})
	if !ipcResponse.Success {
		if ipcResponse.Code == ipc.CodeChainBail {
			return derrors.New(derrors.CodeChainBail, ipcResponse.Message)
		}

		return derrors.New(derrors.CodeIPCFailed, ipcResponse.Message)
	}

	e.logger.Debug(
		"Action step executed",
		zap.String("source", source),
		zap.String("action", actionStr),
	)

	return nil
}

// entersAMode reports whether a command word enters a mode, as opposed to
// leaving one. Idle is a mode command too, and the modifiers of the chord that
// left need no suppressing.
func entersAMode(word string) bool {
	mode, isMode := modecmd.LookupMode(word)

	return isMode && mode != domain.ModeIdle
}

// shell executes an "exec ..." step through the configured shell.
func (e *Executor) shell(ctx context.Context, source, actionStr string) error {
	cmdString := strings.TrimSpace(strings.TrimPrefix(actionStr, action.PrefixExec))
	if cmdString == "" {
		return derrors.New(derrors.CodeInvalidInput, "empty command")
	}

	execCtx, cancel := context.WithTimeout(ctx, domain.ShellCommandTimeout)
	defer cancel()

	argv := append(e.settings().General.ShellCommand(runtime.GOOS), cmdString)

	command := exec.CommandContext(execCtx, argv[0], argv[1:]...) //nolint:gosec
	procattr.HideConsole(command)

	if env := execEnv(ctx); len(env) > 0 {
		command.Env = append(os.Environ(), env...)
	}

	// Output goes to the null device, not a pipe. A background child inherits
	// the pipe, so reading it would block the step until the child exits and
	// keep everything the child prints in memory.
	commandErr := command.Run()
	if commandErr != nil {
		// Never the command, which is config content. The sequence that ran the
		// step logs this once.
		return derrors.Wrapf(
			commandErr,
			derrors.CodeInternal,
			"exec step failed (exit code %d)",
			exitCodeOf(commandErr),
		)
	}

	e.logger.Debug(
		"Exec step completed",
		zap.String("source", source),
		zap.Int("cmd_length", len(cmdString)),
	)

	return nil
}

// exitCodeOf reports the exit status behind a failed command, or -1 when the
// command never ran far enough to have one (a missing shell, a timeout, a
// signal). It exists so the failure error can be specific about *how* the step
// failed without quoting anything the command said.
func exitCodeOf(commandErr error) int {
	if exitErr, ok := errors.AsType[*exec.ExitError](commandErr); ok {
		return exitErr.ExitCode()
	}

	return -1
}

// stepContext builds the context each step of a sequence runs under: the base
// context, so shutdown releases a step that blocks, carrying the next depth,
// the hook ctx belongs to, if any, and the environment ctx adds.
func (e *Executor) stepContext(ctx context.Context, depth int) context.Context {
	stepCtx := WithDepth(e.base(), depth+1)

	if isHook(ctx) {
		stepCtx = context.WithValue(stepCtx, hookKey{}, true)
	}

	if env := execEnv(ctx); env != nil {
		stepCtx = WithEnv(stepCtx, env)
	}

	return stepCtx
}

// base returns the daemon context, or a background one before it exists.
func (e *Executor) base() context.Context {
	if e.baseContext == nil {
		return context.Background()
	}

	if ctx := e.baseContext(); ctx != nil {
		return ctx
	}

	return context.Background()
}

// settings returns the live configuration, or an empty one if no reader was
// wired, so a missing dependency degrades instead of panicking.
func (e *Executor) settings() *config.Config {
	if e.config == nil {
		return &config.Config{}
	}

	if cfg := e.config(); cfg != nil {
		return cfg
	}

	return &config.Config{}
}
