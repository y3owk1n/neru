package ports

import "sync"

// FontResolver maps a user font family to an installed family on the host.
// It handles generic aliases ("Sans", "Monospace"), checks availability where
// the platform can, and applies fallbacks. Results may be cached
// (adapter/platform/fontcache). A name always resolves the same way.
type FontResolver interface {
	// Resolve returns a family name guaranteed to be usable on this platform.
	//
	//   - empty input maps to a default sans family
	//   - generic aliases ("Sans", "Sans Serif", "Serif", "Monospace", ...) map
	//     to an installed family, with the same spellings on every platform
	//     (adapter/platform/fontgeneric)
	//   - other names come back trimmed, as written
	//   - except a family the platform knows is missing, which falls back to
	//     sans. Only the fontconfig Linux and GDI Windows resolvers check. macOS
	//     and the non-CGO Linux build pass the name on and let the text layer
	//     substitute at draw time
	Resolve(family string) string
}

var (
	fontResolverMu sync.RWMutex
	fontResolver   FontResolver = noopFontResolver{}
)

// SetFontResolver installs the process-wide FontResolver. Call once during
// infrastructure initialization. Passing nil restores the no-op default.
func SetFontResolver(resolver FontResolver) {
	fontResolverMu.Lock()
	defer fontResolverMu.Unlock()

	if resolver == nil {
		fontResolver = noopFontResolver{}

		return
	}

	fontResolver = resolver
}

// ResolveFont resolves family with the active FontResolver. Returns the input
// unchanged when none is installed (in tests, say).
func ResolveFont(family string) string {
	fontResolverMu.RLock()

	r := fontResolver

	fontResolverMu.RUnlock()

	return r.Resolve(family)
}

// noopFontResolver is the default. It returns the input unchanged.
type noopFontResolver struct{}

// Resolve returns the input family unchanged.
func (noopFontResolver) Resolve(family string) string { return family }
