package sequence_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/app/sequence"
	"github.com/y3owk1n/neru/v2/internal/config"
)

const (
	failureMessage = "boom"
	bailMessage    = "mode exited without selection"

	stepOne   = "step one"
	stepTwo   = "step two"
	stepThree = "step three"
)

// stepRecorder is the command handler the executor dispatches to. It records
// every step and decides each reply.
type stepRecorder struct {
	respond func(ctx context.Context, step string) ipc.Response
	steps   []string
	mu      sync.Mutex
}

func (r *stepRecorder) HandleCommand(ctx context.Context, cmd ipc.Command) ipc.Response {
	step := strings.TrimSpace(cmd.Action + " " + strings.Join(cmd.Args, " "))

	r.mu.Lock()
	r.steps = append(r.steps, step)
	r.mu.Unlock()

	if r.respond == nil {
		return ipc.Response{Success: true, Message: "ok", Code: ipc.CodeOK}
	}

	return r.respond(ctx, step)
}

func (r *stepRecorder) recorded() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.steps)
}

// newStepExecutor builds an executor that dispatches every step to the
// recorder, under a config that defines the given macros.
func newStepExecutor(recorder *stepRecorder, macros map[string][]string) *sequence.Executor {
	cfg := config.DefaultConfig()

	table := make(map[string]config.StringOrStringArray, len(macros))
	for name, steps := range macros {
		table[name] = steps
	}

	cfg.Macros = table

	return sequence.NewExecutor(sequence.ExecutorDeps{
		Commands:    recorder,
		Config:      func() *config.Config { return cfg },
		BaseContext: context.Background,
	})
}

func TestExecutor_BlankSteps(t *testing.T) {
	recorder := &stepRecorder{}
	executor := newStepExecutor(recorder, nil)

	outcome := executor.Run(
		context.Background(),
		"test",
		[]string{"", stepOne, "   ", stepTwo},
	)

	if outcome.Executed != 2 {
		t.Fatalf("executed = %d, want 2 (blank steps should not count)", outcome.Executed)
	}

	want := []string{stepOne, stepTwo}
	if got := recorder.recorded(); !slices.Equal(got, want) {
		t.Fatalf("dispatched %v, want %v", got, want)
	}
}

func TestExecutor_StopsOnBail(t *testing.T) {
	recorder := &stepRecorder{
		respond: func(_ context.Context, step string) ipc.Response {
			if step == stepTwo {
				return ipc.Response{
					Success: false,
					Message: bailMessage,
					Code:    ipc.CodeChainBail,
				}
			}

			return ipc.Response{Success: true, Code: ipc.CodeOK}
		},
	}
	executor := newStepExecutor(recorder, nil)

	outcome := executor.Run(
		context.Background(),
		"test",
		[]string{stepOne, stepTwo, stepThree},
	)

	if !outcome.Bailed {
		t.Fatal("outcome.Bailed = false, want true")
	}

	if outcome.Executed != 2 || outcome.FailedIndex != 2 {
		t.Fatalf("executed = %d, failedIndex = %d, want 2 and 2",
			outcome.Executed, outcome.FailedIndex)
	}

	want := []string{stepOne, stepTwo}
	if got := recorder.recorded(); !slices.Equal(got, want) {
		t.Fatalf("dispatched %v, want %v (a bail must stop the sequence)", got, want)
	}
}

func TestExecutor_ContinuesAfterFailure(t *testing.T) {
	recorder := &stepRecorder{
		respond: func(_ context.Context, step string) ipc.Response {
			if step == stepOne {
				return ipc.Response{
					Success: false,
					Message: "boom",
					Code:    ipc.CodeActionFailed,
				}
			}

			return ipc.Response{Success: true, Code: ipc.CodeOK}
		},
	}
	executor := newStepExecutor(recorder, nil)

	steps := []string{stepOne, stepTwo, stepThree}

	outcome := executor.Run(context.Background(), "test", steps)

	if outcome.Bailed {
		t.Fatal("outcome.Bailed = true, want false for a regular failure")
	}

	if outcome.Err == nil {
		t.Fatal("outcome.Err = nil, want the first step error")
	}

	if outcome.FailedStep != stepOne || outcome.FailedIndex != 1 {
		t.Fatalf("failedStep = %q at %d, want %q at 1",
			outcome.FailedStep, outcome.FailedIndex, stepOne)
	}

	if outcome.Executed != len(steps) {
		t.Fatalf("executed = %d, want %d (a regular failure must not stop the sequence)",
			outcome.Executed, len(steps))
	}
}

