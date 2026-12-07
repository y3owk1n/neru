package config

import (
	"fmt"
	"slices"
)

// Warnings collects settings that load but won't do what they say, such as a
// binding with a flag its mode ignores, plus deprecated settings. A refusal
// would drop the whole config for the defaults (ADR 0002).
//
// The list goes out on a [LoadResult] so `neru config validate` prints it. A
// nil *Warnings collects nothing.
type Warnings struct {
	messages []string
}

// Addf records one warning, worded as advice about the field it names.
func (w *Warnings) Addf(format string, args ...any) {
	if w == nil {
		return
	}

	w.messages = append(w.messages, fmt.Sprintf(format, args...))
}

// Messages returns the warnings sorted, so map iteration order doesn't change
// the output between runs. Sorting also groups each field's warnings.
func (w *Warnings) Messages() []string {
	if w == nil || len(w.messages) == 0 {
		return nil
	}

	sorted := slices.Clone(w.messages)
	slices.Sort(sorted)

	return sorted
}
