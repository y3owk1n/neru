package logger

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	"go.uber.org/multierr"
)

// syncOp is the Op of an *fs.PathError from a failed flush to the sink.
const syncOp = "sync"

// genuineSyncFailure drops sync errors from stdout or stderr when they point at
// a pipe, terminal or closed descriptor (uber-go/zap#328, #370) and returns
// the rest, or nil. Each multierr part is checked separately.
func genuineSyncFailure(err error) error {
	return genuineSyncFailureFor(err, os.Stdout, os.Stderr)
}

// genuineSyncFailureFor is genuineSyncFailure with injectable streams.
func genuineSyncFailureFor(err error, streams ...*os.File) error {
	if err == nil {
		return nil
	}

	var failures error

	for _, sinkErr := range multierr.Errors(err) {
		if isUnflushableStreamError(sinkErr, streams) {
			continue
		}

		failures = multierr.Append(failures, sinkErr)
	}

	return failures
}

// isUnflushableStreamError reports whether err is a sync of one of streams
// that failed with an unflushable errno on an unflushable destination.
func isUnflushableStreamError(err error, streams []*os.File) bool {
	var pathErr *fs.PathError

	if !errors.As(err, &pathErr) || pathErr.Op != syncOp {
		return false
	}

	// EINVAL is a Linux pipe. ENOTTY is a macOS terminal or pipe. EBADF is a
	// closed descriptor.
	unflushableErrno := errors.Is(pathErr, syscall.EINVAL) ||
		errors.Is(pathErr, syscall.ENOTTY) ||
		errors.Is(pathErr, syscall.EBADF)
	if !unflushableErrno {
		return false
	}

	for _, stream := range streams {
		if pathErr.Path == stream.Name() {
			return isUnflushable(stream)
		}
	}

	return false
}

// isUnflushable reports whether stream is anything but a regular file. The
// name stays /dev/stdout under redirection, so stat it. A failed stat counts
// as unflushable.
func isUnflushable(stream *os.File) bool {
	info, err := stream.Stat()
	if err != nil {
		return true
	}

	return !info.Mode().IsRegular()
}
