package logger

import (
	"os"
	"path/filepath"
	"runtime"
)

// defaultLogFilePath is the log file used when [logging].log_file is empty.
func defaultLogFilePath() (string, error) {
	logDir, err := DefaultLogDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(logDir, "app.log"), nil
}

// DefaultLogDir returns the per-user log directory. Service definitions use it
// too, for the daemon's stderr.
func DefaultLogDir() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	var logDir string

	switch runtime.GOOS {
	case "darwin":
		logDir = filepath.Join(homeDir, "Library", "Logs", "neru")
	case "windows":
		localAppData := os.Getenv("LOCALAPPDATA")
		if localAppData == "" {
			localAppData = filepath.Join(homeDir, "AppData", "Local")
		}

		logDir = filepath.Join(localAppData, "neru", "log")
	default:
		// Linux, BSD, etc. Absolute $XDG_STATE_HOME only, matching the
		// Linux system adapter's LogDir.
		stateHome := os.Getenv("XDG_STATE_HOME")
		if !filepath.IsAbs(stateHome) {
			stateHome = filepath.Join(homeDir, ".local", "state")
		}

		logDir = filepath.Join(stateHome, "neru", "log")
	}

	return logDir, nil
}
