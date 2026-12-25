package logger_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/logger"
)

func TestInit_ConsoleOneLinePerEntry(t *testing.T) {
	const timestamp = `^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\.\d{3}(Z|[+-]\d{2}:\d{2}) `

	tests := []struct {
		name string
		log  func()
		want string
	}{
		{
			name: "named logger with context and entry fields in order",
			log: func() {
				logger.Get().Named("eventtap").With(zap.String("backend", "cgevent")).
					Info("key handled", zap.Int("count", 3), zap.Bool("consumed", true))
			},
			want: ` INFO eventtap: key handled backend=cgevent count=3 consumed=true$`,
		},
		{
			name: "unnamed logger targets the calling file and quotes spaced values",
			log:  func() { logger.Get().Warn("option inert", zap.String("option", "a b")) },
			want: ` WARN logger/logger_test\.go:\d+: option inert option="a b"$`,
		},
		{
			name: "newline in message stays on one line",
			log:  func() { logger.Get().Named("app").Info("first\nsecond") },
			want: ` INFO app: first\\nsecond$`,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			logger.Reset()
			t.Cleanup(logger.Reset)

			var buf bytes.Buffer

			initErr := logger.Init("debug", "", true, 10, 5, 30, &buf)
			if initErr != nil {
				t.Fatalf("Init() error = %v", initErr)
			}

			testCase.log()

			output := strings.TrimSuffix(buf.String(), "\n")
			if strings.Contains(output, "\n") {
				t.Fatalf("console output spans more than one line: %q", output)
			}

			pattern := regexp.MustCompile(timestamp + testCase.want)
			if !pattern.MatchString(output) {
				t.Errorf("console line = %q, want it to match %q", output, pattern)
			}
		})
	}
}

// errSinkFailed is the error from a sink that failed to flush.
var errSinkFailed = errors.New("sink failed to flush")

// syncStubWriter is a console sink whose Sync always fails with syncErr. Init
// uses a zapcore.WriteSyncer as is, so Sync and Close see the failure.
type syncStubWriter struct {
	syncErr error
}

func (w syncStubWriter) Write(p []byte) (int, error) { return len(p), nil }

func (w syncStubWriter) Sync() error { return w.syncErr }

// stdStreamSyncErr is what os.Stderr.Sync() returns when stderr is a pipe.
// Unfiltered, zap floods test teardown with it.
func stdStreamSyncErr(errno syscall.Errno) error {
	return &fs.PathError{Op: "sync", Path: os.Stderr.Name(), Err: errno}
}

// requirePipedStderr skips unless this binary's stderr can't be flushed, as with
// the usual pipe or terminal. Redirected to a file, the failure is real and gets
// reported.
func requirePipedStderr(t *testing.T) {
	t.Helper()

	info, err := os.Stderr.Stat()
	if err == nil && info.Mode().IsRegular() {
		t.Skip("stderr is redirected to a regular file, so a failed flush of it is a real failure")
	}
}

func TestSyncAndClose_StdStreamFailure(t *testing.T) {
	tests := []struct {
		name  string
		errno syscall.Errno
	}{
		{name: "bad file descriptor", errno: syscall.EBADF},
		{name: "invalid argument", errno: syscall.EINVAL},
		{name: "inappropriate ioctl for device", errno: syscall.ENOTTY},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			requirePipedStderr(t)

			logger.Reset()
			t.Cleanup(logger.Reset)

			initErr := logger.Init(
				"info", "", true, 10, 5, 30,
				syncStubWriter{syncErr: stdStreamSyncErr(testCase.errno)},
			)
			if initErr != nil {
				t.Fatalf("Init() error = %v", initErr)
			}

			syncErr := logger.Sync()
			if syncErr != nil {
				t.Errorf("Sync() error = %v, want nil", syncErr)
			}

			closeErr := logger.Close()
			if closeErr != nil {
				t.Errorf("Close() error = %v, want nil", closeErr)
			}
		})
	}
}

func TestSyncAndClose_GenuineFailure(t *testing.T) {
	logger.Reset()
	t.Cleanup(logger.Reset)

	initErr := logger.Init("info", "", true, 10, 5, 30, syncStubWriter{syncErr: errSinkFailed})
	if initErr != nil {
		t.Fatalf("Init() error = %v", initErr)
	}

	syncErr := logger.Sync()
	if !errors.Is(syncErr, errSinkFailed) {
		t.Errorf("Sync() error = %v, want it to wrap %v", syncErr, errSinkFailed)
	}

	closeErr := logger.Close()
	if !errors.Is(closeErr, errSinkFailed) {
		t.Errorf("Close() error = %v, want it to wrap %v", closeErr, errSinkFailed)
	}
}

func TestSyncAndClose_FileSinkSameErrno(t *testing.T) {
	fileSyncErr := &fs.PathError{
		Op:   "sync",
		Path: filepath.Join(t.TempDir(), "neru.log"),
		Err:  syscall.EBADF,
	}

	logger.Reset()
	t.Cleanup(logger.Reset)

	initErr := logger.Init("info", "", true, 10, 5, 30, syncStubWriter{syncErr: fileSyncErr})
	if initErr != nil {
		t.Fatalf("Init() error = %v", initErr)
	}

	syncErr := logger.Sync()
	if !errors.Is(syncErr, fileSyncErr) {
		t.Errorf("Sync() error = %v, want it to wrap %v", syncErr, fileSyncErr)
	}

	closeErr := logger.Close()
	if !errors.Is(closeErr, fileSyncErr) {
		t.Errorf("Close() error = %v, want it to wrap %v", closeErr, fileSyncErr)
	}
}

func TestClose_FallbackStderr(t *testing.T) {
	logger.Reset()
	t.Cleanup(logger.Reset)

	logger.Get().Info("teardown smoke check")

	closeErr := logger.Close()
	if closeErr != nil {
		t.Errorf("Close() error = %v, want nil for the stderr fallback logger", closeErr)
	}
}

func TestRaceCondition(t *testing.T) {
	var waitGroup sync.WaitGroup

	logger.Reset()

	// Concurrent logging (exercises Get)
	for range 5 {
		waitGroup.Go(func() {
			for range 100 {
				logger.Get().Info("background logging")
			}
		})
	}

	// Concurrent Init (write path)
	waitGroup.Go(func() {
		_ = logger.Init("info", "", true, 10, 5, 30, os.Stdout)
	})

	// Concurrent Sync (read-copy-unlock path)
	waitGroup.Go(func() {
		for range 50 {
			_ = logger.Sync()
		}
	})
	// Concurrent Reset (write path)
	waitGroup.Go(func() {
		for range 10 {
			logger.Reset()
		}
	})
	// Concurrent Close (write path)
	waitGroup.Go(func() {
		for range 10 {
			_ = logger.Close()
		}
	})

	waitGroup.Wait()

	// The race detector does most of the checking. This keeps the test useful
	// without -race.
	if logger.Get() == nil {
		t.Fatal("Get() returned nil after concurrent init/close")
	}

	// Logging must not panic on a closed logger.
	logger.Get().Info("post-race smoke check")
}
