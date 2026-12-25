package app

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/app/ipcctrl"
	"github.com/y3owk1n/neru/v2/internal/app/sequence"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

// sequenceTestCommand is the fake IPC command each step dispatches, so steps
// run the real executeHotkeyAction path without a service.
const sequenceTestCommand = "step"

// stepOne is the first step the sequence tests dispatch.
const stepOne = "step one"

// stepRecorder handles the fake step command and records each step it gets.
// A step equal to fail returns a failure.
type stepRecorder struct {
	steps []string
	fail  string
	mu    sync.Mutex
}

func (r *stepRecorder) handle(_ context.Context, cmd ipc.Command) ipc.Response {
	step := strings.TrimSpace(cmd.Action + " " + strings.Join(cmd.Args, " "))

	r.mu.Lock()
	r.steps = append(r.steps, step)
	r.mu.Unlock()

	if step == r.fail {
		return ipc.Response{Success: false, Message: "boom", Code: ipc.CodeActionFailed}
	}

	return ipc.Response{Success: true, Message: "ok", Code: ipc.CodeOK}
}

func (r *stepRecorder) recorded() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.steps)
}

// newSequenceTestApp builds a whitebox App whose IPC controller sends the
// fake step command to recorder. The App is not initialized, so it has no
// executor yet.
func newSequenceTestApp(t *testing.T, recorder *stepRecorder) *App {
	t.Helper()

	logger := zap.NewNop()
	cfg := config.DefaultConfig()
	appState := state.NewAppState()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	application := &App{
		ctx:      ctx,
		logger:   logger,
		config:   cfg,
		appState: appState,
		ipcController: ipcctrl.New(ipcctrl.Deps{
			ConfigService: loader.NewService(cfg, "", logger, nil),
			AppState:      appState,
			Config:        cfg,
			Logger:        logger,
		}),
	}

	application.ipcController.Handlers[sequenceTestCommand] = recorder.handle

	return application
}

// Runs before startup builds the executor, so the App builds one itself.
func TestExecuteActionSequence_InOrder(t *testing.T) {
	recorder := &stepRecorder{}
	application := newSequenceTestApp(t, recorder)

	steps := []string{stepOne, "step two", "step three"}

	outcome := application.sequences().Run(context.Background(), "test", steps)

	if outcome.Err != nil {
		t.Fatalf("outcome.Err = %v, want nil", outcome.Err)
	}

	if outcome.Executed != len(steps) {
		t.Fatalf("executed = %d, want %d", outcome.Executed, len(steps))
	}

	if got := recorder.recorded(); !slices.Equal(got, steps) {
		t.Fatalf("dispatched %v, want %v", got, steps)
	}
}

func TestExecuteActionSequence_StopOnError(t *testing.T) {
	recorder := &stepRecorder{fail: stepOne}
	application := newSequenceTestApp(t, recorder)

	outcome := application.executeActionSequenceWithPolicy(
		context.Background(),
		"test",
		[]string{stepOne, "step two"},
		sequence.Policy{StopOnError: true},
	)

	if !outcome.Stopped || outcome.Executed != 1 {
		t.Fatalf("stopped = %v after %d steps, want a stop at the first",
			outcome.Stopped, outcome.Executed)
	}
}
