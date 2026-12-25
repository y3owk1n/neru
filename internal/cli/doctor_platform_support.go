package cli

import (
	"runtime"

	"github.com/spf13/cobra"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain/parity"
)

// platformSupportRow labels the client-side check for config words that do
// nothing here. It's separate from component health
// (docs/adr/0013-parity-is-measured-in-words-not-subsystems.md).
const platformSupportRow = "platform_support"

// doctorConfigLoad loads the config the way the daemon would. All client-side
// checks share this one load, so they judge the same file.
func doctorConfigLoad() *config.LoadResult {
	svc := clientConfigLoader()

	path := configPath
	if path == "" {
		path = svc.FindConfigFile()
	}

	return svc.LoadWithValidation(path)
}

// printPlatformSupportCheck reports options, actions and mode flags in the
// config that do nothing on this platform or display backend. It never fails
// the doctor, since one config file is meant to work on every platform.
func printPlatformSupportCheck(cmd *cobra.Command, loadResult *config.LoadResult) {
	platform, known := parity.Current()
	if !known {
		cmd.Printf("  %-27s %s\n", "  "+platformSupportRow,
			"no platform support is declared for "+runtime.GOOS)

		return
	}

	if loadResult.ValidationError != nil {
		cmd.Printf("  %-27s %s\n", "  "+platformSupportRow,
			"not checked: see neru config validate")

		return
	}

	if len(loadResult.Inert) == 0 {
		cmd.Printf("  ✅ %-24s %s\n", platformSupportRow,
			"every setting written here applies on "+string(platform))

		return
	}

	// "This session", since the list includes words the display backend can't
	// honor (passthrough on X11 is inert, but not on all of Linux).
	cmd.Printf(
		"  ⚠️  %-24s %d %s nothing on this %s session (written and ignored, the daemon runs)\n",
		platformSupportRow,
		len(loadResult.Inert),
		pluralSettingsDo(len(loadResult.Inert)),
		platform,
	)

	for _, word := range loadResult.Inert {
		cmd.Printf("  %-27s %s: %s\n", "", word.Written(), word.Note)
	}
}

// inertSetting is one setting the platform_support check lists.
type inertSetting struct {
	Written string `json:"written"`
	Note    string `json:"note"`
}

// inertSettings is the platform_support check for `neru doctor --json`. Nil
// when the check doesn't run (no platform support declared, or invalid config).
func inertSettings(loadResult *config.LoadResult) []inertSetting {
	if _, known := parity.Current(); !known || loadResult.ValidationError != nil {
		return nil
	}

	settings := make([]inertSetting, 0, len(loadResult.Inert))
	for _, word := range loadResult.Inert {
		settings = append(settings, inertSetting{Written: word.Written(), Note: word.Note})
	}

	return settings
}

// pluralSettingsDo returns "setting does" or "settings do" to match count.
func pluralSettingsDo(count int) string {
	if count == 1 {
		return "setting does"
	}

	return "settings do"
}
