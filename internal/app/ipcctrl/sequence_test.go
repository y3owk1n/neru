package ipcctrl

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/app/sequence"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// The steps these tests round-trip through the handler.
const (
	leftClickStep = "action left_click"
	hintsStep     = "hints --action left_click"
)

func TestHandleRun_NoSteps(t *testing.T) {
	t.Parallel()

	handler := &Controller{
		ExecuteSequence: func(context.Context, string, []string, sequence.Policy) sequence.Outcome {
			t.Fatal("the executor must not run for an empty sequence")

			return sequence.Outcome{}
		},
		Logger: zap.NewNop(),
	}

	for _, args := range [][]string{nil, {}, {"  ", ""}} {
		resp := handler.handleRun(context.Background(), ipc.Command{Args: args})

		if resp.Success || resp.Code != ipc.CodeInvalidInput {
			t.Fatalf("handleRun(%v) = %+v, want an invalid-input failure", args, resp)
		}
	}
}

func TestHandleRun_NoExecutor(t *testing.T) {
	t.Parallel()

	handler := &Controller{Logger: zap.NewNop()}

	resp := handler.handleRun(context.Background(), ipc.Command{Args: []string{"idle"}})

	if resp.Success || resp.Code != ipc.CodeActionFailed {
		t.Fatalf("handleRun() = %+v, want an action-failed response", resp)
	}
}

func TestHandleRun_TrimmedSteps(t *testing.T) {
	t.Parallel()

	var got []string

	handler := &Controller{
		ExecuteSequence: func(_ context.Context, _ string, steps []string, _ sequence.Policy) sequence.Outcome {
			got = slices.Clone(steps)

			return sequence.Outcome{Executed: len(steps)}
		},
		Logger: zap.NewNop(),
	}

	resp := handler.handleRun(context.Background(), ipc.Command{
		Args: []string{" " + leftClickStep + " ", "", hintsStep},
	})

	if !resp.Success || resp.Code != ipc.CodeOK {
		t.Fatalf("handleRun() = %+v, want success", resp)
	}

	want := []string{leftClickStep, hintsStep}
	if !slices.Equal(got, want) {
		t.Fatalf("executor received %v, want %v", got, want)
	}
}

func TestHandleRun_BailAndFailure(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		outcome  sequence.Outcome
		wantCode string
	}{
		{
			name: "bail",
			outcome: sequence.Outcome{
				Err:         derrors.New(derrors.CodeChainBail, "mode exited without selection"),
				FailedStep:  "action wait_for_mode_exit --bail",
				FailedIndex: 2,
				Executed:    2,
				Bailed:      true,
			},
			wantCode: ipc.CodeChainBail,
		},
		{
			name: "failed step",
			outcome: sequence.Outcome{
				Err:         derrors.New(derrors.CodeIPCFailed, "boom"),
				FailedStep:  leftClickStep,
				FailedIndex: 1,
				Executed:    3,
			},
			wantCode: ipc.CodeActionFailed,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			handler := &Controller{
				ExecuteSequence: func(context.Context, string, []string, sequence.Policy) sequence.Outcome {
					return testCase.outcome
				},
				Logger: zap.NewNop(),
			}

			resp := handler.handleRun(context.Background(), ipc.Command{Args: []string{"a", "b"}})

			if resp.Success {
				t.Fatalf("handleRun() = %+v, want failure", resp)
			}

			if resp.Code != testCase.wantCode {
				t.Fatalf("code = %q, want %q", resp.Code, testCase.wantCode)
			}

			if !strings.Contains(resp.Message, testCase.outcome.FailedStep) {
				t.Fatalf("message %q does not name the failing step", resp.Message)
			}
		})
	}
}

func TestHandleSleepAction_Cancel(t *testing.T) {
	t.Parallel()

	handler := &Controller{Logger: zap.NewNop()}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan ipc.Response, 1)

	go func() {
		done <- handler.handleSleepAction(ctx, []string{"30s"})
	}()

	select {
	case resp := <-done:
		if resp.Success {
			t.Fatalf("handleSleepAction() = %+v, want a canceled failure", resp)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("handleSleepAction() ignored a canceled context")
	}
}

func TestHandleRun_StopOnErrorPolicy(t *testing.T) {
	t.Parallel()

	var (
		gotSteps  []string
		gotPolicy sequence.Policy
	)

	handler := &Controller{
		ExecuteSequence: func(_ context.Context, _ string, steps []string, policy sequence.Policy) sequence.Outcome {
			gotSteps = slices.Clone(steps)
			gotPolicy = policy

			return sequence.Outcome{Executed: len(steps)}
		},
		Logger: zap.NewNop(),
	}

	resp := handler.handleRun(context.Background(), ipc.Command{
		Args: []string{stopOnErrorFlag, leftClickStep, hintsStep},
	})

	if !resp.Success {
		t.Fatalf("handleRun() = %+v, want success", resp)
	}

	if !gotPolicy.StopOnError {
		t.Fatal("policy.StopOnError = false, want the flag to enable it")
	}

	want := []string{leftClickStep, hintsStep}
	if !slices.Equal(gotSteps, want) {
		t.Fatalf("executor received %v, want %v", gotSteps, want)
	}
}

