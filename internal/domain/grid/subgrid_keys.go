package grid

import "strings"

// SubgridKeys is the key set a subgrid is drawn with and navigated by: the
// configured keys trimmed, upper-cased, deduplicated (DistinctKeys) and capped
// at cells. Overlays and the manager both call it so drawn and accepted keys
// match. config.ResolveSublayerKeys resolves the input.
//
// Extra keys are dropped so pointing sublayer_keys at a whole alphabet still
// works. Repeats go before the cap, so every labeled cell gets a working key.
func SubgridKeys(keys string, cells int) []rune {
	runes := DistinctKeys(strings.TrimSpace(keys))

	return runes[:max(0, min(len(runes), cells))]
}
