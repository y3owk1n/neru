package grid

import "strings"

// DistinctKeys upper-cases keys and drops every repeated character, keeping
// written order.
//
// A typed key resolves to the first position it matches, so a repeat draws a
// label that does nothing. Matching is case-folded, so "aA" repeats too. The
// grid drops repeats and config.ValidateGrid warns, since refusing a grid costs
// the whole file (ADR 0002). Exported so the config can see how short the
// alphabet ends up.
func DistinctKeys(keys string) []rune {
	upper := strings.ToUpper(keys)
	distinct := make([]rune, 0, len(upper))

	seen := make(map[rune]struct{}, len(upper))

	for _, key := range upper {
		_, repeat := seen[key]
		if repeat {
			continue
		}

		seen[key] = struct{}{}
		distinct = append(distinct, key)
	}

	return distinct
}
