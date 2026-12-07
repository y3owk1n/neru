package ipc

import (
	"context"

	"github.com/google/uuid"
)

type contextKey struct{}

var traceIDKey = contextKey{}

// TraceID tags each accepted IPC command so logs can tie a CLI call to its
// handler work. It travels in the context.
type TraceID string

// NewTraceID generates a new unique trace ID.
func NewTraceID() TraceID {
	return TraceID(uuid.New().String())
}

// WithTraceID returns a new context with the given trace ID.
func WithTraceID(ctx context.Context, id TraceID) context.Context {
	return context.WithValue(ctx, traceIDKey, id)
}

// String returns the string representation of the trace ID.
func (id TraceID) String() string {
	return string(id)
}
