package config_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/y3owk1n/neru/v2/internal/config"
)

func TestWriteDefaultConfig(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.toml")

	err := config.WriteDefaultConfig(cfgPath, false, "")
	require.NoError(t, err)

	info, statErr := os.Stat(cfgPath)
	require.NoError(t, statErr)

	// Windows does not support Unix file permissions, so skip the perm check.
	if runtime.GOOS != goosWindows {
		assert.Equal(t, os.FileMode(0o644), info.Mode().Perm())
	}

	content, readErr := os.ReadFile(cfgPath)
	require.NoError(t, readErr)
	assert.NotEmpty(t, content)
}

func TestWriteDefaultConfig_ExistingFile(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.toml")

	err := os.WriteFile(cfgPath, []byte("existing"), 0o644)
	require.NoError(t, err)

	err = config.WriteDefaultConfig(cfgPath, false, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

func TestWriteDefaultConfig_ForceOverwrite(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.toml")

	err := os.WriteFile(cfgPath, []byte("existing"), 0o644)
	require.NoError(t, err)

	err = config.WriteDefaultConfig(cfgPath, true, "")
	require.NoError(t, err)

	content, readErr := os.ReadFile(cfgPath)
	require.NoError(t, readErr)
	assert.NotEqual(t, "existing", string(content))
}

func TestWriteDefaultConfig_CreatesParentDirs(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "subdir", "config.toml")

	err := config.WriteDefaultConfig(cfgPath, false, "")
	require.NoError(t, err)

	info, statErr := os.Stat(filepath.Dir(cfgPath))
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())
}

func TestDefaultConfigPath(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	path, err := config.DefaultConfigPath()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(tmpDir, "neru", "config.toml"), path)
}

func TestDefaultConfigPath_NoXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")

	// On Windows os.UserHomeDir reads USERPROFILE, on Unix it reads HOME.
	homeDir := t.TempDir()
	if runtime.GOOS == goosWindows {
		t.Setenv("USERPROFILE", homeDir)
		t.Setenv("APPDATA", "")
	} else {
		t.Setenv("HOME", homeDir)
	}

	path, err := config.DefaultConfigPath()
	require.NoError(t, err)

	var expected string
	if runtime.GOOS == goosWindows {
		expected = filepath.Join(homeDir, "AppData", "Roaming", "neru", "config.toml")
	} else {
		expected = filepath.Join(homeDir, ".config", "neru", "config.toml")
	}

	assert.Equal(t, expected, path)
}

// TestWriteDefaultConfig_SchemaFirst exists because Taplo and Even
// Better TOML read #:schema only from the first line.
func TestWriteDefaultConfig_SchemaFirst(t *testing.T) {
	const schemaURL = "https://example.com/config.schema.json"

	tests := []struct {
		name      string
		schemaURL string
		wantFirst string
	}{
		{"with a URL", schemaURL, "#:schema " + schemaURL},
		{"without one", "", "# Neru default configuration"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cfgPath := filepath.Join(t.TempDir(), "config.toml")

			err := config.WriteDefaultConfig(cfgPath, false, testCase.schemaURL)
			require.NoError(t, err)

			content, readErr := os.ReadFile(cfgPath)
			require.NoError(t, readErr)

			first, _, _ := strings.Cut(string(content), "\n")
			assert.Equal(t, testCase.wantFirst, first)
		})
	}
}
