//go:build windows

package windows

import (
	"context"
	"testing"
	"time"

	"github.com/y3owk1n/neru/internal/derrors"
)

func TestOCRWorker_DoBusyCanceled(t *testing.T) {
	worker := (&ocrWorker{}).start()

	release := holdWorker(worker)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	ran := false
	start := time.Now()

	err := worker.do(ctx, func() error {
		ran = true

		return nil
	})

	waited := time.Since(start)

	release()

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

func TestOCRHealth_BusyWorker(t *testing.T) {
	worker := profileOCR.start()

	defer holdWorker(worker)()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()

	err := OCRHealth(ctx)

	waited := time.Since(start)

	if err != nil && !derrors.IsCode(err, derrors.CodeContextCanceled) {
		t.Fatalf("OCRHealth() = %v, want nil or a %s error", err, derrors.CodeContextCanceled)
	}

	if waited > time.Second {
		t.Fatalf(
			"OCRHealth() waited %v for a busy worker, want it to stop at the 50ms deadline",
			waited,
		)
	}
}

// holdWorker keeps worker busy with a request until the returned func is
// called.
func holdWorker(worker *ocrWorker) func() {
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

	return func() { close(release) }
}
