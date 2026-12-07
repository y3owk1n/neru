package fontcache

import "sync"

// Resolver caches what each font family name resolves to. Safe for
// concurrent use.
type Resolver struct {
	mu      sync.RWMutex
	entries map[string]string
	resolve func(family string) string
}

// New returns a Resolver that remembers what resolve returns.
func New(resolve func(family string) string) *Resolver {
	return &Resolver{
		entries: make(map[string]string),
		resolve: resolve,
	}
}

// Resolve returns what family resolves to, calling the wrapped resolver on the
// first request for that name. Keys are case sensitive, so "Arial" and "ARIAL"
// are resolved separately.
func (r *Resolver) Resolve(family string) string {
	r.mu.RLock()
	cached, ok := r.entries[family]
	r.mu.RUnlock()

	if ok {
		return cached
	}

	resolved := r.resolve(family)

	r.mu.Lock()
	r.entries[family] = resolved
	r.mu.Unlock()

	return resolved
}
