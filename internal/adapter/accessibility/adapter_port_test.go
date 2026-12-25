package accessibility_test

import (
	"context"
	"runtime"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility"
)

// newTestAdapter builds an adapter over the mock AX client with no exclusions.
func newTestAdapter(t *testing.T) *accessibility.Adapter {
	t.Helper()

	return accessibility.NewAdapter(
		zap.NewNop(),
		&accessibility.MockAXClient{},
		false,
	)
}

func TestAdapter_PrimeApplication(t *testing.T) {
	t.Parallel()

	adapter := newTestAdapter(t)

	ready, err := adapter.PrimeApplication(t.Context(), "com.example.app")
	if err != nil {
		t.Fatalf("PrimeApplication() error = %v, want nil", err)
	}

	if runtime.GOOS != "darwin" && !ready {
		t.Error("PrimeApplication() ready = false, want true on an eager backend")
	}
}

func TestAdapter_PrimeApplicationCanceled(t *testing.T) {
	t.Parallel()

	adapter := newTestAdapter(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := adapter.PrimeApplication(ctx, "com.example.app")
	if err == nil {
		t.Fatal("PrimeApplication() on a canceled context error = nil, want an error")
	}
}
