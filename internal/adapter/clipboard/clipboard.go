package clipboard

import (
	"context"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// writeTimeout bounds one clipboard write, so a hung copier fails the action.
const writeTimeout = 2 * time.Second

// Adapter implements ports.ClipboardPort.
type Adapter struct {
	logger *zap.Logger
}

// NewAdapter creates a clipboard adapter. logger may be nil.
func NewAdapter(logger *zap.Logger) *Adapter {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &Adapter{logger: logger.Named("clipboard")}
}

// WriteText replaces the clipboard's contents with text.
func (a *Adapter) WriteText(ctx context.Context, text string) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	if ctx.Err() != nil {
		return derrors.Wrap(ctx.Err(), derrors.CodeContextCanceled, "operation canceled")
	}

	text = strings.ReplaceAll(text, "\x00", "")

	a.logger.Debug("Writing to the clipboard", zap.Int("length", len(text)))

	return writeText(ctx, text)
}

var _ ports.ClipboardPort = (*Adapter)(nil)
