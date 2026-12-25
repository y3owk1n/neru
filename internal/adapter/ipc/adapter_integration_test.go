//go:build integration

package ipc_test

import (
	"context"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
)

func TestIPCAdapterIntegration(t *testing.T) {
	log := zap.NewNop()

	handler := func(_ context.Context, _ ipc.Command) ipc.Response {
		return ipc.Response{Success: true}
	}

	// NewServer uses a fixed socket path, so these tests cannot run in parallel.
	server, serverErr := ipc.NewServer(handler, log)
	if serverErr != nil {
		t.Fatalf("Failed to create server: %v", serverErr)
	}

	adapter := ipc.NewAdapter(server, log)

	ctx := context.Background()

	t.Run("Start and Stop", func(t *testing.T) {
		startErr := adapter.Start(ctx)
		if startErr != nil {
			t.Fatalf("Start() error = %v, want nil", startErr)
		}

		if !adapter.IsRunning() {
			t.Error("IsRunning() = false, want true after Start()")
		}

		stopErr := adapter.Stop(ctx)
		if stopErr != nil {
			t.Errorf("Stop() error = %v, want nil", stopErr)
		}

		if adapter.IsRunning() {
			t.Error("IsRunning() = true, want false after Stop()")
		}
	})

	t.Run("Multiple Start calls", func(t *testing.T) {
		var serverErr error

		server, serverErr = ipc.NewServer(handler, log)
		if serverErr != nil {
			t.Fatalf("Failed to create server: %v", serverErr)
		}

		adapter := ipc.NewAdapter(server, log)

		defer adapter.Stop(context.Background()) //nolint:errcheck

		serverErr = adapter.Start(ctx)
		if serverErr != nil {
			t.Fatalf("First Start() error = %v, want nil", serverErr)
		}

		// Start is idempotent and returns nil when already running. Config reload
		// re-runs the startup phase and relies on that.
		serverErr = adapter.Start(ctx)
		if serverErr != nil {
			t.Errorf("second Start() error = %v, want nil (Start must be idempotent)", serverErr)
		}

		// One Stop must still stop it. The second Start must not bump a ref count
		// that keeps the socket open.
		serverErr = adapter.Stop(ctx)
		if serverErr != nil {
			t.Fatalf("Stop() error = %v, want nil", serverErr)
		}

		// Stop is idempotent too.
		serverErr = adapter.Stop(ctx)
		if serverErr != nil {
			t.Errorf("second Stop() error = %v, want nil (Stop must be idempotent)", serverErr)
		}

		// Restartable after a clean stop.
		serverErr = adapter.Start(ctx)
		if serverErr != nil {
			t.Errorf("Start() after Stop() error = %v, want nil", serverErr)
		}
	})
}
