package cli

import (
	"slices"
	"testing"

	"github.com/spf13/pflag"
)

func TestQueryHints_CollectionFlags(t *testing.T) {
	t.Parallel()

	var offered []string

	queryHintsCmd.LocalFlags().VisitAll(func(flag *pflag.Flag) {
		offered = append(offered, flag.Name)
	})

	want := []string{
		"capture-scope", "json", "label-direction", "role", "split-word", "strategy", "text",
	}

	slices.Sort(offered)

	if !slices.Equal(offered, want) {
		t.Errorf("query hints offers %v, want %v", offered, want)
	}
}