func TestExecutor_RunawayNesting(t *testing.T) {
	var (
		executor *sequence.Executor
		depth    int
		depthMu  sync.Mutex
	)

	recorder := &stepRecorder{
		respond: func(ctx context.Context, _ string) ipc.Response {
			depthMu.Lock()
			depth++
			depthMu.Unlock()

			executor.Run(ctx, "nested", []string{"step deeper"})

			return ipc.Response{Success: true, Code: ipc.CodeOK}
		},
	}

	executor = newStepExecutor(recorder, nil)

	executor.Run(context.Background(), "test", []string{stepOne})

	depthMu.Lock()
	defer depthMu.Unlock()

	if depth != sequence.MaxDepth {
		t.Fatalf("nested %d levels, want the guard to stop at %d", depth, sequence.MaxDepth)
	}
}

func TestExecutor_FatalStep(t *testing.T) {
	recorder := &stepRecorder{
		respond: func(_ context.Context, step string) ipc.Response {
			if step == stepTwo {
				return ipc.Response{
					Success: false,
					Message: failureMessage,
					Code:    ipc.CodeActionFailed,
				}
			}

			return ipc.Response{Success: true, Code: ipc.CodeOK}
		},
	}
	executor := newStepExecutor(recorder, nil)

	outcome := executor.Run(
		context.Background(),
		"test",
		[]string{stepOne, stepTwo + " " + sequence.BailOnErrorFlag, stepThree},
	)

	if !outcome.Stopped {
		t.Fatal("outcome.Stopped = false, want the sequence to end at the fatal step")
	}

	if outcome.Bailed {
		t.Fatal("outcome.Bailed = true, want false: a failure is not a chain bail")
	}

	// The directive is stripped before dispatch, or the action's flag parser
	// would reject it.
	want := []string{stepOne, stepTwo}
	if got := recorder.recorded(); !slices.Equal(got, want) {
		t.Fatalf("dispatched %v, want %v", got, want)
	}
}

func TestExecutor_RunWithPolicyStopOnError(t *testing.T) {
	recorder := &stepRecorder{
		respond: func(_ context.Context, step string) ipc.Response {
			if step == stepOne {
				return ipc.Response{
					Success: false,
					Message: failureMessage,
					Code:    ipc.CodeActionFailed,
				}
			}

			return ipc.Response{Success: true, Code: ipc.CodeOK}
		},
	}
	executor := newStepExecutor(recorder, nil)

	outcome := executor.RunWithPolicy(
		context.Background(),
		"test",
		[]string{stepOne, stepTwo},
		sequence.Policy{StopOnError: true},
	)

	if !outcome.Stopped || outcome.Executed != 1 {
		t.Fatalf("stopped = %v after %d steps, want a stop at the first",
			outcome.Stopped, outcome.Executed)
	}
}

func TestExecutor_MisplacedDirective(t *testing.T) {
	recorder := &stepRecorder{}
	executor := newStepExecutor(recorder, nil)

	outcome := executor.Run(
		context.Background(),
		"test",
		[]string{stepOne + " " + sequence.BailOnErrorFlag + " --bare", stepTwo},
	)

	if !outcome.Stopped || outcome.Err == nil {
		t.Fatalf("outcome = %+v, want a stop with an error", outcome)
	}

	if got := recorder.recorded(); len(got) != 0 {
		t.Fatalf("dispatched %v, want nothing: the step was never valid", got)
	}
}

func TestExecutor_ExpandsMacro(t *testing.T) {
	recorder := &stepRecorder{}
	executor := newStepExecutor(recorder, map[string][]string{
		"two": {stepOne, stepTwo},
	})

	outcome := executor.Run(
		context.Background(),
		"test",
		[]string{"macro two", stepThree},
	)

	if outcome.Err != nil {
		t.Fatalf("outcome.Err = %v, want nil", outcome.Err)
	}

	// The caller counts the step it wrote, not the steps the macro carried.
	if outcome.Executed != 2 {
		t.Fatalf("executed = %d, want 2", outcome.Executed)
	}

	want := []string{stepOne, stepTwo, stepThree}
	if got := recorder.recorded(); !slices.Equal(got, want) {
		t.Fatalf("dispatched %v, want %v", got, want)
	}
}

