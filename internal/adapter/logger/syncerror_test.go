package logger

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"go.uber.org/multierr"
)

// errFileSinkFailed is the error from a log file that failed to flush.
var errFileSinkFailed = errors.New("log file failed to flush")

// pipeStream returns a pipe to use as a standard stream, like a test binary's
// stderr. A flush on it always fails.
func pipeStream(t *testing.T) *os.File {
	t.Helper()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}

	t.Cleanup(func() {
		_ = writer.Close()
		_ = reader.Close()
	})

	return writer
}

// regularFileStream returns a regular file to use as a redirected standard
// stream. A flush on it should succeed.
func regularFileStream(t *testing.T) *os.File {
	t.Helper()

	file, err := os.Create(filepath.Join(t.TempDir(), "redirected.log"))
	if err != nil {
		t.Fatalf("os.Create() error = %v", err)
	}

	t.Cleanup(func() { _ = file.Close() })

	return file
}

func syncFailure(stream *os.File, errno syscall.Errno) *fs.PathError {
	return &fs.PathError{Op: syncOp, Path: stream.Name(), Err: errno}
}

func TestGenuineSyncFailure_CombinedError(t *testing.T) {
	stream := pipeStream(t)

	combined := multierr.Append(syncFailure(stream, syscall.EBADF), errFileSinkFailed)

	got := genuineSyncFailureFor(combined, stream)
	if !errors.Is(got, errFileSinkFailed) {
		t.Errorf("genuineSyncFailureFor() = %v, want it to keep %v", got, errFileSinkFailed)
	}

	if errors.Is(got, syscall.EBADF) {
		t.Errorf("genuineSyncFailureFor() = %v, want the stream error dropped", got)
	}
}

func TestGenuineSyncFailure_AllStreamNoise(t *testing.T) {
	first, second := pipeStream(t), pipeStream(t)

	combined := multierr.Append(
		syncFailure(first, syscall.EBADF),
		syncFailure(second, syscall.ENOTTY),
	)

	got := genuineSyncFailureFor(combined, first, second)
	if got != nil {
		t.Errorf("genuineSyncFailureFor() = %v, want nil", got)
	}
}

func TestGenuineSyncFailure_RedirectedFile(t *testing.T) {
	stream := regularFileStream(t)

	failure := syncFailure(stream, syscall.EBADF)

	got := genuineSyncFailureFor(failure, stream)
	if !errors.Is(got, failure) {
		t.Errorf("genuineSyncFailureFor() = %v, want it to keep %v", got, failure)
	}
}

func TestGenuineSyncFailure_NonSyncError(t *testing.T) {
	stream := pipeStream(t)

	writeErr := &fs.PathError{Op: "write", Path: stream.Name(), Err: syscall.EBADF}

	got := genuineSyncFailureFor(writeErr, stream)
	if !errors.Is(got, writeErr) {
		t.Errorf("genuineSyncFailureFor() = %v, want it to keep %v", got, writeErr)
	}
}

func TestGenuineSyncFailure_UnexpectedErrno(t *testing.T) {
	stream := pipeStream(t)

	failure := syncFailure(stream, syscall.EIO)

	got := genuineSyncFailureFor(failure, stream)
	if !errors.Is(got, failure) {
		t.Errorf("genuineSyncFailureFor() = %v, want it to keep %v", got, failure)
	}
}
