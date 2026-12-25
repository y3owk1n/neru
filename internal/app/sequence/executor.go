package sequence

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/procattr"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// CommandHandler dispatches one action step. The IPC controller implements it.
type CommandHandler interface {
	HandleCommand(ctx context.Context, cmd ipc.Command) ipc.Response
}

// ExecutorDeps collects what running a sequence needs. Fields are functions or
// one-method interfaces, which keeps this package out of the app's import graph.
type ExecutorDeps struct {
	// Commands dispatches non-exec steps. Nil makes every such step fail.
	Commands CommandHandler

	// Config reads the live config, so a reload between steps takes effect.
	Config func() *config.Config

	// SuppressModifiers runs before a step activates a mode, so modifiers still
	// held from the hotkey don't leak into it. Nil for non-hotkey sequences.
	SuppressModifiers func(source string)

	// BaseContext returns the daemon context steps run under, so shutdown
	// releases a blocking step. A function so the executor can be built first.
	BaseContext func() context.Context

	// Enabled reports whether Neru is running and not paused by `neru stop`.
	// Exec steps skip the command handler, so they check this first. Nil means
	// always enabled.
	Enabled func() bool

	Logger *zap.Logger
}

// Executor runs action sequences. Hotkeys, held-key repeat, --on-exit and the
// "run" command all go through it.
type Executor struct {
	commands          CommandHandler
	config            func() *config.Config
	suppressModifiers func(source string)
	baseContext       func() context.Context
	enabled           func() bool
	logger            *zap.Logger
}

// NewExecutor creates a sequence executor. A nil logger becomes a no-op.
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

// Run executes steps in order under the default policy. CodeChainBail or a
// fatal step (--bail-on-error, or a policy) stops the sequence. Other failures
// are reported and later steps still run.
//
// Steps run under the base context so shutdown releases a blocking step
// (wait_for_mode_exit). Only the depth, hook mark and env come from ctx.
func (e *Executor) Run(ctx context.Context, source string, steps []string) Outcome {
	return e.RunWithPolicy(ctx, source, steps, Policy{})
}

// RunWithPolicy is Run with an explicit failure policy.
func (e *Executor) RunWithPolicy(
	ctx context.Context,
	source string,
	steps []string,
	policy Policy,
) Outcome {
	var outcome Outcome

	depth := Depth(ctx)
	if depth >= MaxDepth {
		// Nothing ran. Executed and FailedIndex stay zero.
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

		// A malformed directive is always fatal.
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

		// The error quotes step arguments, so log only its code. The caller
		// reports the error.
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

// stepName returns a step's first word, the only part a log may carry.
func stepName(step string) string {
	fields := strings.Fields(step)
	if len(fields) == 0 {
		return ""
	}

	return fields[0]
}

// RunAndForget executes a sequence and discards the outcome. For hotkeys and
// held-key repeat, which rely on Run's logging.
func (e *Executor) RunAndForget(source string, steps []string) {
	e.RunAndForgetWithEnv(source, steps, nil)
}

// RunAndForgetWithEnv is RunAndForget with env added to every exec step.
// Used by a mode's --on-exit.
func (e *Executor) RunAndForgetWithEnv(source string, steps []string, env []string) {
	e.Run(WithEnv(e.base(), env), source, steps)
}

// RunMacro runs the named macro's steps as a nested sequence. Nesting lets the
// depth guard stop a self-invoking macro, and failures point at the step as
// written ("macro foo 1 2").
func (e *Executor) RunMacro(ctx context.Context, name string, args []string) error {
	if name == "" {
		return derrors.New(
			derrors.CodeInvalidInput,
			"macro requires a name (e.g. \"macro window_click 100 70\")",
		)
	}

	// Read per call, like other config, so a mid-sequence reload applies to
	// later calls. One call reads and expands its body once.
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

	// A macro marks its own fatal steps. The caller sees its overall failure.
	outcome := e.RunWithPolicy(
		ctx,
		MacroSource(name),
		config.ExpandMacroSteps(body, args),
		Policy{},
	)

	if outcome.Err == nil {
		return nil
	}

	// Keep a bail a bail, so a canceled mode isn't read as a failure.
	code := derrors.CodeActionFailed
	if outcome.Bailed {
		code = derrors.CodeChainBail
	}

	return derrors.Wrapf(outcome.Err, code, "macro %q", name)
}

// step runs one step. A macro call runs the macro, anything else is an action.
func (e *Executor) step(ctx context.Context, source, step string) error {
	name, args, isMacro := config.ParseMacroCall(step)
	if !isMacro {
		return e.action(ctx, source, step)
	}

	return e.RunMacro(ctx, name, args)
}

// action executes an exec or IPC step. ctx holds the nesting depth that the
// IPC handlers' depth guard reads.
func (e *Executor) action(ctx context.Context, source, actionStr string) error {
	actionStr = strings.TrimSpace(actionStr)

	if actionStr == action.PrefixExec || strings.HasPrefix(actionStr, action.PrefixExec+" ") {
		if !isHook(ctx) && e.enabled != nil && !e.enabled() {
			return derrors.New(derrors.CodeExecFailed, "exec step not run while neru is stopped")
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

// entersAMode reports whether a command word enters a mode. Idle doesn't, so
// its chord's modifiers aren't suppressed.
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

	// Output goes to the null device. A background child would inherit a pipe
	// and block the step until it exits.
	commandErr := command.Run()
	if commandErr != nil {
		// Never quote the command. The sequence logs this once.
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

// exitCodeOf returns a failed command's exit status, or -1 when it has none
// (missing shell, timeout, signal).
func exitCodeOf(commandErr error) int {
	if exitErr, ok := errors.AsType[*exec.ExitError](commandErr); ok {
		return exitErr.ExitCode()
	}

	return -1
}

// stepContext builds a step's context: the base context plus the next depth,
// and ctx's hook mark and env.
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

// settings returns the live config, or an empty one if none is wired.
func (e *Executor) settings() *config.Config {
	if e.config == nil {
		return &config.Config{}
	}

	if cfg := e.config(); cfg != nil {
		return cfg
	}

	return &config.Config{}
}
