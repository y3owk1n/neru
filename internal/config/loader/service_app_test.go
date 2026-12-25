package loader_test

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
)

// blockingAlertProvider fakes the macOS modal alert, which returns only once
// dismissed.
type blockingAlertProvider struct {
	shown    chan struct{}
	release  chan struct{}
	showing  atomic.Bool
	released bool
}

func newBlockingAlertProvider() *blockingAlertProvider {
	return &blockingAlertProvider{
		shown:   make(chan struct{}, 1),
		release: make(chan struct{}),
	}
}

func (p *blockingAlertProvider) ShowConfigError(_ context.Context, _, _ string) error {
	p.showing.Store(true)
	defer p.showing.Store(false)

	p.shown <- struct{}{}

	<-p.release

	return nil
}

// isShowing reports whether an alert is currently up.
func (p *blockingAlertProvider) isShowing() bool {
	return p.showing.Load()
}

func (p *blockingAlertProvider) dismiss() {
	if !p.released {
		p.released = true

		close(p.release)
	}
}

// Waiting for the alert would time out `neru config reload`.
func TestReloadWithAppContext_NoAlertWait(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	// An action no command provides, so validation fails on load.
	invalid := "[hotkeys]\n\"Primary+Shift+Y\" = \"action bogus_thing\"\n"

	writeErr := os.WriteFile(path, []byte(invalid), 0o600)
	if writeErr != nil {
		t.Fatalf("write config: %v", writeErr)
	}

	alert := newBlockingAlertProvider()
	t.Cleanup(alert.dismiss)

	service := loader.NewService(config.DefaultConfig(), path, zap.NewNop(), alert)

	reloaded := make(chan error, 1)

	go func() {
		_, err := service.ReloadWithAppContext(context.Background(), path, zap.NewNop())
		reloaded <- err
	}()

	select {
	case err := <-reloaded:
		if err == nil {
			t.Fatal("ReloadWithAppContext() = nil, want the validation error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ReloadWithAppContext() blocked on the alert instead of reporting the error")
	}

	// The alert still shows, as the systray menu item's only feedback.
	select {
	case <-alert.shown:
	case <-time.After(5 * time.Second):
		t.Fatal("the alert was never shown")
	}
}

func TestReloadWithAppContext_OneAlert(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	invalid := "[hotkeys]\n\"Primary+Shift+Y\" = \"action bogus_thing\"\n"

	writeErr := os.WriteFile(path, []byte(invalid), 0o600)
	if writeErr != nil {
		t.Fatalf("write config: %v", writeErr)
	}

	alert := newBlockingAlertProvider()
	t.Cleanup(alert.dismiss)

	service := loader.NewService(config.DefaultConfig(), path, zap.NewNop(), alert)

	const reloads = 5

	for range reloads {
		_, err := service.ReloadWithAppContext(context.Background(), path, zap.NewNop())
		if err == nil {
			t.Fatal("ReloadWithAppContext() = nil, want the validation error")
		}
	}

	// The first alert is still up, so no second one may start.
	select {
	case <-alert.shown:
	case <-time.After(5 * time.Second):
		t.Fatal("the first alert was never shown")
	}

	select {
	case <-alert.shown:
		t.Fatal("a second alert was queued while the first was still showing")
	case <-time.After(200 * time.Millisecond):
	}

	// After dismissal, a later failure shows the alert again.
	alert.dismiss()

	waitFor(t, func() bool { return !alert.isShowing() })

	_, err := service.ReloadWithAppContext(context.Background(), path, zap.NewNop())
	if err == nil {
		t.Fatal("ReloadWithAppContext() = nil, want the validation error")
	}

	select {
	case <-alert.shown:
	case <-time.After(5 * time.Second):
		t.Fatal("no alert after the previous one was dismissed")
	}
}

// waitFor polls until cond holds.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}

		time.Sleep(5 * time.Millisecond)
	}

	t.Fatal("condition was not met in time")
}
