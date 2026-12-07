package sequence

import "context"

// MaxDepth bounds how deeply sequences nest through "run" steps, so a
// self-referencing binding can't recurse until the daemon runs out of stack.
const MaxDepth = 5

// depthKey is the context key for the nesting depth.
type depthKey struct{}

// Depth reports how many action sequences are already running above ctx.
func Depth(ctx context.Context) int {
	if ctx == nil {
		return 0
	}

	depth, ok := ctx.Value(depthKey{}).(int)
	if !ok {
		return 0
	}

	return depth
}

// WithDepth returns a context carrying the given nesting depth.
func WithDepth(ctx context.Context, depth int) context.Context {
	return context.WithValue(ctx, depthKey{}, depth)
}
