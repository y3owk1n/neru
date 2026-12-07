//go:build windows

package windows

import (
	"context"
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/derrors"
)

// TestOCRWorker_Do_GivesUpWaitingForABusyWorkerWhenTheContextEnds pins that a
// read queued behind another on the same worker stops waiting when its own
// deadline passes. A fast read is made under the mode handler's lock, so
// waiting out the read ahead of it would hold every keystroke that long.
func TestOCRWorker_Do_GivesUpWaitingForABusyWorkerWhenTheContextEnds(t *testing.T) {
	worker := (&ocrWorker{}).start()

	release := make(chan struct{})
	taken := make(chan struct{})

	go func() {
		_ = worker.do(context.Background(), func() error {
			close(taken)
			<-release

			return nil
		})
	}()

	<-taken

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	ran := false
	start := time.Now()

	err := worker.do(ctx, func() error {
		ran = true

		return nil
	})

	waited := time.Since(start)

	close(release)

	if !derrors.IsCode(err, derrors.CodeContextCanceled) {
		t.Fatalf("do() = %v, want a %s error", err, derrors.CodeContextCanceled)
	}

	if waited > time.Second {
		t.Fatalf("do() waited %v for a busy worker, want it to stop at the 50ms deadline", waited)
	}

	if ran {
		t.Fatal("the abandoned request ran")
	}
}
