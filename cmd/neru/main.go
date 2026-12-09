// Package main is the entry point for the Neru application.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/platform"
	"github.com/y3owk1n/neru/internal/app"
	"github.com/y3owk1n/neru/internal/buildinfo"
	"github.com/y3owk1n/neru/internal/cli"
	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/config/loader"
	"github.com/y3owk1n/neru/internal/configschema"
	"github.com/y3owk1n/neru/internal/ports"
)

type alertProvider struct {
	system loader.AlertProvider
}

func newAlertProvider(sp ports.SystemPort) *alertProvider {
	return &alertProvider{system: sp}
}

func (p *alertProvider) ShowConfigError(
	ctx context.Context,
	errorMessage, configPath string,
) error {
	if p.system != nil {
		return p.system.ShowConfigError(ctx, errorMessage, configPath)
	}

	return nil
}

// LaunchDaemon is called by the CLI to launch the daemon.
func LaunchDaemon(configPath string) {
	// Needed early for the startup notice and alerts.
	systemPort, sysPortErr := platform.NewSystemPort()

	// Off macOS, point the user at 'neru doctor'.
	if !platform.IsDarwin() {
		if sysPortErr != nil {
			fmt.Fprintf(os.Stderr, "%s\n\n", sysPortErr.Error())
		} else {
			printPlatformStartupNotice(systemPort.PlatformLabel())
		}
	}

	service := loader.NewService(
		config.DefaultConfig(),
		configPath,
		zap.NewNop(),
		newAlertProvider(systemPort),
	)

	// The platform column can't express X11 limits, so pass them in here.
	if platform.CurrentProfile().DisplayServer == platform.DisplayServerX11 {
		service = service.WithBackendInert(config.X11InertWords)
	}

	configResult := service.LoadWithValidation(configPath)

	if configResult.ValidationError != nil {
		handleConfigValidationError(configResult)
	}

	if configResult.ConfigPath == "" && configPath == "" {
		configResult = handleConfigOnboarding(service, configResult)
	}

	handleAccessibilityPermissionStartup()

	app, appErr := app.New(
		app.WithLinesHelper(cli.ReadTextLinesCmd.Name()),
		app.WithConfig(configResult.Config),
		app.WithWrittenConfig(configResult.Written),
		app.WithConfigPath(configResult.ConfigPath),
		app.WithConfigWarnings(configResult.Warnings),
	)
	if appErr != nil {
		exitOnStartupFailure("Error creating app", appErr)
	}

	err := newDaemonHost().Run(app)
	if err != nil {
		exitOnStartupFailure("Error running app", err)
	}
}

// exitOnStartupFailure reports a fatal startup error and exits. It also shows
// an alert, since a launch from Finder, login or a service has no terminal.
func exitOnStartupFailure(prefix string, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", prefix, err)
	platform.ShowStartupFailureAlert(err.Error())
	os.Exit(1)
}

// printPlatformStartupNotice prints the beta notice off macOS. An empty label
// falls back to CurrentOS().
func printPlatformStartupNotice(platformLabel string) {
	if platformLabel == "" {
		platformLabel = string(platform.CurrentOS())
	}

	fmt.Fprintf(
		os.Stderr,
		"Neru on %s is in beta. Run 'neru doctor' to see what is supported.\n\n",
		platformLabel,
	)
}

// handleConfigValidationError prints the error, shows an alert where
// supported, and exits.
func handleConfigValidationError(result *config.LoadResult) {
	errMsg := result.ValidationError.Error()
	cfgPath := result.ConfigPath
	fmt.Fprintf(os.Stderr, "Configuration validation failed: %v\n", result.ValidationError)
	fmt.Fprintf(os.Stderr, "Config file: %s\n", cfgPath)
	fmt.Fprintf(os.Stderr, "Please fix the configuration and relaunch Neru.\n")

	absPath, _ := filepath.Abs(cfgPath)
	_ = platform.ShowConfigValidationErrorAlert(errMsg, absPath)

	os.Exit(1)
}

func handleConfigOnboarding(
	service *loader.Service,
	configResult *config.LoadResult,
) *config.LoadResult {
	defaultPath, err := config.DefaultConfigPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to determine default config path: %v\n", err)

		return configResult
	}

	if !promptConfigInit(defaultPath) {
		return configResult
	}

	err = config.WriteDefaultConfig(defaultPath, false, configschema.URL(buildinfo.Version))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create config file: %v\n", err)

		return configResult
	}

	return service.LoadWithValidation(defaultPath)
}

func promptConfigInit(configPath string) bool {
	absPath, _ := filepath.Abs(configPath)

	choice := platform.ShowConfigOnboardingAlert(absPath)
	switch choice {
	case platform.ConfigOnboardingCreate:
		return true
	case platform.ConfigOnboardingQuit:
		os.Exit(0)
	case platform.ConfigOnboardingDefaults:
		return false
	default:
		fmt.Fprintf(
			os.Stderr,
			"Unexpected onboarding alert response (%d), continuing with defaults\n",
			choice,
		)

		return false
	}

	return false
}

func handleAccessibilityPermissionStartup() {
	if !platform.IsDarwin() {
		return
	}

	if platform.CheckAccessibilityPermissions() {
		return
	}

	if platform.ShowAccessibilityPermissionStartupAlert() == platform.AccessibilityPermissionStartupQuit {
		os.Exit(0)
	}
}
