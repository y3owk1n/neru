package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

// errConfigValidationFailed is returned when validation fails.
// runConfigValidate has already printed the details to stderr.
var errConfigValidationFailed = errors.New("config validation failed")

// configValidateCmd is the CLI config validate command.
var configValidateCmd = &cobra.Command{
	Use:   "validate",
	Short: "Validate configuration file",
	Long: `Validate the Neru configuration file without starting the daemon.
Checks for syntax errors, invalid values, and configuration conflicts.
By default, searches for config in standard locations for your platform
(e.g. %APPDATA%/neru/config.toml then ~/.config/neru/config.toml on Windows,
or $XDG_CONFIG_HOME/neru/config.toml on Unix).
Use the global --config flag to validate a specific file.`,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return runConfigValidate(cmd)
	},
}

func init() {
	configCmd.AddCommand(configValidateCmd)
}

func runConfigValidate(cmd *cobra.Command) error {
	svc := clientConfigLoader()

	path := configPath
	if path == "" {
		path = svc.FindConfigFile()
	}

	if path == "" {
		cmd.Println("No config file found. Neru will use default configuration.")
		cmd.Println("")
		cmd.Println("Create one with: neru config init")

		return nil
	}

	loadResult := svc.LoadWithValidation(path)
	if loadResult.ValidationError != nil {
		cmd.PrintErrln("Configuration validation failed:")
		cmd.PrintErrln("")
		cmd.PrintErrln("  " + loadResult.ValidationError.Error())
		cmd.PrintErrln("")
		cmd.PrintErrln("Config file: " + loadResult.ConfigPath)

		return &silentError{err: errConfigValidationFailed}
	}

	printValidationWarnings(cmd, loadResult.Warnings)

	cmd.Println("")
	cmd.Println("Config file: " + loadResult.ConfigPath)

	return nil
}

// printValidationWarnings prints settings that load but do nothing here, or
// are deprecated. Warnings don't stop loading, so otherwise they'd only reach
// the daemon log.
func printValidationWarnings(cmd *cobra.Command, warnings []string) {
	if len(warnings) == 0 {
		cmd.Println("Configuration is valid")

		return
	}

	cmd.Println("Configuration is valid, with warnings:")
	cmd.Println("")

	for _, warning := range warnings {
		cmd.Println("  " + warning)
	}

	cmd.Println("")
	cmd.Println("These parts of the configuration load. Each one will not take effect or is " +
		"deprecated, so change it as its line says.")
}
