package loader_test

import (
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/config/loader"
)

func TestLoadWithValidation_PerPlatformMerge(t *testing.T) {
	result, _ := loadWithObservedLogger(t, `
[general.shell]
linux = ["/bin/zsh", "-c"]
`, "")

	if result.ValidationError != nil {
		t.Fatalf("load refused: %v", result.ValidationError)
	}

	shell := result.Config.General.Shell
	if !slices.Equal(shell.Linux, []string{"/bin/zsh", "-c"}) ||
		!slices.Equal(shell.Darwin, []string{"/bin/bash", "-lc"}) ||
		!slices.Equal(shell.Windows, []string{`C:\Windows\System32\cmd.exe`, "/c"}) {
		t.Errorf(
			"general.shell = %+v, want linux set and darwin and windows at their defaults",
			shell,
		)
	}
}

func TestLoadWithValidation_PerPlatformSingle(t *testing.T) {
	result, _ := loadWithObservedLogger(t, `
[general]
kb_layout_to_use = "com.apple.keylayout.Dvorak"
`, "")

	if result.ValidationError != nil {
		t.Fatalf("load refused: %v", result.ValidationError)
	}

	layout := result.Config.General.KBLayoutToUse
	for _, got := range []string{layout.Darwin, layout.Linux, layout.Windows} {
		if got != "com.apple.keylayout.Dvorak" {
			t.Errorf("kb_layout_to_use = %+v, want the one value on every platform", layout)

			break
		}
	}
}

func TestLoadWithValidation_PerPlatformBadKey(t *testing.T) {
	result, _ := loadWithObservedLogger(t, `
[general.kb_layout_to_use]
macos = "com.apple.keylayout.Dvorak"
`, "")

	if result.ValidationError == nil ||
		!strings.Contains(result.ValidationError.Error(), `"macos"`) {
		t.Fatalf("ValidationError = %v, want it to name the key macos", result.ValidationError)
	}
}

func TestLoadWithValidation_SingleShell(t *testing.T) {
	shell := hostAbsoluteShell()

	result, _ := loadWithObservedLogger(t, `
[general]
shell = ['`+shell+`', "-c"]
`, "")

	if result.ValidationError != nil {
		t.Fatalf("load refused: %v", result.ValidationError)
	}

	want := []string{shell, "-c"}
	if got := result.Config.General.Shell.Windows; !slices.Equal(got, want) {
		t.Errorf("shell.windows = %q, want the one value %q", got, want)
	}
}

func TestLoadWithValidation_DeprecatedShell(t *testing.T) {
	shell := hostAbsoluteShell()

	result, _ := loadWithObservedLogger(t, `
[general]
exec_shell = '`+shell+`'
exec_shell_args = ["-c"]
`, "")

	if result.ValidationError != nil {
		t.Fatalf("load refused: %v", result.ValidationError)
	}

	want := []string{shell, "-c"}
	if got := result.Config.General.ShellCommand("darwin"); !slices.Equal(got, want) {
		t.Errorf("ShellCommand(darwin) = %q, want the deprecated keys' %q", got, want)
	}

	for _, key := range []string{"general.exec_shell", "general.exec_shell_args"} {
		want := key + " is deprecated and is removed in v2. Move it to general.shell"
		if !slices.Contains(result.Warnings, want) {
			t.Errorf("result.Warnings = %q, want %q", result.Warnings, want)
		}
	}
}

func TestSetField_PerPlatformAndShell(t *testing.T) {
	const layout = "00010409"

	cfg := config.DefaultConfig()

	for path, value := range map[string]string{
		"general.shell.linux":      `["/bin/zsh", "-c"]`,
		"general.kb_layout_to_use": layout,
		"general.exec_shell":       "/bin/fish",
	} {
		err := loader.SetField(cfg, path, value)
		if err != nil {
			t.Fatalf("SetField(%s): %v", path, err)
		}
	}

	if got := cfg.General.ShellCommand("linux"); !slices.Equal(got, []string{"/bin/fish", "-c"}) {
		t.Errorf("ShellCommand(linux) = %q, want the deprecated shell over the entry's -c", got)
	}

	// Setting the whole option applies one value to every platform, like the
	// file's single value form.
	want := config.PerPlatform[string]{Darwin: layout, Linux: layout, Windows: layout}
	if got := cfg.General.KBLayoutToUse; got != want {
		t.Errorf("kb_layout_to_use = %+v, want %+v", got, want)
	}
}

// hostAbsoluteShell returns an absolute shell path valid on the host.
func hostAbsoluteShell() string {
	if runtime.GOOS == "windows" {
		return `C:\Windows\System32\cmd.exe`
	}

	return "/bin/zsh"
}
