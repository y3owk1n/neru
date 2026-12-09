// Package configalert words the alert for a config file Neru rejected, so it
// reads the same on every platform, at launch and on reload.
package configalert

import "strings"

// Title heads the alert.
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