func TestHandleRun_StopOnErrorAlone(t *testing.T) {
	t.Parallel()

	handler := &Controller{
		ExecuteSequence: func(context.Context, string, []string, sequence.Policy) sequence.Outcome {
			t.Fatal("the executor must not run when the flag is the only argument")

			return sequence.Outcome{}
		},
		Logger: zap.NewNop(),
	}

	resp := handler.handleRun(context.Background(), ipc.Command{Args: []string{stopOnErrorFlag}})

	if resp.Success || resp.Code != ipc.CodeInvalidInput {
		t.Fatalf("handleRun() = %+v, want an invalid-input failure", resp)
	}
}

func TestHandleRun_NeverStarted(t *testing.T) {
	t.Parallel()

	handler := &Controller{
		ExecuteSequence: func(context.Context, string, []string, sequence.Policy) sequence.Outcome {
			return sequence.Outcome{
				Err:     derrors.New(derrors.CodeInvalidInput, "action sequence nested too deeply"),
				Stopped: true,
			}
		},
		Logger: zap.NewNop(),
	}

	resp := handler.handleRun(context.Background(), ipc.Command{Args: []string{leftClickStep}})

	if resp.Success || resp.Code != ipc.CodeInvalidInput {
		t.Fatalf("handleRun() = %+v, want an invalid-input failure", resp)
	}

	if strings.Contains(resp.Message, "step 0") {
		t.Fatalf("message %q names a step that does not exist", resp.Message)
	}
}

func TestHandleRun_NoLaterSteps(t *testing.T) {
	t.Parallel()

	handler := &Controller{
		ExecuteSequence: func(context.Context, string, []string, sequence.Policy) sequence.Outcome {
			return sequence.Outcome{
				Err:         derrors.New(derrors.CodeIPCFailed, "boom"),
				FailedStep:  leftClickStep,
				FailedIndex: 1,
				Executed:    1,
			}
		},
		Logger: zap.NewNop(),
	}

	resp := handler.handleRun(context.Background(), ipc.Command{Args: []string{leftClickStep}})

	if strings.Contains(resp.Message, "later steps still ran") {
		t.Fatalf("message %q claims steps ran after the last one", resp.Message)
	}
}

func TestHandleMacro_NoName(t *testing.T) {
	t.Parallel()

	handler := &Controller{
		ExecuteMacro: func(context.Context, string, []string) error {
			t.Fatal("the macro runner must not run without a name")

			return nil
		},
		Logger: zap.NewNop(),
	}

	for _, args := range [][]string{nil, {}, {"  ", ""}} {
		resp := handler.handleMacro(context.Background(), ipc.Command{Args: args})

		if resp.Success || resp.Code != ipc.CodeInvalidInput {
			t.Fatalf("handleMacro(%v) = %+v, want an invalid-input failure", args, resp)
		}
	}
}

func TestHandleMacro_NoRunner(t *testing.T) {
	t.Parallel()

	handler := &Controller{Logger: zap.NewNop()}

	resp := handler.handleMacro(context.Background(), ipc.Command{Args: []string{"zoom"}})

	if resp.Success || resp.Code != ipc.CodeActionFailed {
		t.Fatalf("handleMacro() = %+v, want an action-failed response", resp)
	}
}

func TestHandleMacro_FailureCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		err      error
		wantCode string
	}{
		{
			name:     "unknown macro",
			err:      derrors.New(derrors.CodeInvalidInput, `no macro named "nope"`),
			wantCode: ipc.CodeInvalidInput,
		},
		{
			// A canceled mode isn't a fault, and chaining callers need to tell them
			// apart.
			name:     "canceled mode",
			err:      derrors.New(derrors.CodeChainBail, "mode exited without selection"),
			wantCode: ipc.CodeChainBail,
		},
		{
			name:     "step failed",
			err:      derrors.New(derrors.CodeActionFailed, "click failed"),
			wantCode: ipc.CodeActionFailed,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			handler := &Controller{
				ExecuteMacro: func(context.Context, string, []string) error {
					return testCase.err
				},
				Logger: zap.NewNop(),
			}

			resp := handler.handleMacro(context.Background(), ipc.Command{Args: []string{"m"}})

			if resp.Success {
				t.Fatalf("handleMacro() = %+v, want failure", resp)
			}

			if resp.Code != testCase.wantCode {
				t.Fatalf("code = %q, want %q", resp.Code, testCase.wantCode)
			}

			if !strings.Contains(resp.Message, testCase.err.Error()) {
				t.Fatalf("message %q does not carry the underlying error", resp.Message)
			}
		})
	}
}

func TestHandleMacro_VerbatimArgs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "padding and blanks", args: []string{"  say_it  ", " padded ", "", "third"}},
		{
			// Spaces and both quote kinds, which a single step string couldn't carry.
			name: "spaces and quotes",
			args: []string{"say_it", `hello "there" it's me`, "tail"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				gotName string
				gotArgs []string
			)

			handler := &Controller{
				ExecuteMacro: func(_ context.Context, name string, args []string) error {
					gotName, gotArgs = name, slices.Clone(args)

					return nil
				},
				Logger: zap.NewNop(),
			}

			resp := handler.handleMacro(context.Background(), ipc.Command{Args: testCase.args})
			if !resp.Success {
				t.Fatalf("handleMacro() = %+v, want success", resp)
			}

			if gotName != "say_it" {
				t.Fatalf("macro name = %q, want %q", gotName, "say_it")
			}

			if !slices.Equal(gotArgs, testCase.args[1:]) {
				t.Fatalf("macro args = %q, want %q", gotArgs, testCase.args[1:])
			}
		})
	}
}
