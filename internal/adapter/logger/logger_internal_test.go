package logger

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

// errSyncSinkFailed is a flush failure that Close() must report.
var errSyncSinkFailed = errors.New("sink failed to flush")

// errLogFileCloseFailed is the error from a log file that failed to close.
var errLogFileCloseFailed = errors.New("log file failed to close")

// failingSyncWriter is a console sink whose Sync always fails. Init uses a
// zapcore.WriteSyncer as is, and the failure shows up in Close().
type failingSyncWriter struct{}

func (failingSyncWriter) Write(p []byte) (int, error) { return len(p), nil }

func (failingSyncWriter) Sync() error { return errSyncSinkFailed }

// spyLogFile is a fake rotating log file. It counts Close calls and can fail
// them.
type spyLogFile struct {
	closes   int
	closeErr error
}

func (s *spyLogFile) Write(p []byte) (int, error) { return len(p), nil }

func (s *spyLogFile) Close() error {
	s.closes++

	return s.closeErr
}

// initWithLogFile puts the package into the state a running daemon is in: a
// global logger over the given console sink, plus a log file underneath it.
func initWithLogFile(t *testing.T, consoleWriter io.Writer, file *spyLogFile) {
	t.Helper()

	Reset()
	t.Cleanup(resetAll)

	initErr := Init("info", "", true, 10, 5, 30, consoleWriter)
	if initErr != nil {
		t.Fatalf("Init() error = %v", initErr)
	}

	logFileMu.Lock()
	defer logFileMu.Unlock()

	logFile = file
}

// resetAll clears the package state a test may have installed.
func resetAll() {
	logFileMu.Lock()
	defer logFileMu.Unlock()

	globalLogger = nil
	logFile = nil
}

// assertTornDown checks that Close() left no logger or log file behind.
func assertTornDown(t *testing.T) {
	t.Helper()

	logFileMu.RLock()
	defer logFileMu.RUnlock()

	if globalLogger != nil {
		t.Error("Close() left the global logger set")
	}

	if logFile != nil {
		t.Error("Close() left the log file set")
	}
}

func TestClose_SyncFailureTearsDown(t *testing.T) {
	file := &spyLogFile{}

	initWithLogFile(t, failingSyncWriter{}, file)

	closeErr := Close()
	if !errors.Is(closeErr, errSyncSinkFailed) {
		t.Errorf("Close() error = %v, want it to wrap %v", closeErr, errSyncSinkFailed)
	}

	if file.closes != 1 {
		t.Errorf("log file closed %d times, want 1", file.closes)
	}

	assertTornDown(t)
}

func TestClose_TeardownFailures(t *testing.T) {
	file := &spyLogFile{closeErr: errLogFileCloseFailed}

	initWithLogFile(t, failingSyncWriter{}, file)

	closeErr := Close()
	if !errors.Is(closeErr, errSyncSinkFailed) {
		t.Errorf(
			"Close() error = %v, want it to wrap the sync failure %v",
			closeErr,
			errSyncSinkFailed,
		)
	}

	if !errors.Is(closeErr, errLogFileCloseFailed) {
		t.Errorf(
			"Close() error = %v, want it to wrap the log file failure %v",
			closeErr,
			errLogFileCloseFailed,
		)
	}

	assertTornDown(t)
}

func TestClose_SecondAfterFailure(t *testing.T) {
	file := &spyLogFile{closeErr: errLogFileCloseFailed}

	initWithLogFile(t, failingSyncWriter{}, file)

	firstErr := Close()
	if firstErr == nil {
		t.Fatal("Close() error = nil, want the teardown failures")
	}

	secondErr := Close()
	if secondErr != nil {
		t.Errorf("second Close() error = %v, want nil", secondErr)
	}

	if file.closes != 1 {
		t.Errorf("log file closed %d times, want 1", file.closes)
	}
}

func TestClose_AllStepsSucceed(t *testing.T) {
	file := &spyLogFile{}

	initWithLogFile(t, &nopSyncWriter{}, file)

	closeErr := Close()
	if closeErr != nil {
		t.Errorf("Close() error = %v, want nil", closeErr)
	}

	if file.closes != 1 {
		t.Errorf("log file closed %d times, want 1", file.closes)
	}

	assertTornDown(t)
}

// nopSyncWriter is a console sink that flushes cleanly.
type nopSyncWriter struct {
	bytes.Buffer
}

func (*nopSyncWriter) Sync() error { return nil }
