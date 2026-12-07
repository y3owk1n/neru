package config

import (
	"os"
	"path/filepath"
	"runtime"
)

// FindNormalizedMapKey returns the key in m that normalizes like rawKey, with
// Primary resolved by primary. Returns rawKey when none matches.
func FindNormalizedMapKey[V any](
	m map[string]V,
	rawKey string,
	primary PrimaryModifierConfig,
) string {
	norm := primary.NormalizeKey(rawKey)
	for k := range m {
		if primary.NormalizeKey(k) == norm {
			return k
		}
	}

	return rawKey
}

// DefaultConfigDir returns where the config file is written. $XDG_CONFIG_HOME/neru
// wins on every platform when set. Otherwise Windows uses %APPDATA%/neru
// (or ~/AppData/Roaming/neru) and Unix uses ~/.config/neru. FindConfigFile
// also reads ~/.config/neru on Windows.
func DefaultConfigDir() (string, error) {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "neru"), nil
	}

	if runtime.GOOS == "windows" {
		appData := os.Getenv("APPDATA")
		if appData == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}

			appData = filepath.Join(home, "AppData", "Roaming")
		}

		return filepath.Join(appData, "neru"), nil
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(homeDir, ".config", "neru"), nil
}
