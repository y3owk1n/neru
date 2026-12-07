package architecture_test

import (
	"slices"
	"testing"
)

// derivationChain runs every derivation that writes to the Config.
// `neru config set` reruns it, and a step left out would go stale after a set.
// loader.ResolveDerived adds one loader derivation.
const derivationChain = "ResolveDerived"

// derivationPrefix is the name prefix the chain's steps share, like
// validatorPrefix.
const derivationPrefix = "Resolve"

// derivationChainEntryPoints are the Resolve* methods that start the chain,
// mapped to why they can't be steps in it.
// TestDerivationChainExemptions keeps the list from going stale.
var derivationChainEntryPoints = map[string]string{
	derivationChain: "the chain itself, which cannot be a step in itself",
}

// minDerivationSteps catches a renamed chain or receiver that would pass with
// zero steps. It stays at one so a missing step reports as itself.
const minDerivationSteps = 1

// Derivation overwrites user values, so it must run once, through the chain.
func TestDerivationChain(t *testing.T) {
	declared := declaredConfigDerivations(t)
	called := configMethodsCalledBy(t, derivationChain, derivationPrefix)

	if len(called) < minDerivationSteps {
		t.Fatalf(
			"found only %d derivation calls in Config.%s, expected at least %d; "+
				"the AST walk is broken and this check would pass vacuously",
			len(called), derivationChain, minDerivationSteps,
		)
	}

	for _, name := range declared {
		if called[name] {
			continue
		}

		if _, isEntryPoint := derivationChainEntryPoints[name]; isEntryPoint {
			continue
		}

		t.Errorf(
			"Config.%s writes a derived value but Config.%s never calls it, so it "+
				"runs at load and never again; add it to the chain, or delete it",
			name, derivationChain,
		)
	}
}

func TestDerivationChainExemptions(t *testing.T) {
	declared := declaredConfigDerivations(t)
	called := configMethodsCalledBy(t, derivationChain, derivationPrefix)

	for name, reason := range derivationChainEntryPoints {
		switch {
		case !slices.Contains(declared, name):
			t.Errorf(
				"derivationChainEntryPoints names Config.%s, which is not a writing "+
					"%s* method on *Config; drop the entry (%s)",
				name, derivationPrefix, reason,
			)
		case called[name]:
			t.Errorf(
				"derivationChainEntryPoints names Config.%s, which Config.%s now "+
					"calls; drop the entry (%s)",
				name, derivationChain, reason,
			)
		}
	}
}

// declaredConfigDerivations returns the Resolve* methods that write a value
// into the Config.
func declaredConfigDerivations(t *testing.T) []string {
	t.Helper()

	declared := configMethodsWithPrefix(t, derivationPrefix)

	return slices.DeleteFunc(declared, func(name string) bool {
		return !writesToTheConfig(configMethodDecl(t, name))
	})
}
