//go:build !darwin && !windows

package appwatcher

import (
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/derrors"
)

// TestWatcher_WatchFocusedAppUI_RefusesWithoutAUIChangeSource pins the loud
// stub, and on Linux the refusal before an AT-SPI client is injected. A nil
// here would read as a watch taken, and hints would wait on changes nothing
// ever reports.
func TestWatcher_WatchFocusedAppUI_RefusesWithoutAUIChangeSource(t *testing.T) {
	watcher := &Watcher{logger: zap.NewNop()}

	err := watcher.WatchFocusedAppUI()
	if !derrors.IsNotSupported(err) {
		t.Fatalf("WatchFocusedAppUI() error = %v, want CodeNotSupported", err)
	}
}
