package app_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain"
)

// TestSimulation_ConfigReloadGridRace is the regression for #1277.
// It only fails under `-race`.
func TestSimulation_ConfigReloadGridRace(t *testing.T) {
	sim := newSimHarness(t, simConfig(), nil)

	// Two files the reload alternates between. Their character sets differ, so
	// every reload rebuilds the grid. The rebuild is the write under test.
	dir := t.TempDir()
	paths := [2]string{filepath.Join(dir, "a.toml"), filepath.Join(dir, "b.toml")}
	characters := [2]string{"asdfghjkl", "qwertyuip"}
	sublayerKeys := [2]string{"uiopjklnm", "asdfghzxc"}

	for index, path := range paths {
		writeErr := os.WriteFile(path, fmt.Appendf(nil, `
[hotkeys]
%q = "grid"

[grid]
enabled = true
characters = %q
sublayer_keys = %q
`, gridHotkey, characters[index], sublayerKeys[index]), 0o600)
		if writeErr != nil {
			t.Fatalf("failed to write the reloaded config: %v", writeErr)
		}
	}

	const reloads = 20

	done := make(chan struct{})

	var racing sync.WaitGroup

	racing.Add(2)

	go func() {
		defer racing.Done()
		defer close(done)

		for round := range reloads {
			reloadErr := sim.app.ReloadConfig(context.Background(), paths[round%len(paths)])
			if reloadErr != nil {
				t.Errorf("ReloadConfig() error = %v", reloadErr)

				return
			}
		}
	}()

	// Activate for as long as reloads run. A counted loop would finish before
	// the first reload. pressHotkey can't run here because it calls t.Fatalf
	// off the test goroutine.
	go func() {
		defer racing.Done()

		for {
			select {
			case <-done:
				return
			default:
			}

			_ = sim.app.ActivateMode(domain.ModeGrid)

			// One key from each alphabet, so a keystroke reads the manager
			// whichever of the two configurations is in force.
			sim.press("a", "q")
			sim.app.ExitMode()
		}
	}()

	racing.Wait()

	sim.app.ExitMode()
}
