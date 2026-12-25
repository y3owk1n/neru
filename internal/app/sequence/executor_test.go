package sequence_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/app/sequence"
	"github.com/y3owk1n/neru/v2/internal/config"
)

const goosWindows = "windows"

// Exec steps skip the command handler's stopped check, so the executor checks.
func TestExecutor_ExecWhileStopped(t *testing.T) {
	t.Parallel()

	marker := filepath.Join(t.TempDir(), "ran")

	executor := sequence.NewExecutor(sequence.ExecutorDeps{
		Config:      config.DefaultConfig,
		BaseContext: context.Background,
		Enabled:     func() bool { return false },
	})

	outcome := executor.Run(context.Background(), "test", []string{"exec touch " + marker})

	if outcome.Err == nil {
		t.Fatal("exec step while stopped reported no error")
	}

	_, statErr := os.Stat(marker)
	if statErr == nil {
		t.Fatal("exec step ran while Neru was stopped")
	}
}

// A background child inherits the step's output. Reading it through a pipe
// would block until the child exits.
func TestExecutor_ExecBackgroundChild(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == goosWindows {
		t.Skip("cmd.exe has no & to leave a child running in the background")
	}

	executor := sequence.NewExecutor(sequence.ExecutorDeps{
		Config:      config.DefaultConfig,
		BaseContext: context.Background,
		Enabled:     func() bool { return true },
	})

	started := time.Now()
	outcome := executor.Run(context.Background(), "test", []string{"exec sleep 10 &"})

	if outcome.Err != nil {
		t.Fatalf("exec step failed: %v", outcome.Err)
	}

	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("exec step waited %s for its background child", elapsed)
	}
}

// writeEnvStep is an exec step that writes the value of variable name to the
// file named by outVar. The path comes from the environment so spaces need no
// quoting. On Windows useEnvShell sets PowerShell, since cmd.exe can't read
// Go's argument quoting.
func writeEnvStep(name, outVar string) string {
	if runtime.GOOS == goosWindows {
		return fmt.Sprintf(
			"exec Set-Content -NoNewline -LiteralPath $env:%s -Value $env:%s",
			outVar,
			name,
		)
	}

	return fmt.Sprintf("exec printf '%%s' \"$%s\" > \"$%s\"", name, outVar)
}

// useEnvShell sets the shell writeEnvStep's steps are written for.
func useEnvShell(cfg *config.Config) {
	if runtime.GOOS == goosWindows {
		cfg.General.Shell.Windows = []string{
			filepath.Join(
				os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe",
			),
			"-NoProfile", "-NonInteractive", "-Command",
		}
	}
}

// Hook exec steps run while Neru is stopped, since some hooks report the pause.
func TestExecutor_HookEnv(t *testing.T) {
	t.Parallel()

	// Shells most often get a space in the path wrong.
	dir := filepath.Join(t.TempDir(), "with space")

	mkdirErr := os.Mkdir(dir, 0o700)
	if mkdirErr != nil {
		t.Fatalf("creating %s: %v", dir, mkdirErr)
	}

	direct := filepath.Join(dir, "direct")
	nested := filepath.Join(dir, "nested")

	cfg := config.DefaultConfig()
	useEnvShell(cfg)
	cfg.Macros = map[string]config.StringOrStringArray{
		"record": {writeEnvStep("NERU_MODE", "NERU_TEST_NESTED")},
	}

	executor := sequence.NewExecutor(sequence.ExecutorDeps{
		Config:      func() *config.Config { return cfg },
		BaseContext: context.Background,
		Enabled:     func() bool { return false },
	})

	ctx := sequence.WithHook(context.Background(), []string{
		"NERU_MODE=hints",
		"NERU_TEST_DIRECT=" + direct,
		"NERU_TEST_NESTED=" + nested,
	})

	outcome := executor.Run(ctx, "hooks.on_mode_enter", []string{
		writeEnvStep("NERU_MODE", "NERU_TEST_DIRECT"),
		"macro record",
	})
	if outcome.Err != nil {
		t.Fatalf("hook sequence failed: %v", outcome.Err)
	}

	for _, path := range []string{direct, nested} {
		got, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("exec step never wrote %s: %v", filepath.Base(path), readErr)
		}

		if strings.TrimSpace(string(got)) != "hints" {
			t.Errorf("%s saw NERU_MODE=%q, want hints", filepath.Base(path), got)
		}
	}
}

func TestExecutor_EnvWhileStopped(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		enabled   bool
		wantValue string
	}{
		{"running", true, "120"},
		{"stopped", false, ""},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			direct := filepath.Join(dir, "direct")
			nested := filepath.Join(dir, "nested")

			cfg := config.DefaultConfig()
			useEnvShell(cfg)
			cfg.Macros = map[string]config.StringOrStringArray{
				"record": {writeEnvStep("NERU_X", "NERU_TEST_NESTED")},
			}

			executor := sequence.NewExecutor(sequence.ExecutorDeps{
				Config:      func() *config.Config { return cfg },
				BaseContext: context.Background,
				Enabled:     func() bool { return testCase.enabled },
			})

			ctx := sequence.WithEnv(context.Background(), []string{
				"NERU_X=120",
				"NERU_TEST_DIRECT=" + direct,
				"NERU_TEST_NESTED=" + nested,
			})

			executor.Run(ctx, "on-exit", []string{
				writeEnvStep("NERU_X", "NERU_TEST_DIRECT"),
				"macro record",
			})

			for _, path := range []string{direct, nested} {
				got, readErr := os.ReadFile(path)
				if testCase.wantValue == "" {
					if readErr == nil {
						t.Errorf("%s ran while Neru was stopped", filepath.Base(path))
					}

					continue
				}

				if readErr != nil {
					t.Fatalf("exec step never wrote %s: %v", filepath.Base(path), readErr)
				}

				if strings.TrimSpace(string(got)) != testCase.wantValue {
					t.Errorf(
						"%s saw NERU_X=%q, want %s",
						filepath.Base(path),
						got,
						testCase.wantValue,
					)
				}
			}
		})
	}
}
