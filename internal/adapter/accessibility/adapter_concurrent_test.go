package accessibility

import (
	"context"
	"image"
	"sync"
	"testing"
	"time"

	"go.uber.org/goleak"
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/internal/domain/element"
	"github.com/y3owk1n/neru/internal/ports"
)

const (
	testID       = "test-id"
	axButtonRole = "AXButton"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestProcessClickableNodesConcurrent_PreCancel(t *testing.T) {
	logger := zap.NewNop()
	adapter := NewAdapter(logger, &MockAXClient{}, false)

	nodeCount := ConcurrentProcessingThreshold + 50

	nodes := make([]ax.Node, nodeCount)
	for i := range nodeCount {
		nodes[i] = &MockNode{
			MockID:     testID,
			MockBounds: image.Rect(0, 0, 100, 100),
			MockRole:   axButtonRole,
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, _, err := adapter.processClickableNodesConcurrent(ctx, nodes, ports.ElementFilter{})
	if err == nil {
		t.Fatal("expected error from canceled context, got nil")
	}

	if result != nil {
		t.Fatal("expected nil result on cancellation, got non-nil slice")
	}
}

// holdNode blocks on Bounds() until released, so a worker is busy when the
// context is canceled.
type holdNode struct {
	MockNode

	started chan struct{} // closed on first Bounds() call
	release chan struct{} // close to unblock
	once    sync.Once
}

func (n *holdNode) Bounds() image.Rectangle {
	n.once.Do(func() { close(n.started) })

	<-n.release

	return n.MockBounds
}

func TestProcessClickableNodesConcurrent_MidCancel(t *testing.T) {
	logger := zap.NewNop()
	adapter := NewAdapter(logger, &MockAXClient{}, false)

	nodeCount := ConcurrentProcessingThreshold * 4
	started := make(chan struct{})
	release := make(chan struct{})

	// First node blocks until released, so the worker is still running at
	// cancel.
	baseNode := &MockNode{
		MockID:     "test-id",
		MockBounds: image.Rect(0, 0, 100, 100),
		MockRole:   axButtonRole,
	}

	nodes := make([]ax.Node, nodeCount)

	nodes[0] = &holdNode{MockNode: *baseNode, started: started, release: release}
	for i := 1; i < nodeCount; i++ {
		nodes[i] = &MockNode{
			MockID:     testID,
			MockBounds: image.Rect(0, 0, 100, 100),
			MockRole:   axButtonRole,
		}
	}

	ctx, cancel := context.WithCancel(context.Background())

	var (
		result []*element.Element
		err    error
	)

	done := make(chan struct{})
	go func() {
		result, _, err = adapter.processClickableNodesConcurrent(ctx, nodes, ports.ElementFilter{})

		close(done)
	}()

	// Wait for a worker to block on Bounds(), then cancel. Both waits are
	// bounded so either regression fails the test without hanging the binary.
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("no worker began processing a node")
	}

	cancel()

	// Release the worker so it sees the canceled context.
	close(release)

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("processClickableNodesConcurrent did not return after its context was canceled")
	}

	if err == nil {
		t.Fatal("expected error from canceled context, got nil")
	}

	if result != nil {
		t.Fatal("expected nil result on cancellation, got non-nil slice")
	}
}

func TestProcessClickableNodesConcurrent_HappyPath(t *testing.T) {
	logger := zap.NewNop()
	adapter := NewAdapter(logger, &MockAXClient{}, false)

	nodeCount := ConcurrentProcessingThreshold + 50

	nodes := make([]ax.Node, nodeCount)
	for i := range nodeCount {
		nodes[i] = &MockNode{
			MockID:     testID,
			MockBounds: image.Rect(0, 0, 100, 100),
			MockRole:   axButtonRole,
		}
	}

	ctx := context.Background()

	result, _, err := adapter.processClickableNodesConcurrent(ctx, nodes, ports.ElementFilter{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result) != nodeCount {
		t.Fatalf("expected %d elements, got %d", nodeCount, len(result))
	}
}
