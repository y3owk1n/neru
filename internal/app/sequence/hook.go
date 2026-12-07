package sequence

import "context"

// hookKey is the context key marking a hook's sequence.
type hookKey struct{}

// envKey is the context key for env added to exec steps.
type envKey struct{}

// WithHook marks the sequence run under ctx as a hook's and adds env to every
// exec step in it, nested sequences included. A hook's exec steps run even
// while Neru is stopped, since some hooks report the pause. The hook runner
// decides which hooks run.
func WithHook(ctx context.Context, env []string) context.Context {
	return WithEnv(context.WithValue(ctx, hookKey{}, true), env)
}

// WithEnv adds env to every exec step in the sequence run under ctx, nested
// sequences included. Unlike WithHook, steps still don't run while Neru is
// stopped.
func WithEnv(ctx context.Context, env []string) context.Context {
	return context.WithValue(ctx, envKey{}, env)
}

// isHook reports whether ctx is a hook's.
func isHook(ctx context.Context) bool {
	hook, _ := ctx.Value(hookKey{}).(bool)

	return hook
}

// execEnv returns what ctx adds to an exec step's environment.
func execEnv(ctx context.Context) []string {
	env, _ := ctx.Value(envKey{}).([]string)

	return env
}
