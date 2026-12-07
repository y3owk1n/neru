package vision

import (
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/ports"
)

// Adapter implements ports.VisionPort. Methods live in adapter_darwin.go,
// adapter_linux.go, adapter_windows.go and adapter_other.go.
type Adapter struct {
	logger *zap.Logger
	// linesHelper is the hidden command for accurate line reads in a child
	// process. Empty reads in this process.
	linesHelper string
	// lastRead is the last fast read. ReadLinesOnceChanged waits for the
	// screen to change from it.
	lastRead lastRead
	// accurateReady is set by the first PrepareAccurateRead call.
	accurateReady atomic.Pointer[chan struct{}]
}

// Option configures an Adapter.
type Option func(*Adapter)

// WithLinesHelper runs accurate line reads in a child process with the hidden
// command. See lines_helper_darwin.go.
func WithLinesHelper(command string) Option {
	return func(a *Adapter) { a.linesHelper = command }
}

// NewAdapter creates a vision adapter.
func NewAdapter(logger *zap.Logger, opts ...Option) ports.VisionPort {
	if logger == nil {
		logger = zap.NewNop()
	}

	adapter := &Adapter{logger: logger.Named("vision")}
	for _, opt := range opts {
		opt(adapter)
	}

	return adapter
}

// Every platform file satisfies ports.VisionPort, including adapter_other.go.
var _ ports.VisionPort = (*Adapter)(nil)

// ForgetLastRead implements ports.VisionPort.
func (a *Adapter) ForgetLastRead() { a.lastRead.forget() }

// PrepareAccurateRead implements ports.VisionPort. The first call starts
// accurateReadPreparation in a goroutine. Every call returns the channel it
// closes. With nothing to prepare the channel is already closed.
func (a *Adapter) PrepareAccurateRead() <-chan struct{} {
	if ready := a.accurateReady.Load(); ready != nil {
		return *ready
	}

	prepare := a.accurateReadPreparation()

	ready := make(chan struct{})
	if prepare == nil {
		close(ready)
	}

	if !a.accurateReady.CompareAndSwap(nil, &ready) {
		return *a.accurateReady.Load()
	}

	if prepare != nil {
		go a.prepareAccurateRead(ready, prepare)
	}

	return ready
}

// prepareAccurateRead runs prepare and closes ready. On failure the first
// accurate read compiles what it needs.
func (a *Adapter) prepareAccurateRead(ready chan struct{}, prepare func() error) {
	defer close(ready)

	started := time.Now()

	err := prepare()
	if err != nil {
		a.logger.Warn("Failed to prepare text recognition", zap.Error(err))

		return
	}

	a.logger.Debug("Prepared text recognition", zap.Duration("duration", time.Since(started)))
}
