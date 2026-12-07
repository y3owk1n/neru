package config

// ResolveDerived fills in every derived value, in order. Each step overwrites
// what the user wrote, so run the whole chain once. New derivations go here
// (TestDerivationChain). loader.ResolveDerived wraps this
// with one more step.
//
// Call it only on a Config no other goroutine can see yet.
func (c *Config) ResolveDerived() {
	c.ResolveThemeDefaults()
	c.ResolveGridLabels()
	c.ResolveSublayerKeys()
}