func TestExecutor_MacroArgs(t *testing.T) {
	recorder := &stepRecorder{}
	executor := newStepExecutor(recorder, map[string][]string{
		"say": {"step $2 $1"},
	})

	executor.Run(
		context.Background(),
		"test",
		[]string{"macro say alpha beta"},
	)

	want := []string{"step beta alpha"}
	if got := recorder.recorded(); !slices.Equal(got, want) {
		t.Fatalf("dispatched %v, want %v", got, want)
	}
}

func TestExecutor_BadMacroCalls(t *testing.T) {
	tests := []struct {
		name string
		step string
	}{
		{name: "unknown macro", step: "macro nope"},
		{name: "too few arguments", step: "macro needs_two alpha"},
		{name: "too many arguments", step: "macro needs_two alpha beta gamma"},
		{name: "no name", step: "macro"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := &stepRecorder{}
			executor := newStepExecutor(recorder, map[string][]string{
				"needs_two": {"step $1 $2"},
			})

			outcome := executor.Run(
				context.Background(),
				"test",
				[]string{testCase.step},
			)

			if outcome.Err == nil {
				t.Fatalf("outcome.Err = nil, want a rejection of %q", testCase.step)
			}

			if got := recorder.recorded(); len(got) != 0 {
				t.Fatalf("dispatched %v, want nothing", got)
			}
		})
	}
}

func TestExecutor_SelfInvokingMacro(t *testing.T) {
	recorder := &stepRecorder{}
	executor := newStepExecutor(recorder, map[string][]string{
		"loop": {stepOne, "macro loop"},
	})

	outcome := executor.Run(
		context.Background(),
		"test",
		[]string{"macro loop"},
	)

	if outcome.Err == nil {
		t.Fatal("outcome.Err = nil, want the depth guard to stop the recursion")
	}

	if got := len(recorder.recorded()); got != sequence.MaxDepth-1 {
		t.Fatalf("dispatched %d steps, want the guard to stop at %d", got, sequence.MaxDepth-1)
	}
}

func TestExecutor_BailOutOfMacro(t *testing.T) {
	recorder := &stepRecorder{
		respond: func(_ context.Context, step string) ipc.Response {
			if step == stepOne {
				return ipc.Response{
					Success: false,
					Message: bailMessage,
					Code:    ipc.CodeChainBail,
				}
			}

			return ipc.Response{Success: true, Code: ipc.CodeOK}
		},
	}
	executor := newStepExecutor(recorder, map[string][]string{
		"bails": {stepOne},
	})

	outcome := executor.Run(
		context.Background(),
		"test",
		[]string{"macro bails", stepTwo},
	)

	if !outcome.Bailed || !outcome.Stopped {
		t.Fatalf("outcome bailed=%v stopped=%v, want both", outcome.Bailed, outcome.Stopped)
	}

	if got := recorder.recorded(); !slices.Equal(got, []string{stepOne}) {
		t.Fatalf("dispatched %v, want the sequence to stop after the macro", got)
	}
}

func TestExecutor_BailNotMacroArg(t *testing.T) {
	recorder := &stepRecorder{
		respond: func(_ context.Context, _ string) ipc.Response {
			return ipc.Response{Success: false, Message: failureMessage, Code: ipc.CodeActionFailed}
		},
	}
	executor := newStepExecutor(recorder, map[string][]string{
		"needs_two": {"step $1 $2"},
	})

	outcome := executor.Run(
		context.Background(),
		"test",
		[]string{"macro needs_two alpha beta " + sequence.BailOnErrorFlag, stepThree},
	)

	// The call is valid. The macro's step fails, and the directive makes that
	// end the calling sequence.
	if !outcome.Stopped {
		t.Fatalf("outcome = %+v, want the directive to stop the sequence", outcome)
	}

	want := []string{"step alpha beta"}
	if got := recorder.recorded(); !slices.Equal(got, want) {
		t.Fatalf("dispatched %v, want %v", got, want)
	}
}
