// Package configalert words the alerts for a config file Neru rejected and for
// a failed start, so they read the same on every platform.
package configalert

import "strings"

// Title heads the config alert.
const Title = "Neru could not load your config"

// Body is the error, the file, and what Neru does next. reload says Neru is
// running on the previous config rather than refusing to launch. Invalid
// UTF-8 is replaced, since macOS and D-Bus drop such a string whole.
func Body(errorMessage, configPath string, reload bool) string {
	next := "Fix the file and launch Neru again."
	if reload {
		next = "Neru keeps the previous config until the file loads."
	}

	return strings.ToValidUTF8(
		errorMessage+"\n\nConfig file: "+configPath+"\n\n"+next,
		"\uFFFD",
	)
}

// StartupTitle heads the alert for a daemon that failed to start.
const StartupTitle = "Neru could not start"

// StartupBody is the startup error and where to look next. Only macOS and a
// systemd launch keep stderr, so it points to neru doctor rather than a log.
func StartupBody(errorMessage string) string {
	return strings.ToValidUTF8(
		errorMessage+"\n\nRun neru doctor in a terminal to check the setup.",
		"\uFFFD",
	)
}
