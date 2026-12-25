package config_test

import (
	"runtime"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/config"
)

const goosWindows = "windows"

// hostShell returns an absolute shell path on the host.
func hostShell() string {
	if runtime.GOOS == goosWindows {
		return TestWindowsCmd
	}

	return TestShellZsh
}

// runningShellEntry returns the host's general.shell entry.
func runningShellEntry(general *config.GeneralConfig) *[]string {
	switch runtime.GOOS {
	case "darwin":
		return &general.Shell.Darwin
	case goosWindows:
		return &general.Shell.Windows
	default:
		return &general.Shell.Linux
	}
}

func TestConfig_ValidateGeneral(t *testing.T) {
	tests := []struct {
		name    string
		change  func(general *config.GeneralConfig)
		wantErr bool
	}{
		{
			name:   "defaults - valid",
			change: func(*config.GeneralConfig) {},
		},
		{
			name: "kb layout id set - valid",
			change: func(general *config.GeneralConfig) {
				general.KBLayoutToUse.Darwin = "com.apple.keylayout.ABC"
			},
		},
		{
			name: "kb layout id whitespace-only - invalid",
			change: func(general *config.GeneralConfig) {
				general.KBLayoutToUse.Linux = "   "
			},
			wantErr: true,
		},
		{
			name: "passthrough blacklist with modifier combo - valid",
			change: func(general *config.GeneralConfig) {
				general.PassthroughUnboundedKeysBlacklist = []string{"Cmd+W", "Ctrl+Space"}
			},
		},
		{
			name: "passthrough blacklist without passthrough modifier - invalid",
			change: func(general *config.GeneralConfig) {
				general.PassthroughUnboundedKeysBlacklist = []string{"Shift+Tab"}
			},
			wantErr: true,
		},
		{
			name: "this platform's shell is a relative path - invalid",
			change: func(general *config.GeneralConfig) {
				*runningShellEntry(general) = []string{"bash", TestShellFlag}
			},
			wantErr: true,
		},
		{
			name: "one shell value for every platform - valid on this one",
			change: func(general *config.GeneralConfig) {
				argv := []string{hostShell(), TestShellFlag}
				general.Shell = config.PerPlatform[[]string]{
					Darwin:  argv,
					Linux:   argv,
					Windows: argv,
				}
			},
		},
		{
			name: "shell entry has no argument - invalid",
			change: func(general *config.GeneralConfig) {
				general.Shell.Darwin = []string{TestShellZsh}
			},
			wantErr: true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			testCase.change(&cfg.General)

			err := cfg.ValidateGeneral()
			if (err != nil) != testCase.wantErr {
				t.Fatalf("ValidateGeneral() error = %v, wantErr %v", err, testCase.wantErr)
			}
		})
	}
}

func TestConfig_ValidatePrimaryModifier(t *testing.T) {
	tests := []struct {
		name    string
		linux   string
		wantErr bool
	}{
		{name: "shipped default", linux: "Ctrl", wantErr: false},
		{name: "alias in any case", linux: "super", wantErr: false},
		{name: "alt alias", linux: "Option", wantErr: false},
		{name: "primary is circular", linux: "Primary", wantErr: true},
		{name: "shift types capitals", linux: "Shift", wantErr: true},
		{name: "sided modifier", linux: "LeftCtrl", wantErr: true},
		{name: "unknown modifier", linux: "Hyper", wantErr: true},
		{name: "empty", linux: "", wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.General.PrimaryModifier.Linux = testCase.linux

			err := cfg.ValidateGeneral()
			if (err != nil) != testCase.wantErr {
				t.Errorf("ValidateGeneral() with linux = %q: error = %v, wantErr %v",
					testCase.linux, err, testCase.wantErr)
			}
		})
	}
}
