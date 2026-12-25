package configalert_test

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/configalert"
)

func TestBody(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		errorMessage string
		configPath   string
		reload       bool
		want         string
	}{
		{
			"launch",
			"hints.enabled: want a bool",
			"/home/a/neru.toml",
			false,
			"hints.enabled: want a bool\n\nConfig file: /home/a/neru.toml\n\n" +
				"Fix the file and launch Neru again.",
		},
		{
			"reload",
			"hints.enabled: want a bool",
			"/home/a/neru.toml",
			true,
			"hints.enabled: want a bool\n\nConfig file: /home/a/neru.toml\n\n" +
				"Neru keeps the previous config until the file loads.",
		},
		{
			"invalid UTF-8",
			"bad key \xff",
			"/home/\xfe/neru.toml",
			true,
			"bad key �\n\nConfig file: /home/�/neru.toml\n\n" +
				"Neru keeps the previous config until the file loads.",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := configalert.Body(test.errorMessage, test.configPath, test.reload)
			if got != test.want {
				t.Errorf("Body() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestStartupBody(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		errorMessage string
		want         string
	}{
		{
			"error",
			"listen: address in use",
			"listen: address in use\n\n" +
				"Run neru doctor in a terminal to check the setup.",
		},
		{
			"invalid UTF-8",
			"bad \xff",
			"bad \uFFFD\n\n" +
				"Run neru doctor in a terminal to check the setup.",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := configalert.StartupBody(test.errorMessage); got != test.want {
				t.Errorf("StartupBody(%q) = %q, want %q", test.errorMessage, got, test.want)
			}
		})
	}
}
