package grid_test

import (
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/domain/grid"
)

// TestDefaultCharacters_OmitsO exists because `o` looks like `0` at label size.
func TestDefaultCharacters_OmitsO(t *testing.T) {
	if strings.ContainsAny(grid.DefaultCharacters, "oO") {
		t.Errorf("DefaultCharacters = %q, want no o", grid.DefaultCharacters)
	}
}
