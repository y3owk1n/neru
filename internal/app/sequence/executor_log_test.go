package sequence_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/app/sequence"
	"github.com/y3owk1n/neru/internal/config"
)

// A failed step's reply quotes the step's arguments, such as an exec command
// line, a fed key or a rejected config value. The CLI still reports the reply.
// No log line may carry it, at any level.
func TestExecutor_Run_LogsNoTextFromAFailedStepsReply(t *testing.T) {
	const secret = "SENTINEL_SECRET"

	tests := []struct {
		name  string
		steps []string
	}{
		{name: "failure the sequence carries on past", steps: []string{stepOne, stepTwo}},
		{name: "fatal step", steps: []string{stepOne + " " + sequence.BailOnErrorFlag, stepTwo}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			core, logs := observer.New(zapcore.DebugLevel)

			recorder := &stepRecorder{
				respond: func(_ context.Context, step string) ipc.Response {
					if step == stepOne {
						return ipc.Response{
							Success: false,
							Message: "step 1 (exec false " + secret + ") failed",
							Code:    ipc.CodeActionFailed,
						}
					}

					return ipc.Response{Success: true, Code: ipc.CodeOK}
				},
			}

			executor := sequence.NewExecutor(sequence.ExecutorDeps{
				Commands:    recorder,
				Config:      config.DefaultConfig,
				BaseContext: context.Background,
				Logger:      zap.New(core),
			})

			outcome := executor.Run(context.Background(), "test", test.steps)

			if outcome.Err == nil || !strings.Contains(outcome.Err.Error(), secret) {
				t.Fatalf("outcome.Err = %v, want the reply kept for the caller", outcome.Err)
			}

			if logs.FilterLevelExact(zapcore.WarnLevel).Len() == 0 {
				t.Fatal("the failed step was not logged at all")
			}

			for _, entry := range logs.All() {
				line := entry.Message + fmt.Sprint(entry.ContextMap())
				if strings.Contains(line, secret) {
					t.Errorf("log entry carries the reply text: %s", line)
				}
			}
		})
	}
}
