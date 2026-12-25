//go:build !darwin && !windows

package appwatcher

import (
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

func TestWatcher_WatchUINoSource(t *testing.T) {
	watcher := &Watcher{logger: zap.NewNop()}

	err := watcher.WatchFocusedAppUI()
	if !derrors.IsNotSupported(err) {
		t.Fatalf("WatchFocusedAppUI() error = %v, want CodeNotSupported", err)
	}
}
