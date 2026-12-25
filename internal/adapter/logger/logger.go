package logger

import (
	"io"
	"os"
	"path/filepath"
	"sync"

	"go.uber.org/multierr"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/term"
	"gopkg.in/natefinch/lumberjack.v2"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

const (
	// DefaultDirPerms is the log directory mode.
	DefaultDirPerms = 0o750
)

var (
	globalLogger *zap.Logger
	// logFile is the rotating file sink. An io.WriteCloser so tests can swap it.
	logFile   io.WriteCloser
	logFileMu sync.RWMutex
)

// Init configures the global logger. Console output is one line per entry,
// colored on a terminal. File output is rotated JSON.
func Init(
	logLevel, logFilePath string,
	disableFileLogging bool,
	maxFileSize, maxBackups, maxAge int,
	consoleWriter io.Writer,
) error {
	logFileMu.Lock()
	defer logFileMu.Unlock()

	if logFile != nil {
		closeErr := logFile.Close()
		if closeErr != nil {
			return derrors.Wrap(
				closeErr,
				derrors.CodeLoggingFailed,
				"failed to close existing log file",
			)
		}

		logFile = nil
	}

	level := zapcore.InfoLevel

	switch logLevel {
	case "debug":
		level = zapcore.DebugLevel
	case "info":
		level = zapcore.InfoLevel
	case "warn":
		level = zapcore.WarnLevel
	case "error":
		level = zapcore.ErrorLevel
	}

	// Detect a terminal on the writer actually used.
	if consoleWriter == nil {
		consoleWriter = os.Stdout
	}

	isTerminal := false

	if f, ok := consoleWriter.(*os.File); ok {
		isTerminal = term.IsTerminal(int(f.Fd()))
	}

	fileEncoderConfig := zap.NewProductionEncoderConfig()

	fileEncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	fileEncoderConfig.EncodeLevel = zapcore.CapitalLevelEncoder

	cores := []zapcore.Core{
		newConsoleCore(zapcore.AddSync(consoleWriter), level, isTerminal),
	}

	if !disableFileLogging {
		if logFilePath == "" {
			defaultLogFilePath, err := defaultLogFilePath()
			if err != nil {
				return derrors.Wrap(
					err,
					derrors.CodeLoggingFailed,
					"failed to determine default log file path",
				)
			}

			logFilePath = defaultLogFilePath
		}

		logDir := filepath.Dir(logFilePath)

		mkdirErr := os.MkdirAll(logDir, DefaultDirPerms)
		if mkdirErr != nil {
			return derrors.Wrap(
				mkdirErr,
				derrors.CodeLoggingFailed,
				"failed to create log directory",
			)
		}

		logFile = &lumberjack.Logger{
			Filename:   logFilePath,
			MaxSize:    maxFileSize, // MB
			MaxBackups: maxBackups,
			MaxAge:     maxAge, // days
			Compress:   true,
		}

		fileEncoder := zapcore.NewJSONEncoder(fileEncoderConfig)

		cores = append(cores, zapcore.NewCore(fileEncoder, zapcore.AddSync(logFile), level))
	}

	core := zapcore.NewTee(cores...)

	globalLogger = zap.New(core, zap.AddCaller(), zap.AddStacktrace(zapcore.ErrorLevel))

	return nil
}

// Get returns the global logger, or a development logger before Init.
func Get() *zap.Logger {
	logFileMu.RLock()

	if globalLogger != nil {
		logger := globalLogger

		logFileMu.RUnlock()

		return logger
	}

	logFileMu.RUnlock()

	logFileMu.Lock()
	defer logFileMu.Unlock()

	if globalLogger == nil {
		globalLogger, _ = zap.NewDevelopment()
	}

	return globalLogger
}

// Reset clears the global logger.
func Reset() {
	logFileMu.Lock()
	defer logFileMu.Unlock()

	globalLogger = nil
}

// Sync flushes buffered entries.
func Sync() error {
	logFileMu.RLock()

	defer logFileMu.RUnlock()

	if globalLogger != nil {
		err := genuineSyncFailure(globalLogger.Sync())
		if err != nil {
			return derrors.Wrap(err, derrors.CodeLoggingFailed, "failed to sync logger")
		}
	}

	return nil
}

// Close flushes the logger and closes the log file. Every step runs even if
// an earlier one fails, and failures are joined. A second Close is a no-op.
func Close() error {
	logFileMu.Lock()
	defer logFileMu.Unlock()

	var failures error

	if globalLogger != nil {
		failures = appendLoggingFailure(
			failures,
			genuineSyncFailure(globalLogger.Sync()),
			"failed to sync logger",
		)

		globalLogger = nil
	}

	if logFile != nil {
		// lumberjack has no Sync. Close flushes.
		failures = appendLoggingFailure(failures, logFile.Close(), "failed to close log file")

		logFile = nil
	}

	return failures
}

// appendLoggingFailure wraps err with message and appends it to failures.
// A nil err adds nothing.
func appendLoggingFailure(failures, err error, message string) error {
	if err == nil {
		return failures
	}

	return multierr.Append(failures, derrors.Wrap(err, derrors.CodeLoggingFailed, message))
}
