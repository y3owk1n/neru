package ipc

import (
	"context"
	"sync"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Adapter implements ports.IPCPort around Server.
type Adapter struct {
	server  *Server
	logger  *zap.Logger
	running bool
	mu      sync.Mutex
}

// NewAdapter creates a new IPC adapter.
func NewAdapter(server *Server, logger *zap.Logger) *Adapter {
	return &Adapter{
		server: server,
		logger: logger,
	}
}

// Start starts the IPC server.
func (a *Adapter) Start(_ context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.running {
		return nil
	}

	a.server.Start()
	a.running = true

	return nil
}

// Stop stops the IPC server.
func (a *Adapter) Stop(_ context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if !a.running {
		return nil
	}

	stopServerErr := a.server.Stop()
	if stopServerErr == nil {
		a.running = false
	}

	return stopServerErr
}

// IsRunning returns true if the IPC server is running.
func (a *Adapter) IsRunning() bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.running
}

// Send isn't supported on the server side. Use Client.
func (a *Adapter) Send(_ context.Context, _ any) (any, error) {
	return nil, derrors.New(derrors.CodeInternal, "Send not implemented for server adapter")
}

var _ ports.IPCPort = (*Adapter)(nil)
